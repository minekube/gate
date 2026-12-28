package netmc

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/davecgh/go-spew/spew"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"go.minekube.com/gate/pkg/edition/java/proto/state/states"
	"go.minekube.com/gate/pkg/edition/java/proto/util/queue"

	"github.com/go-logr/logr"
	"go.uber.org/atomic"

	"go.minekube.com/gate/pkg/edition/java/proxy/phase"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/internal/packetlimiter"
	"go.minekube.com/gate/pkg/util/errs"
)

// MinecraftConn is a Minecraft connection of a client or server.
// The connection is unusable after Close was called and must be recreated.
type MinecraftConn interface { // TODO convert to exported struct as this interface is growing unstably and only used by minecraftConn
	// Context returns the context of the connection.
	// This Context is canceled on Close and can be used to attach more context values to a connection.
	Context() context.Context
	// Close closes the connection, if not already, and calls SessionHandler.Disconnected.
	// It is okay to call this method multiple times.
	// If the connection is in a closing state Close blocks until the connection completed the close.
	// To check whether a connection is closed use Closed.
	Close() error

	// State returns the current state of the connection.
	State() *state.Registry

	// Protocol returns the protocol version of the connection.
	Protocol() proto.Protocol

	// RemoteAddr returns the remote address of the connection.
	RemoteAddr() net.Addr
	// LocalAddr returns the local address of the connection.
	LocalAddr() net.Addr

	// Type returns the connection type of the connection.
	Type() phase.ConnectionType
	// SetType sets the connection type of the connection.
	SetType(phase.ConnectionType)

	// ActiveSessionHandler returns the session handler of the connection.
	ActiveSessionHandler() SessionHandler
	// SetActiveSessionHandler sets the session handler for this connection,
	// calls Deactivated() on the previous handler and Activated() on the new handler.
	SetActiveSessionHandler(*state.Registry, SessionHandler)
	// SwitchSessionHandler switches the active session handler to the respective registry one.
	// Returns true if the session handler was switched or is already in the respective state.
	// Returns false if the session handler does not exist for the state.
	SwitchSessionHandler(*state.Registry) bool
	// AddSessionHandler adds a session handler for the respective registry that will be used
	// when calling SwitchSessionHandler on the same registry.
	AddSessionHandler(*state.Registry, SessionHandler)

	// SetAutoReading sets whether the connection should automatically read packets from the underlying connection.
	// Default is true.
	SetAutoReading(bool)

	// SetOutboundState switches only the connection's outbound writer state.
	// Use this for protocol phases where the local reader must remain in its
	// current state until the peer confirms its transition.
	SetOutboundState(state *state.Registry)

	StateChanger
	PacketWriter

	Reader() Reader // Only use if you know what you are doing!
	Writer() Writer
	EnablePlayPacketQueue()
}

// Closed returns true if the connection is closed.
func Closed(c interface{ Context() context.Context }) bool {
	return c.Context().Err() != nil
}

// PacketWriter is the interface for writing packets to the underlying connection.
type PacketWriter interface {
	// WritePacket writes a packet to the connection's
	// write buffer and flushes the complete buffer afterward.
	//
	// The connection will be closed on any error encountered!
	WritePacket(p proto.Packet) (err error)
	// Write encodes and writes payload to the connection's
	// write buffer and flushes the complete buffer afterward.
	Write(payload []byte) (err error)

	// BufferPacket writes a packet into the connection's write buffer.
	BufferPacket(packet proto.Packet) (err error)
	// BufferPayload writes payload (containing packet id + data) to the connection's write buffer.
	BufferPayload(payload []byte) (err error)
	// WriteCoalesced writes payload (containing packet id + data) to the
	// connection's write buffer and makes sure the buffer is flushed within a
	// short window (coalescedFlushDelay) instead of right away. A burst of
	// forwarded packets then leaves as one socket write instead of one write
	// per packet. Any immediate write or flush also sends what is pending, so
	// packet order is preserved.
	WriteCoalesced(payload []byte) (err error)
	// Flush flushes the buffered data to the connection.
	Flush() error
}

// StateChanger updates state of a connection.
type StateChanger interface {
	// SetProtocol switches the connection's protocol version.
	SetProtocol(proto.Protocol)
	// SetState switches the connection's state.
	SetState(state *state.Registry)
	// SetCompressionThreshold sets the compression threshold of the connection.
	// packet.SetCompression should be sent beforehand.
	SetCompressionThreshold(threshold int) error
	// EnableEncryption takes the secret key negotiated between the client and
	// the server to enable encryption on the connection.
	EnableEncryption(secret []byte) error
}

// SessionHandler handles received packets from the associated connection.
//
// Since connections transition between states packets need to be handled differently,
// this behaviour is divided between sessions by session handlers.
type SessionHandler interface {
	HandlePacket(pc *proto.PacketContext) // Called to handle incoming known or unknown packet.
	Disconnected()                        // Called when connection is closing, to teardown the session.

	Activated()   // Called when the connection is now managed by this SessionHandler.
	Deactivated() // Called when the connection is no longer managed by this SessionHandler.
}

// NewMinecraftConn returns a new MinecraftConn and the func to start the blocking read-loop.
func NewMinecraftConn(
	ctx context.Context,
	base net.Conn,
	direction proto.Direction,
	readTimeout time.Duration,
	writeTimeout time.Duration,
	compressionLevel int,
	packetLimiter *packetlimiter.Limiter,
) (conn MinecraftConn, startReadLoop func()) {
	in := proto.ServerBound  // reads from client are server bound (proxy <- client)
	out := proto.ClientBound // writes to client are client bound (proxy -> client)
	logName := "client"
	if direction == proto.ClientBound { // if is a backend server connection
		in = proto.ClientBound  // reads from backend are client bound (proxy <- backend)
		out = proto.ServerBound // writes to backend are server bound (proxy -> backend)
		logName = "server"
	}

	log := logr.FromContextOrDiscard(ctx).WithName(logName)
	ctx = logr.NewContext(ctx, log)

	ctx, cancel := context.WithCancel(ctx)
	c := &minecraftConn{
		log:           log,
		c:             base,
		ctx:           ctx,
		cancelCtx:     cancel,
		readTimeout:   readTimeout,
		writeTimeout:  writeTimeout,
		rd:            NewReaderWithContext(ctx, base, in, readTimeout, log),
		wr:            NewWriter(base, out, writeTimeout, compressionLevel, log),
		state:         state.Handshake,
		connType:      phase.Undetermined,
		direction:     direction,
		autoReading:   newStateControl(true),
		packetLimiter: packetLimiter,
	}
	c.protocol.Store(int32(version.Minecraft_1_7_2.Protocol))
	c.sessionHandlerMu.sessionHandlers = make(map[*state.Registry]SessionHandler)
	return c, c.startReadLoop
}

// minecraftConn is a Minecraft connection.
// It may be the connection of client -> proxy or proxy -> backend server.
type minecraftConn struct {
	c         net.Conn    // underlying connection
	log       logr.Logger // connections own logger
	direction proto.Direction

	// readTimeout and writeTimeout are the configured budgets this connection
	// installed on its socket. They are kept so a close on one of them can be
	// named (DeadlineClose) and logged with the budget it exceeded.
	readTimeout  time.Duration
	writeTimeout time.Duration
	// deadlineClose records the configured deadline that closed this
	// connection, if Gate closed it on one.
	deadlineClose atomic.Pointer[deadlineClose]

	rd Reader
	wr Writer

	autoReading   *stateControl          // Whether the connection should automatically read packets from the underlying connection.
	packetLimiter *packetlimiter.Limiter // Per-connection serverbound rate limiter; nil disables it (e.g. backend connections).

	ctx       context.Context // is canceled when connection closed
	cancelCtx context.CancelFunc
	// closeState makes teardown single-owner without blocking concurrent Close
	// callers: re-entrant Close from Disconnected must return ErrClosedConn
	// instead of deadlocking on sync.Once.
	closeState      atomic.Int32
	knownDisconnect atomic.Bool // Silences disconnect (any error is known)
	// closed is set at the top of closeKnown and checked under codecMu by
	// write paths so a buffered write cannot succeed after teardown starts.
	closed atomic.Bool

	protocol atomic.Int32 // Client's protocol version.

	// coalescedFlushPending is set while a flush of WriteCoalesced payloads is
	// scheduled, so a burst arms a single timer.
	coalescedFlushPending atomic.Bool

	// codecMu orders stream-transform toggles (compression/encryption) against
	// in-flight reads and writes. Codec operations take RLock; toggles take
	// Lock and swap both directions atomically relative to traffic.
	codecMu sync.RWMutex

	// stateChangeMu serializes state transitions relative to each other
	// without holding c.mu across the encoder lock.
	stateChangeMu sync.Mutex

	mu              sync.RWMutex         // Protects following fields
	state           *state.Registry      // Client state.
	connType        phase.ConnectionType // Connection type
	playPacketQueue *queue.PlayPacketQueue

	sessionHandlerMu struct {
		sync.RWMutex
		activeSessionHandler SessionHandler                     // The current session handler.
		sessionHandlers      map[*state.Registry]SessionHandler // Session handlers by state.
	}
}

var tracer = otel.Tracer("netmc")

// StartReadLoop is the main goroutine of this connection and
// reads packets to pass them further to the current SessionHandler.
// Close will be called on method return.
func (c *minecraftConn) startReadLoop() {
	ctx, span := tracer.Start(c.ctx, "startReadLoop", trace.WithAttributes(
		attribute.String("net.peer.ip", c.RemoteAddr().String()),
		attribute.String("net.transport", c.c.RemoteAddr().Network()),
	))
	defer span.End()

	bytesRead := int64(0)
	defer func() { span.SetAttributes(attribute.Int64("net.bytes_read", bytesRead)) }()

	// Make sure to close connection on return, if not already closed
	defer func() { _ = c.closeKnown(false) }()

	debug := c.log.V(1)

	next := func() bool {
		// Wait until auto reading is enabled, if not already
		c.autoReading.Wait()

		// Read next packet from underlying connection.
		packetCtx, err := c.readPacket()
		if err != nil {
			if errors.Is(err, ErrReadPacketRetry) {
				// Sleep briefly and try again
				time.Sleep(time.Millisecond * 5)
				return true
			}
			if isDeadlineExceeded(err) {
				c.RecordDeadlineClose(DeadlineRead, c.readTimeout)
			}
			return false
		}
		bytesRead += int64(packetCtx.BytesRead)

		// Enforce the per-connection serverbound packet rate limit (nil/disabled
		// for backend connections and when not configured).
		if !c.packetLimiter.Account(packetCtx.BytesRead) {
			c.log.Info("serverbound packet rate limit exceeded, closing connection",
				"remoteAddr", c.c.RemoteAddr())
			return false
		}

		// TODO wrap packetCtx into struct with source info
		// (minecraftConn) and chain into packet interceptor to...
		//  - packet interception
		//  - statistics / count bytes
		//  - in turn call session handler

		sessionHandler := c.ActiveSessionHandler()

		if debug.Enabled() && packetCtx.KnownPacket() {
			_, span := tracer.Start(ctx, "HandlePacket", trace.WithAttributes(
				attribute.String("packet.type", fmt.Sprintf("%T", packetCtx.Packet)),
				attribute.String("packet.dump", fmt.Sprintf("%+v", spew.Sdump(packetCtx.Packet))),
				attribute.Stringer("packet.direction", c.direction),
				attribute.Stringer("conn.state", c.State()),
				attribute.String("conn.sessionHandler", fmt.Sprintf("%T", sessionHandler)),
			))
			defer span.End()
		}

		// Handle packet by connection's session handler.
		sessionHandler.HandlePacket(packetCtx)
		return true
	}

	// Using two for loops to optimize for calling "defer, recover" less often
	// and be able to continue the loop in case of panic.

	cond := func() bool { return !Closed(c) && next() }
	loop := func() (ok bool) {
		defer func() { // Catch any panics
			if r := recover(); r != nil {
				c.log.Error(nil, "recovered panic in packets read loop", "panic", r)
				ok = true // recovered, keep going
			}
		}()
		for cond() {
		}
		return false
	}

	for loop() {
	}
}

func (c *minecraftConn) Reader() Reader { return c.rd }
func (c *minecraftConn) Writer() Writer { return c.wr }

func (c *minecraftConn) readPacket() (*proto.PacketContext, error) {
	c.codecMu.RLock()
	defer c.codecMu.RUnlock()
	return c.rd.ReadPacket()
}

// isClosed reports whether the connection has started closing. Callers on the
// write path hold codecMu for reading while checking it.
func (c *minecraftConn) isClosed() bool {
	return c.closed.Load() || Closed(c)
}

// WriteTimeout returns the configured per-flush write budget of this
// connection. netmc.CloseWith uses it to bound a farewell write even when the
// underlying socket ignores SetWriteDeadline.
func (c *minecraftConn) WriteTimeout() time.Duration { return c.writeTimeout }

func (c *minecraftConn) SetAutoReading(enabled bool) {
	c.log.V(1).Info("update auto reading", "enabled", enabled)
	c.autoReading.SetState(enabled)
}

func (c *minecraftConn) Context() context.Context { return c.ctx }

func (c *minecraftConn) Flush() error {
	if c.isClosed() {
		return ErrClosedConn
	}
	err := c.flushWriter()
	if err != nil {
		c.closeOnWriteErr(err)
	}
	return err
}

// flushWriter flushes staged bytes without holding codecMu: the writer's own
// flush lock orders socket I/O behind any transform toggle and never blocks
// encoding or toggles on a stalled socket.
func (c *minecraftConn) flushWriter() error {
	err := c.wr.Flush()
	if err == nil && c.isClosed() {
		err = ErrClosedConn
	}
	return err
}

func (c *minecraftConn) WritePacket(p proto.Packet) (err error) {
	// Buffer and encode under the codec boundary, then release it before the
	// socket flush. A stalled socket must not hold codecMu across I/O or delay
	// encryption/compression toggles.
	c.codecMu.RLock()
	if c.isClosed() {
		c.codecMu.RUnlock()
		return ErrClosedConn
	}
	if err = c.bufferPacket(p, true); err != nil {
		c.codecMu.RUnlock()
		c.closeOnWriteErr(err, "bufferPacket", fmt.Sprintf("%T", p))
		return err
	}
	if err == nil && c.isClosed() {
		err = ErrClosedConn
	}
	c.codecMu.RUnlock()
	if err != nil {
		c.closeOnWriteErr(err, "bufferPacket", fmt.Sprintf("%T", p))
		return err
	}
	err = c.flushWriter()
	if err != nil {
		c.closeOnWriteErr(err)
	}
	return err
}

// WritePacketInState encodes and flushes p only if the connection's encoder is
// currently in expectedState. The state check and encoding happen atomically
// under the encoder lock, preventing a concurrent SetState from encoding p
// under a different state's registry.
func (c *minecraftConn) WritePacketInState(expectedState *state.Registry, p proto.Packet) (written bool, err error) {
	w, ok := c.wr.(interface {
		WritePacketInState(*state.Registry, proto.Packet) (int, bool, error)
	})
	if !ok {
		if expectedState != nil && c.State() != expectedState {
			return false, nil
		}
		err = c.WritePacket(p)
		return err == nil, err
	}
	c.codecMu.RLock()
	if c.isClosed() {
		c.codecMu.RUnlock()
		return false, ErrClosedConn
	}
	_, written, err = w.WritePacketInState(expectedState, p)
	if err != nil {
		c.codecMu.RUnlock()
		c.closeOnWriteErr(err, "WritePacketInState", fmt.Sprintf("%T", p))
		return false, err
	}
	if !written {
		c.codecMu.RUnlock()
		return false, nil
	}
	if c.isClosed() {
		c.codecMu.RUnlock()
		c.closeOnWriteErr(ErrClosedConn, "WritePacketInState", fmt.Sprintf("%T", p))
		return false, ErrClosedConn
	}
	c.codecMu.RUnlock()
	err = c.flushWriter()
	if err != nil {
		c.closeOnWriteErr(err)
		return false, err
	}
	return true, nil
}

func (c *minecraftConn) Write(payload []byte) (err error) {
	c.codecMu.RLock()
	if c.isClosed() {
		c.codecMu.RUnlock()
		return ErrClosedConn
	}
	_, err = c.wr.Write(payload)
	writeFailed := err != nil
	if err == nil && c.isClosed() {
		err = ErrClosedConn
	}
	c.codecMu.RUnlock()
	if err != nil {
		if writeFailed {
			c.closeOnWriteErr(err, "writePayloadLen", len(payload))
		} else {
			c.closeOnWriteErr(err)
		}
		return err
	}
	err = c.flushWriter()
	if err != nil {
		c.closeOnWriteErr(err)
	}
	return err
}

// coalescedFlushDelay bounds how long a WriteCoalesced payload waits in the
// write buffer. A backend sends a tick's packets as a burst of small writes;
// flushing each one costs a syscall and a TCP segment (Go sets TCP_NODELAY),
// which on a small shared-CPU proxy is most of its CPU time. One millisecond
// collects a burst and stays far below a tick (50ms) and any network RTT.
const coalescedFlushDelay = time.Millisecond

func (c *minecraftConn) WriteCoalesced(payload []byte) (err error) {
	if err = c.BufferPayload(payload); err != nil {
		return err
	}
	if c.coalescedFlushPending.CompareAndSwap(false, true) {
		time.AfterFunc(coalescedFlushDelay, c.flushCoalesced)
	}
	return nil
}

// flushCoalesced flushes the payloads WriteCoalesced buffered. The pending
// flag is cleared before flushing, so a payload buffered concurrently is
// either carried by this flush or arms the next one; nothing is stranded.
func (c *minecraftConn) flushCoalesced() {
	c.coalescedFlushPending.Store(false)
	if Closed(c) {
		return
	}
	_ = c.Flush()
}

func (c *minecraftConn) BufferPacket(packet proto.Packet) (err error) {
	c.codecMu.RLock()
	if c.isClosed() {
		c.codecMu.RUnlock()
		return ErrClosedConn
	}
	err = c.bufferPacket(packet, true)
	if err == nil && c.isClosed() {
		err = ErrClosedConn
	}
	c.codecMu.RUnlock()
	if err != nil {
		c.closeOnWriteErr(err, "bufferPacket", fmt.Sprintf("%T", packet))
	}
	return err
}

// bufferNoQueue is a helper func to buffer a packet without queuing it.
// Caller must hold codecMu for reading and handle any returned error.
func (c *minecraftConn) bufferNoQueue(packet proto.Packet) error {
	return c.bufferPacket(packet, false)
}

// bufferPacket buffers packet with the current codec state.
// Caller must hold codecMu for reading and handle any returned error.
func (c *minecraftConn) bufferPacket(packet proto.Packet, canQueue bool) (err error) {
	if c.isClosed() {
		return ErrClosedConn
	}
	if canQueue {
		queued, queueErr := c.queuePlayPacket(packet)
		if queueErr != nil {
			return queueErr
		}
		if queued {
			if c.isClosed() {
				return ErrClosedConn
			}
			// Packet was queued, don't write it now
			c.log.V(1).Info("queued packet", "packet", fmt.Sprintf("%T", packet))
			return nil
		}
	}
	_, err = c.wr.WritePacket(packet)
	if err == nil && c.isClosed() {
		return ErrClosedConn
	}
	return err
}

// queuePlayPacket enqueues packet on the active play packet queue while
// holding c.mu, so a concurrent state transition cannot detach and release the
// queue between reading the pointer and enqueueing. Queue only touches its own
// in-memory deque, so holding c.mu here never blocks on socket I/O.
func (c *minecraftConn) queuePlayPacket(packet proto.Packet) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.playPacketQueue == nil {
		return false, nil
	}
	return c.playPacketQueue.Queue(packet)
}

// BufferPayload writes payload (containing packet id + data) to the connection's write buffer.
func (c *minecraftConn) BufferPayload(payload []byte) (err error) {
	c.codecMu.RLock()
	if c.isClosed() {
		c.codecMu.RUnlock()
		return ErrClosedConn
	}
	_, err = c.wr.Write(payload)
	if err == nil && c.isClosed() {
		err = ErrClosedConn
	}
	c.codecMu.RUnlock()
	if err != nil {
		c.closeOnWriteErr(err, "bufferPayloadLen", len(payload))
	}
	return err
}

func (c *minecraftConn) closeOnWriteErr(err error, logKeysAndValues ...any) {
	if err == nil {
		return
	}
	// Record the cause before closing: Close runs the session handler's
	// Disconnected, which reports the reason to the player through
	// DeadlineClose.
	writeDeadline := c.writeTimeout > 0 && isDeadlineExceeded(err)
	if writeDeadline {
		c.RecordDeadlineClose(DeadlineWrite, c.writeTimeout)
	}
	observeMinecraftTerminalIO(c.c, terminalIODirectionWrite, classifyTerminalWriteError(err), 0, 0)
	_ = c.Close()
	if errors.Is(err, ErrClosedConn) {
		return // Don't log this error
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && errs.IsConnClosedErr(opErr.Err) {
		return // Don't log this error
	}
	// A write-deadline close is how a backend or client that stops reading is
	// reaped, so it is logged at production verbosity with the budget that
	// fired. It is countable there and nowhere else: the socket is closed right
	// after, and the peer is never named by anyone else.
	if writeDeadline {
		attrs := []any{"closeKind", string(DeadlineWrite), "writeTimeout", c.writeTimeout}
		if c.c.RemoteAddr() != nil {
			attrs = append(attrs, "peer", c.c.RemoteAddr().String())
		}
		c.log.Error(err, "write deadline exceeded, closing connection", append(attrs, logKeysAndValues...)...)
		return
	}
	log := c.log.V(1)
	if !log.Enabled() {
		return
	}
	log.Info("error writing packet, closing connection", append(logKeysAndValues, "error", err)...)
}

// isDeadlineExceeded reports whether err is a deadline Gate installed on the
// socket expiring, as opposed to any other network failure.
func isDeadlineExceeded(err error) bool {
	if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	// ETIMEDOUT is the kernel giving up on retransmissions or keepalives, not a
	// deadline Gate installed, and net.Error.Timeout() reports it as one - so it
	// is excluded before that fallback, or a stalled network path would be
	// reported as our budget firing.
	if errors.Is(err, syscall.ETIMEDOUT) {
		return false
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func (c *minecraftConn) Close() error {
	return c.closeKnown(true)
}

// ErrClosedConn indicates a connection is already closed.
var ErrClosedConn = errors.New("connection is closed")

const (
	connOpen int32 = iota
	connClosing
	connClosed
)

func (c *minecraftConn) closeKnown(markKnown bool) (err error) {
	if !c.closeState.CompareAndSwap(connOpen, connClosing) {
		return ErrClosedConn
	}
	// Set the teardown flag before doing anything else: a write that
	// starts after this point must fail instead of buffering into a
	// connection that is about to close.
	c.closed.Store(true)
	defer c.SetAutoReading(true) // free the read loop in case auto reading is disabled

	if markKnown {
		c.knownDisconnect.Store(true)
	}

	c.cancelCtx()
	err = c.c.Close()

	if sh := c.ActiveSessionHandler(); sh != nil {
		sh.Disconnected()

		if p, ok := sh.(interface{ PlayerLog() logr.Logger }); ok && !c.knownDisconnect.Load() {
			p.PlayerLog().Info("player has disconnected", "sessionHandler", fmt.Sprintf("%T", sh))
		}
	}
	c.closeState.Store(connClosed)
	return err
}

// CloseWith closes the connection after writing the packet.
//
// The farewell write must never be able to hold the close: the close is what
// runs the session handler's Disconnected, and for a player connection that
// teardown is what releases the registration (unregisterConnection). A peer
// that stopped reading blocks the write, and the connection's own write budget
// cannot always end it - a wrapper whose SetWriteDeadline reports success
// without arming anything blocks forever. The Connect edge hands Gate exactly
// such a connection: moxy's tunnel streamConn returns nil from the deadline
// setters because the libp2p stream underneath has no deadline support. The
// fallback close below enforces the budget from Gate's side, so the teardown
// (and the release of the name) no longer depends on the peer reading.
//
// Because the budget of the parameterless form comes from the connection
// (writeBudget -> WriteTimeout), a wrapper must forward WriteTimeout for that
// form to have a bound at all: a wrapper that forwards nothing is unbounded
// here, which is why the duplicate-login supersede passes an explicit budget
// (CloseWithBudget) instead of relying on the connection. Gate's own wrapper,
// connectedPlayer, forwards it and the budget close it performs stays
// reportable through it (see DeadlineCloseRecorder).
func CloseWith(c MinecraftConn, packet proto.Packet) (err error) {
	return CloseWithBudget(c, packet, 0)
}

// CloseWithBudget is CloseWith with an explicit bound on the farewell write.
// A budget of 0 uses the connection's own write budget (see CloseWith); a
// caller that must not wait for a client that stopped reading - the duplicate
// login supersede, where a login is waiting on this close - passes a short one.
func CloseWithBudget(c MinecraftConn, packet proto.Packet, budget time.Duration) (err error) {
	if Closed(c) {
		return ErrClosedConn
	}
	stopFarewellBudget := enforceWriteBudgetOnClose(c, budget)
	defer stopFarewellBudget()
	var writeErr error
	defer func() {
		closeErr := c.Close()
		switch {
		case writeErr != nil && closeErr != nil && !errors.Is(closeErr, ErrClosedConn):
			err = errors.Join(writeErr, closeErr)
		case writeErr != nil:
			err = writeErr
		default:
			err = closeErr
		}
	}()

	//c.mu.Lock()
	//p := c.protocol
	//s := c.state
	//c.mu.Unlock()

	//is18 := p.GreaterEqual(proto.Minecraft_1_8)
	//isLegacyPing := s == state.Handshake || s == state.Status
	//if is18 || isLegacyPing {
	if mc, ok := c.(*minecraftConn); ok {
		mc.knownDisconnect.Store(true)
	}
	writeErr = c.WritePacket(packet)
	//} else {
	// ??? 1.7.x versions have a race condition with switching protocol versions,
	// so just explicitly close the connection after a short while.
	// c.setAutoReading(false)
	//go func() {
	//	time.Sleep(time.Millisecond * 250)
	//	c.knownDisconnect.Store(true)
	//	_ = c.WritePacket(packet)
	//}()
	//}
	return
}

// enforceWriteBudgetOnClose closes c when its write budget expires while the
// caller is still blocked in a farewell write, and returns a func that cancels
// the fallback once the write returned on its own.
//
// A connection that honors SetWriteDeadline normally returns first and stops
// the timer; one that ignores deadlines can otherwise never be closed from this
// path at all.
//
// The cause is recorded through DeadlineCloseRecorder, not on the concrete
// connection type: c is usually a wrapper (connectedPlayer on the player path),
// and the caller reads the cause back off that same wrapper with DeadlineClose.
// A wrapper that does not forward the recorder still gets the bound when the
// caller passed a budget; it just cannot report why it was closed.
func enforceWriteBudgetOnClose(c MinecraftConn, budget time.Duration) (stop func()) {
	if budget <= 0 {
		budget = writeBudget(c)
	}
	if budget <= 0 {
		return func() {}
	}
	timer := time.AfterFunc(budget, func() {
		if rec, ok := c.(interface{ FarewellBudgetExceeded(time.Duration) }); ok {
			rec.FarewellBudgetExceeded(budget)
		}
		_ = c.Close()
	})
	return func() { timer.Stop() }
}

// FarewellBudgetExceeded records and logs that this connection's farewell write
// spent its budget, which is what closed it.
func (c *minecraftConn) FarewellBudgetExceeded(budget time.Duration) {
	// Record it as one of Gate's own configured deadlines so the session
	// handler reports "closed on a budget" and the budget that fired, rather
	// than an unexplained close.
	c.RecordDeadlineClose(DeadlineWrite, budget)
	c.log.Info("farewell write exceeded the write budget, closing connection",
		"writeTimeout", budget)
}

// writeBudget returns the connection's configured per-flush write budget, or 0
// when the connection cannot name one.
func writeBudget(c MinecraftConn) time.Duration {
	if b, ok := c.(interface{ WriteTimeout() time.Duration }); ok {
		return b.WriteTimeout()
	}
	return 0
}

// KnownDisconnect returns true if the connection was or will be expectedly closed by the server.
func KnownDisconnect(c MinecraftConn) bool {
	if mc, ok := c.(*minecraftConn); ok {
		return mc.knownDisconnect.Load()
	}
	return false
}

// CloseUnknown closes the connection on for an unexpected disconnect.
// Use MinecraftConn.Close to prevent logging of disconnects that are expected.
func CloseUnknown(c MinecraftConn) error {
	if mc, ok := c.(*minecraftConn); ok {
		return mc.closeKnown(false)
	}
	return c.Close()
}

func (c *minecraftConn) RemoteAddr() net.Addr {
	return c.c.RemoteAddr()
}

func (c *minecraftConn) LocalAddr() net.Addr {
	return c.c.LocalAddr()
}

func (c *minecraftConn) Protocol() proto.Protocol {
	return proto.Protocol(c.protocol.Load())
}

func (c *minecraftConn) SetProtocol(protocol proto.Protocol) {
	c.protocol.Store(int32(protocol))
	c.rd.SetProtocol(protocol)
	c.wr.SetProtocol(protocol)
	// TODO remove minecraft de/encoder when legacy handshake handling
}

func (c *minecraftConn) State() *state.Registry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}

func (c *minecraftConn) SetState(s *state.Registry) {
	c.stateChangeMu.Lock()
	defer c.stateChangeMu.Unlock()
	// Update codec registries without holding c.mu: the encoder holds its
	// lock across packet.Encode, and a plugin packet Encode callback may call
	// c.State() (c.mu.RLock). Holding c.mu here would invert that lock order
	// and deadlock with a concurrent write.
	c.rd.SetState(s)
	c.wr.SetState(s)

	c.mu.Lock()
	prevState := c.state
	c.state = s
	releaseQueue := c.ensurePlayPacketQueue(s.State) // 1.20.2+
	c.mu.Unlock()

	// Release outside c.mu: buffering and flushing may block on the socket and
	// a failed write closes the connection, whose Disconnected callback can
	// read connection state and would deadlock while c.mu is held.
	c.releasePlayPacketQueue(releaseQueue)

	if prevState != s {
		c.log.V(1).Info("update state", "previous", prevState, "new", s)
	}
}

func (c *minecraftConn) SetOutboundState(s *state.Registry) {
	c.stateChangeMu.Lock()
	defer c.stateChangeMu.Unlock()
	// Do not hold c.mu across wr.SetState for the same lock-order reason as
	// SetState: Encoder.mu is held across packet.Encode, which may read
	// c.State() under c.mu.RLock.
	c.wr.SetState(s)

	c.mu.Lock()
	releaseQueue := c.ensurePlayPacketQueue(s.State)
	c.mu.Unlock()

	c.releasePlayPacketQueue(releaseQueue)

	c.log.V(1).Info("update outbound state", "new", s)
}

func (c *minecraftConn) EnablePlayPacketQueue() {
	c.mu.Lock()
	c.activatePlayPacketQueue()
	c.mu.Unlock()
}

// calling function must hold c.mu
func (c *minecraftConn) activatePlayPacketQueue() {
	// Activate the play packet queue if not already
	if c.playPacketQueue == nil {
		c.playPacketQueue = queue.NewPlayPacketQueue(
			proto.Protocol(c.protocol.Load()), c.Writer().Direction())
	}
}

// ensurePlayPacketQueue ensures the play packet queue is activated or deactivated
// when the connection enters or leaves the play state, and returns a detached
// queue that the caller must release after unlocking c.mu. See PlayPacketQueue.
//
// Calling function must hold c.mu.
func (c *minecraftConn) ensurePlayPacketQueue(newState states.State) *queue.PlayPacketQueue {
	if newState == states.ConfigState { // state exists since 1.20.2+
		c.activatePlayPacketQueue()
		return nil
	}

	// Detach the queue; its ReleaseQueue callbacks run outside c.mu.
	releaseQueue := c.playPacketQueue
	c.playPacketQueue = nil
	return releaseQueue
}

func (c *minecraftConn) releasePlayPacketQueue(q *queue.PlayPacketQueue) {
	if q == nil {
		return
	}
	err := q.ReleaseQueue(func(packet proto.Packet) error {
		c.codecMu.RLock()
		defer c.codecMu.RUnlock()
		if c.isClosed() {
			return ErrClosedConn
		}
		err := c.bufferNoQueue(packet)
		if err == nil && c.isClosed() {
			return ErrClosedConn
		}
		return err
	}, c.flushWriter)
	if err != nil {
		c.closeOnWriteErr(err, "releasePlayPacketQueue")
		c.log.Error(err, "error releasing play packet queue")
	}
}

func (c *minecraftConn) Type() phase.ConnectionType {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connType
}

func (c *minecraftConn) SetType(connType phase.ConnectionType) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connType = connType
}

func (c *minecraftConn) ActiveSessionHandler() SessionHandler {
	c.sessionHandlerMu.RLock()
	defer c.sessionHandlerMu.RUnlock()
	return c.sessionHandlerMu.activeSessionHandler
}

func (c *minecraftConn) AddSessionHandler(registry *state.Registry, handler SessionHandler) {
	if registry == nil {
		panic("registry must not be nil")
	}
	if handler == nil {
		panic("handler must not be nil")
	}

	c.sessionHandlerMu.Lock()
	defer c.sessionHandlerMu.Unlock()

	if registry == c.State() {
		// Handler would overwrite the current handler
		c.log.Info("AddSessionHandler: session handler already exists for state", "state", registry.String())
		return
	}

	c.sessionHandlerMu.sessionHandlers[registry] = handler
	c.log.V(1).WithName("AddSessionHandler").
		Info("added session handler", "state", registry.String(), "handler", fmt.Sprintf("%T", handler))
}

func (c *minecraftConn) SetActiveSessionHandler(registry *state.Registry, handler SessionHandler) {
	if registry == nil {
		panic("registry must not be nil")
	}

	c.sessionHandlerMu.Lock()

	if c.sessionHandlerMu.activeSessionHandler != nil {
		c.sessionHandlerMu.activeSessionHandler.Deactivated()
	}

	c.sessionHandlerMu.sessionHandlers[registry] = handler
	c.sessionHandlerMu.activeSessionHandler = handler
	c.SetState(registry)

	// Note: While a better practice anyway,
	// we need to call Unlock before handler.Activated()
	// to prevent deadlock pre-1.20.2 by clientAuthSessionHandler's completeLoginProtocolPhaseAndInitialize
	c.sessionHandlerMu.Unlock()

	handler.Activated()

	c.log.V(1).WithName("SetActiveSessionHandler").
		Info("set session handler", "state", registry.String(), "handler", fmt.Sprintf("%T", handler))
}

func (c *minecraftConn) SwitchSessionHandler(registry *state.Registry) bool {
	if registry == nil {
		panic("registry must not be nil")
	}

	c.sessionHandlerMu.Lock()

	handler, ok := c.sessionHandlerMu.sessionHandlers[registry]
	if !ok {
		c.sessionHandlerMu.Unlock()
		return false
	}

	if c.sessionHandlerMu.activeSessionHandler == handler {
		c.SetState(registry)
		c.sessionHandlerMu.Unlock()

		// The handler is already active, no need to switch
		c.log.V(1).WithName("SwitchSessionHandler").Info("session handler already active, no need to switch", "state", registry.String(), "handler", fmt.Sprintf("%T", handler))
		return true
	}

	if c.sessionHandlerMu.activeSessionHandler != nil {
		c.sessionHandlerMu.activeSessionHandler.Deactivated()
	}

	c.sessionHandlerMu.activeSessionHandler = handler
	c.SetState(registry)
	// Unlock before Activated: an activated handler may call back into the
	// connection (for example authSessionHandler activating the play handler).
	c.sessionHandlerMu.Unlock()
	handler.Activated()

	c.log.V(1).WithName("SwitchSessionHandler").
		Info("switched session handler", "state", registry.String(), "handler", fmt.Sprintf("%T", handler))

	return true
}

// SetCompressionThreshold sets the compression threshold on the connection.
// You are responsible for sending packet.SetCompression beforehand.
func (c *minecraftConn) SetCompressionThreshold(threshold int) error {
	c.log.V(1).Info("update compression", "threshold", threshold)
	c.codecMu.Lock()
	defer c.codecMu.Unlock()
	// Update the writer first: it validates the level before changing state.
	// Only enable reader compression after the writer accepted the threshold,
	// so a rejected toggle cannot leave the two directions out of sync.
	if err := c.wr.SetCompressionThreshold(threshold); err != nil {
		return err
	}
	return c.rd.SetCompressionThreshold(threshold)
}

func (c *minecraftConn) EnableEncryption(secret []byte) error {
	c.codecMu.Lock()
	defer c.codecMu.Unlock()
	// The reader validates its key and buffered bytes before mutating. Install
	// it first, then the writer; if the writer cannot flush/install its cipher,
	// restore the reader to plaintext so a failed toggle changes neither side.
	if err := c.rd.EnableEncryption(secret); err != nil {
		return err
	}
	if err := c.wr.EnableEncryption(secret); err != nil {
		if rb, ok := c.rd.(interface{ disableEncryption() }); ok {
			rb.disableEncryption()
		}
		return err
	}
	return nil
}

// SessionEncrypter is implemented by connections that can switch encryption on
// per direction, which is what Minecraft 26.4+ sessions need: each direction has
// its own AES key and IV. It is a separate interface so connection wrappers and
// test doubles that only implement StateChanger keep working; use Assert to get
// it from a MinecraftConn.
type SessionEncrypter interface {
	// EnableDirectionalEncryption sets the outbound (to the peer) and inbound
	// (from the peer) AES/CFB8 keys and IVs.
	EnableDirectionalEncryption(sendKey, sendIV, recvKey, recvIV []byte) error
}

var _ SessionEncrypter = (*minecraftConn)(nil)

// directionalEncrypter is the optional capability of the reader and writer
// implementations. Keeping it off the Reader/Writer interfaces avoids forcing
// every wrapper and test double to implement it.
type directionalEncrypter interface {
	EnableDirectionalEncryption(key, iv []byte) error
}

func (c *minecraftConn) EnableDirectionalEncryption(sendKey, sendIV, recvKey, recvIV []byte) error {
	c.codecMu.Lock()
	defer c.codecMu.Unlock()
	w, ok := c.wr.(directionalEncrypter)
	if !ok {
		return errors.New("connection writer does not support per-direction encryption")
	}
	r, ok := c.rd.(directionalEncrypter)
	if !ok {
		return errors.New("connection reader does not support per-direction encryption")
	}
	if err := r.EnableDirectionalEncryption(recvKey, recvIV); err != nil {
		return err
	}
	if err := w.EnableDirectionalEncryption(sendKey, sendIV); err != nil {
		if rb, ok := c.rd.(interface{ disableEncryption() }); ok {
			rb.disableEncryption()
		}
		return err
	}
	return nil
}

// ReadBuffered reads the remaining buffered bytes from the underlying Reader.
func (c *minecraftConn) ReadBuffered() ([]byte, error) {
	c.codecMu.RLock()
	defer c.codecMu.RUnlock()
	return c.rd.ReadBuffered()
}

// Conn exports the hidden underlying connection and can be retrieved with interface assertion.
func (c *minecraftConn) Conn() net.Conn {
	return c.c
}

// maxUnwrapDepth bounds how far Assert descends through connection wrappers.
// The deepest production stack is a handful of layers (telemetry byte counter,
// ConnectionEvent close tracker, Connect tunnel session), so this only guards
// against a wrapper that unwraps to itself.
const maxUnwrapDepth = 16

// Assert is a utility func that asserts a connection implements an interface T.
//
// e.g. usage `Assert[GameProfileProvider](connection)`
//
// A wrapper that only embeds net.Conn promotes net.Conn's methods and nothing
// else, which hides every other interface the wrapped connection implements.
// Such wrappers must therefore expose the connection they wrap, and Assert
// descends through that accessor until it finds T, so wrapping stays invisible
// to interface probing.
func Assert[T any](c any) (T, bool) {
	var t T
	for depth := 0; depth < maxUnwrapDepth; depth++ {
		if i, ok := c.(T); ok {
			return i, true
		}
		switch underlying := c.(type) {
		// Conn is a hidden method used to export the underlying connection.
		case interface{ Conn() net.Conn }:
			c = underlying.Conn()
		// Unwrap is the accessor for wrappers that embed net.Conn and therefore
		// cannot declare a Conn method (Go forbids a field and a method with the
		// same name).
		case interface{ Unwrap() net.Conn }:
			c = underlying.Unwrap()
		default:
			return t, false
		}
	}
	return t, false
}

// SendKeepAlive sends a keep-alive packet to the connection if in Play state.
// This prevents a connection timeout.
func SendKeepAlive(c interface {
	State() *state.Registry
	WritePacket(proto.Packet) error
}) error {
	if c.State() == state.Play {
		return c.WritePacket(&packet.KeepAlive{
			RandomID: int64(randomUint64()),
		})
	}
	return nil
}
func randomUint64() uint64 {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf) // Always succeeds, no need to check error
	return binary.LittleEndian.Uint64(buf)
}
