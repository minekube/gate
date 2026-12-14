package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

// handshakeCleanupConn records Close calls and lets a test fail the handshake
// steps before the read loop takes ownership of the backend socket.
type handshakeCleanupConn struct {
	*testMinecraftConn
	closeCount    atomic.Int32
	bufferErr     error
	writeErr      error
	switchLoginOK bool
	wrote         chan struct{}
	wroteOnce     sync.Once
	buffered      []proto.Packet
	written       []proto.Packet
}

func newHandshakeCleanupConn() *handshakeCleanupConn {
	return &handshakeCleanupConn{
		testMinecraftConn: &testMinecraftConn{protocol: version.Minecraft_1_20_3.Protocol},
		wrote:             make(chan struct{}),
	}
}

func (c *handshakeCleanupConn) Close() error {
	c.closeCount.Add(1)
	return nil
}

func (c *handshakeCleanupConn) BufferPacket(p proto.Packet) error {
	if c.bufferErr != nil {
		return c.bufferErr
	}
	c.buffered = append(c.buffered, p)
	return c.testMinecraftConn.BufferPacket(p)
}

func (c *handshakeCleanupConn) WritePacket(p proto.Packet) error {
	if c.writeErr != nil {
		return c.writeErr
	}
	c.written = append(c.written, p)
	err := c.testMinecraftConn.WritePacket(p)
	if c.wrote != nil {
		c.wroteOnce.Do(func() { close(c.wrote) })
	}
	return err
}

func (c *handshakeCleanupConn) SwitchSessionHandler(r *state.Registry) bool {
	if r == state.Login {
		return c.switchLoginOK
	}
	return true
}

type handshakeTestDialServerInfo struct {
	ServerInfo
	conn net.Conn
	err  error
}

func (d *handshakeTestDialServerInfo) Dial(context.Context, Player) (net.Conn, error) {
	return d.conn, d.err
}

// failingHandshakeNetConn is a raw backend net.Conn whose writes fail, while
// Close is observable.
type failingHandshakeNetConn struct {
	closeCount atomic.Int32
	writeErr   error
}

func (c *failingHandshakeNetConn) Read([]byte) (int, error)  { return 0, io.EOF }
func (c *failingHandshakeNetConn) Write([]byte) (int, error) { return 0, c.writeErr }
func (c *failingHandshakeNetConn) Close() error {
	c.closeCount.Add(1)
	return nil
}
func (c *failingHandshakeNetConn) LocalAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565}
}
func (c *failingHandshakeNetConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25566}
}
func (c *failingHandshakeNetConn) SetDeadline(time.Time) error      { return nil }
func (c *failingHandshakeNetConn) SetReadDeadline(time.Time) error  { return nil }
func (c *failingHandshakeNetConn) SetWriteDeadline(time.Time) error { return nil }

type failingBackendHandshakeAddresser struct{ err error }

func (f failingBackendHandshakeAddresser) BackendHandshakeAddr(string, Player, RegisteredServer) (string, error) {
	return "", f.err
}

func newHandshakeTestServerConnection(
	t *testing.T,
	backend netmc.MinecraftConn,
	mutateConfig func(*config.Config),
	mutateProxy func(*Proxy),
) *serverConnection {
	t.Helper()
	cfg := &config.Config{}
	if mutateConfig != nil {
		mutateConfig(cfg)
	}
	p := &Proxy{cfg: cfg, log: logr.Discard(), event: event.New()}
	if mutateProxy != nil {
		mutateProxy(p)
	}
	client := &testMinecraftConn{protocol: version.Minecraft_1_20_3.Protocol}
	player := &connectedPlayer{
		MinecraftConn: client,
		sessionHandlerDeps: &sessionHandlerDeps{
			proxy:          p,
			registrar:      authTestRegistrar{},
			eventMgr:       p.event,
			configProvider: fakeConfigProvider{cfg: cfg},
		},
		log:         logr.Discard(),
		profile:     &profile.GameProfile{ID: uuid.New(), Name: "HandshakeTester"},
		virtualHost: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565},
	}
	return &serverConnection{
		server: newRegisteredServer(NewServerInfo("test-backend",
			&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25566})),
		player:     player,
		log:        logr.Discard(),
		connection: backend,
	}
}

func TestStartHandshakeClosesBackendOnPreReadLoopError(t *testing.T) {
	addrErr := errors.New("backend handshake address failed")
	bufferErr := errors.New("buffer handshake failed")
	writeErr := errors.New("write server login failed")

	tests := []struct {
		name        string
		setup       func(*handshakeCleanupConn, **Proxy)
		wantErr     error
		wantContain string
	}{
		{
			name: "handshake address error",
			setup: func(_ *handshakeCleanupConn, p **Proxy) {
				(*p).backendHandshakeAddresser = failingBackendHandshakeAddresser{err: addrErr}
			},
			wantErr: addrErr,
		},
		{
			name: "buffer handshake error",
			setup: func(c *handshakeCleanupConn, _ **Proxy) {
				c.bufferErr = bufferErr
			},
			wantErr: bufferErr,
		},
		{
			name: "switch session handler error",
			setup: func(c *handshakeCleanupConn, _ **Proxy) {
				c.switchLoginOK = false
			},
			wantContain: "error switching session handler to login",
		},
		{
			name: "write server login error",
			setup: func(c *handshakeCleanupConn, _ **Proxy) {
				c.switchLoginOK = true
				c.writeErr = writeErr
			},
			wantErr: writeErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			backend := newHandshakeCleanupConn()
			var proxyRef *Proxy
			sc := newHandshakeTestServerConnection(t, backend, nil, func(p *Proxy) {
				proxyRef = p
			})
			if tc.setup != nil {
				tc.setup(backend, &proxyRef)
			}
			readLoopStarted := false
			resultChan := make(chan *connResponse, 1)
			_, err := sc.startHandshake(context.Background(), func() {
				readLoopStarted = true
			}, resultChan)
			require.Error(t, err)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			}
			if tc.wantContain != "" {
				require.Contains(t, err.Error(), tc.wantContain)
			}
			require.False(t, readLoopStarted, "read loop must not start when the handshake fails early")
			require.EqualValues(t, 1, backend.closeCount.Load(),
				"the backend socket must be closed exactly once before ownership transfers")
		})
	}
}

func TestStartHandshakeHandsOffWithoutClosing(t *testing.T) {
	backend := newHandshakeCleanupConn()
	backend.switchLoginOK = true
	sc := newHandshakeTestServerConnection(t, backend, nil, nil)

	resultChan := make(chan *connResponse, 1)
	resultChan <- &connResponse{connectionResult: &connectionResult{status: SuccessConnectionStatus}}
	readLoopStarted := make(chan struct{})
	res, err := sc.startHandshake(context.Background(), func() {
		close(readLoopStarted)
	}, resultChan)
	require.NoError(t, err)
	require.NotNil(t, res)
	select {
	case <-readLoopStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("read loop was not started before startHandshake returned")
	}
	require.EqualValues(t, 0, backend.closeCount.Load(),
		"a successful handoff must leave the socket to the read loop")
}

func TestStartHandshakeCancellationClosesBackendAndReturnsContextError(t *testing.T) {
	backend := newHandshakeCleanupConn()
	backend.switchLoginOK = true
	sc := newHandshakeTestServerConnection(t, backend, nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	resultChan := make(chan *connResponse, 1)
	type result struct {
		res *connectionResult
		err error
	}
	done := make(chan result, 1)
	go func() {
		res, err := sc.startHandshake(ctx, func() {}, resultChan)
		done <- result{res: res, err: err}
	}()

	select {
	case <-backend.wrote:
	case <-time.After(2 * time.Second):
		t.Fatal("handshake never wrote ServerLogin")
	}
	cancel()

	select {
	case got := <-done:
		require.Nil(t, got.res)
		require.ErrorIs(t, got.err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("startHandshake did not return after context cancellation")
	}
	require.EqualValues(t, 1, backend.closeCount.Load(),
		"cancelling the handshake must close the backend connection")
	require.Nil(t, sc.conn(), "the cancelled backend connection must be detached from the server connection")
}

func TestStartHandshakeResultSendDoesNotBlockAfterEarlyExit(t *testing.T) {
	// Mirrors the buffered channel created by connect: a sender that finishes
	// after startHandshake returned on cancellation must not block.
	resultChan := make(chan *connResponse, 1)
	req := &connRequestCxt{Context: context.Background(), response: resultChan}
	done := make(chan struct{})
	go func() {
		req.result(nil, errors.New("late backend result"))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("late result send blocked despite the buffered result channel")
	}
	// A second result (e.g. from Disconnected after the cancellation path) must
	// be ignored without blocking.
	again := make(chan struct{})
	go func() {
		req.result(nil, errors.New("second result"))
		close(again)
	}()
	select {
	case <-again:
	case <-time.After(2 * time.Second):
		t.Fatal("second result send blocked")
	}
}

func TestConnectClosesSocketOnProxyProtocolWriteError(t *testing.T) {
	proxyWriteErr := errors.New("proxy protocol write failed")
	raw := &failingHandshakeNetConn{writeErr: proxyWriteErr}
	info := &handshakeTestDialServerInfo{
		ServerInfo: NewServerInfo("test-backend", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25566}),
		conn:       raw,
	}
	sc := newHandshakeTestServerConnection(t, nil, func(cfg *config.Config) {
		cfg.ProxyProtocolBackend = true
	}, nil)
	sc.server = newRegisteredServer(info)

	_, err := sc.connect(context.Background())
	require.ErrorIs(t, err, proxyWriteErr)
	require.EqualValues(t, 1, raw.closeCount.Load(),
		"the dialed socket must be closed when the proxy protocol header write fails")
}

func TestConnectClosesSocketWhenHandshakeWriteFails(t *testing.T) {
	writeErr := errors.New("backend socket write failed")
	raw := &failingHandshakeNetConn{writeErr: writeErr}
	info := &handshakeTestDialServerInfo{
		ServerInfo: NewServerInfo("test-backend", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25566}),
		conn:       raw,
	}
	sc := newHandshakeTestServerConnection(t, nil, nil, nil)
	sc.server = newRegisteredServer(info)

	_, err := sc.connect(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "error writing ServerLogin packet")
	require.EqualValues(t, 1, raw.closeCount.Load(),
		"the dialed socket must be closed when the handshake WritePacket fails")
}

// Ensure handshakeCleanupConn remains a netmc.MinecraftConn; compile-time guard
// complements the runtime assertions above.
var _ netmc.MinecraftConn = (*handshakeCleanupConn)(nil)
var _ = packet.Handshake{}
