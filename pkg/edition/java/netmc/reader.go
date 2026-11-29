package netmc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-logr/logr"
	"go.minekube.com/gate/pkg/edition/java/proto/codec"
	"go.minekube.com/gate/pkg/edition/java/proto/state/states"
	"go.minekube.com/gate/pkg/gate/proto"
	connectiontelemetry "go.minekube.com/gate/pkg/telemetry/connection"
	"go.minekube.com/gate/pkg/util/errs"
)

// Reader is a packet reader.
type Reader interface {
	// ReadPacket reads the next packet from the connection.
	// If the reader should retry reading the next packet, it returns ErrReadPacketRetry.
	// If the reader returns an error, it returns the connection is in a broken and should be closed.
	ReadPacket() (*proto.PacketContext, error)
	// ReadBuffered reads the remaining buffered bytes from the reader.
	// This is useful for emptying the Reader when it is not needed anymore.
	ReadBuffered() ([]byte, error)
	// ArmedReadTimeout returns the idle read budget the reader installed for its
	// most recent read: the one that fires if the peer stays silent. It is the
	// configured readTimeout, except while the connection is in the
	// CONFIGURATION state, where the configuration-phase budget applies (see
	// idleTimeout).
	ArmedReadTimeout() time.Duration
	StateChanger
}

// ErrReadPacketRetry is returned by ReadPacket when the reader should retry reading the next packet.
var ErrReadPacketRetry = errors.New("error reading packet, retry")

// NewReader returns a new packet reader. Callers that own a connection
// lifecycle can use NewReaderWithContext to expose a bounded timeout outcome.
//
// readTimeout is the general idle budget and configReadTimeout the one that
// applies while the connection is in the CONFIGURATION state; see idleTimeout
// for why the configuration state needs its own. A non-positive
// configReadTimeout falls back to readTimeout.
func NewReader(conn net.Conn, direction proto.Direction, readTimeout, configReadTimeout time.Duration, log logr.Logger) Reader {
	return NewReaderWithContext(context.Background(), conn, direction, readTimeout, configReadTimeout, log)
}

// NewReaderWithContext returns a new packet reader associated with ctx.
func NewReaderWithContext(ctx context.Context, conn net.Conn, direction proto.Direction, readTimeout, configReadTimeout time.Duration, log logr.Logger) Reader {
	readBuf := bufio.NewReader(conn)
	return &reader{
		c:                 conn,
		ctx:               ctx,
		direction:         direction,
		readTimeout:       readTimeout,
		configReadTimeout: configReadTimeout,
		log:               log.WithName("reader"),
		readBuf:           readBuf,
		Decoder:           codec.NewDecoder(readBuf, direction, log.V(2)),
	}
}

type reader struct {
	log               logr.Logger
	ctx               context.Context
	readTimeout       time.Duration
	configReadTimeout time.Duration
	// armedReadTimeout is the budget the most recent read installed, kept so a
	// deadline close can name the budget that actually fired (the configuration
	// state uses a different one than the rest of the session).
	armedReadTimeout atomic.Int64
	c                net.Conn // underlying connection
	// direction of the packets being read: ClientBound means this reader reads
	// from a backend server, ServerBound means it reads from a client.
	direction proto.Direction
	readBuf   *bufio.Reader
	*codec.Decoder
}

// idleTimeout is the idle budget the next read is armed with.
//
// readTimeout is the "the peer went silent" budget, and it is only evidence of
// a dead peer where the protocol has a liveness contract: in PLAY both sides
// keep the session alive with keep-alives, so silence there means the peer is
// gone. The CONFIGURATION state has no such contract - that phase is progressed
// by the player (Paper's Code of Conduct screen, a resource-pack download, a
// config dialog) and BOTH legs are legitimately silent while a human makes up
// their mind. Arming readTimeout there reaps a join that is working exactly as
// intended, which is what sends players to the next server in try:
// (PaperMC/Velocity#1731 is the same failure in Velocity, still open). So the
// configuration state gets its own, more generous budget instead of no budget
// at all: a peer that really died there is still reaped, just later.
func (r *reader) idleTimeout() time.Duration {
	if r.configReadTimeout > 0 {
		if st := r.Decoder.State(); st != nil && st.State == states.ConfigState {
			return r.configReadTimeout
		}
	}
	return r.readTimeout
}

// ArmedReadTimeout returns the budget the most recent read installed.
func (r *reader) ArmedReadTimeout() time.Duration {
	return time.Duration(r.armedReadTimeout.Load())
}

func (r *reader) ReadPacket() (*proto.PacketContext, error) {
	// Set read timeout to wait for client to send a packet
	budget := r.idleTimeout()
	r.armedReadTimeout.Store(int64(budget))
	_ = r.c.SetReadDeadline(time.Now().Add(budget))

	packetCtx, err := r.Decode()
	if err != nil && !errors.Is(err, proto.ErrDecoderLeftBytes) { // Ignore this error.
		if r.handleReadErr(err) {
			r.log.V(1).Info("error reading packet, recovered", "error", err)
			return nil, ErrReadPacketRetry
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			if observation, ok := connectiontelemetry.FromContext(r.ctx); ok {
				observation.Observe(r.ctx, connectiontelemetry.Closed, connectiontelemetry.Timeout)
			}
		}
		// The terminal-I/O observer sees every terminal read error, including a
		// deadline close: "Gate's own read budget fired" is exactly the class a
		// tunnel teardown needs to name. Only the log line is suppressed for it.
		class, observed, limit := classifyTerminalReadError(err)
		observeMinecraftTerminalIO(r.c, terminalIODirectionRead, class, observed, limit)
		if !isDeadlineExceeded(err) {
			// A deadline close was already logged with the budget that fired;
			// a second, debug-only line for the same event only adds noise.
			r.logCloseErr(err)
		}
		return nil, err
	}
	return packetCtx, nil
}

// logCloseErr logs the error that is about to close the connection.
//
// Read errors are debug-only by default: most of them are untrusted clients
// sending garbage, and logging those at INFO would let anyone spam the log.
// Two backend-side failures are the exception worth surfacing:
//
//   - an oversized frame, and
//   - a frame carrying a packet Gate recognises but cannot decode.
//
// In both cases Gate just closes the socket, so the backend's own log stays
// empty, the player only sees "unable to connect"/"Internal server connection
// error", and on a Connect tunnel the reason is recorded nowhere else at all.
// Both are also actionable, since the operator runs that server, and both fire
// at most once per connection, immediately before it is closed, so a misbehaving
// backend cannot flood the log with them either.
//
// A client (ServerBound) read error stays quiet, including a packet that cannot
// be decoded: keeping that silent is what stops an untrusted peer from turning
// the log into a flood primitive (see TestReaderKeepsClientPacketDecodeFailureSilent).
func (r *reader) logCloseErr(err error) {
	if r.direction == proto.ClientBound {
		var frameErr *codec.FrameTooLargeError
		if errors.As(err, &frameErr) {
			r.log.Error(err, "backend server sent a packet frame larger than the maximum allowed, closing connection",
				"peer", r.c.RemoteAddr().String(),
				"frameLength", frameErr.Length,
				"maxFrameLength", frameErr.Max)
			return
		}
		var decodeErr *codec.PacketDecodeError
		if errors.As(err, &decodeErr) {
			r.log.Error(err, "backend server sent a packet that could not be decoded, closing connection",
				"peer", r.c.RemoteAddr().String(),
				"packetType", fmt.Sprintf("%T", decodeErr.Packet),
				"packetID", decodeErr.PacketID,
				"protocol", decodeErr.Protocol)
			return
		}
	}
	r.log.V(1).Info("error reading packet, closing connection", "error", err)
}

// handles error when read the next packet
func (r *reader) handleReadErr(err error) (recoverable bool) {
	var netErr *net.OpError
	isNetErr := errors.As(err, &netErr)
	// Gate's own read budget expiring is decided first, and before the
	// silent-error branch: the decoder wraps its read errors as silent so an
	// untrusted peer cannot flood the log, which would also swallow the one
	// line that makes a silence close countable. Go also reports an expired
	// deadline as Temporary(), so it must be checked before the temporary-retry
	// branch as well - retrying our own budget is what let a silent peer end on
	// an unrelated decode error instead of on the read timeout.
	if isNetErr && isDeadlineExceeded(err) {
		r.log.Error(err, "read deadline exceeded, closing connection", r.deadlineAttrs()...)
		return false
	}
	var silentErr *errs.SilentError
	if errors.As(err, &silentErr) {
		return false
	}
	// Immediately retry for EAGAIN
	if errors.Is(err, syscall.EAGAIN) {
		return true
	}
	if isNetErr {
		if netErr.Temporary() {
			// Immediately retry for temporary network errors
			return true
		} else if errs.IsConnClosedErr(netErr.Err) {
			// Connection is already closed
			return false
		}
	}
	// Immediately break for known unrecoverable errors
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.Canceled) ||
		errors.Is(err, io.ErrNoProgress) || errors.Is(err, io.ErrClosedPipe) ||
		errors.Is(err, io.ErrShortBuffer) || errors.Is(err, syscall.EBADF) ||
		strings.Contains(err.Error(), "use of closed file") {
		return false
	}
	r.log.Error(err, "error reading next packet, unrecoverable and closing connection")
	return false
}

// deadlineAttrs names the budget that ended this connection, for the line that
// makes a silence close countable in production.
//
// The budget reported is the one the reader armed (which is the configuration
// state's budget while the connection was in it), not the configured
// readTimeout: a line that named a budget the connection never had would make
// the next investigation start from the wrong knob.
func (r *reader) deadlineAttrs() []any {
	budget := r.ArmedReadTimeout()
	if budget <= 0 {
		budget = r.readTimeout
	}
	attrs := []any{"closeKind", string(DeadlineRead), "readTimeout", budget}
	if st := r.Decoder.State(); st != nil {
		attrs = append(attrs, "state", st.String())
	}
	if addr := r.c.RemoteAddr(); addr != nil {
		attrs = append(attrs, "peer", addr.String())
	}
	return attrs
}

func (r *reader) EnableEncryption(secret []byte) error {
	decryptReader, err := codec.NewDecryptReader(r.readBuf, secret)
	if err != nil {
		return err
	}
	r.Decoder.SetReader(decryptReader)
	return nil
}

func (r *reader) SetCompressionThreshold(threshold int) error {
	r.Decoder.SetCompressionThreshold(threshold)
	return nil
}

func (r *reader) ReadBuffered() ([]byte, error) {
	b := make([]byte, r.readBuf.Buffered())
	_, err := r.readBuf.Read(b)
	return b, err
}
