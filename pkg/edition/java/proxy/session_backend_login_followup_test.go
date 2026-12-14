package proxy

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/internal/velocity"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/phase"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

func newBackendLoginFollowupHandler(
	ctx context.Context,
	protocol proto.Protocol,
	cfg *config.Config,
	eventMgr event.Manager,
	connType phase.ConnectionType,
) (*backendLoginSessionHandler, *serverConnection, *handshakeCleanupConn, chan *connResponse) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	if eventMgr == nil {
		eventMgr = event.New()
	}
	client := &testMinecraftConn{protocol: protocol, connType: connType}
	player := &connectedPlayer{
		MinecraftConn: client,
		sessionHandlerDeps: &sessionHandlerDeps{
			proxy:          &Proxy{cfg: cfg, log: logr.Discard(), event: eventMgr},
			eventMgr:       eventMgr,
			configProvider: &testConfigProvider{cfg: cfg},
		},
		log:         logr.Discard(),
		profile:     &profile.GameProfile{ID: uuid.New(), Name: "BackendTester"},
		virtualHost: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565},
	}
	backend := &handshakeCleanupConn{
		testMinecraftConn: &testMinecraftConn{protocol: protocol},
		wrote:             make(chan struct{}),
		switchLoginOK:     true,
	}
	sc := &serverConnection{
		server: newRegisteredServer(NewServerInfo("backend",
			&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25566})),
		player:     player,
		log:        logr.Discard(),
		connection: backend,
	}
	resultChan := make(chan *connResponse, 1)
	handler := &backendLoginSessionHandler{
		serverConn:                  sc,
		requestCtx:                  &connRequestCxt{Context: ctx, response: resultChan},
		log:                         logr.Discard(),
		pendingCompressionThreshold: -1,
		sessionHandlerDeps: &sessionHandlerDeps{
			proxy:          player.proxy,
			eventMgr:       eventMgr,
			configProvider: &testConfigProvider{cfg: cfg},
		},
	}
	return handler, sc, backend, resultChan
}

func TestBackendLoginWatcherDoesNotDisconnectAfterLoginSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	handler, sc, backend, resultChan := newBackendLoginFollowupHandler(
		ctx, version.Minecraft_1_20.Protocol, &config.Config{}, nil, phase.Vanilla)
	handler.Activated()

	handler.handleServerLoginSuccess(&packet.ServerLoginSuccess{})
	require.EqualValues(t, 0, backend.closeCount.Load())
	require.NotNil(t, sc.conn(), "successful login must keep the backend connected")

	cancel()
	select {
	case r := <-resultChan:
		t.Fatalf("watcher produced a result after login success: %#v", r)
	case <-time.After(150 * time.Millisecond):
	}
	require.EqualValues(t, 0, backend.closeCount.Load(),
		"watcher must not disconnect a backend whose login already completed")
	require.NotNil(t, sc.conn())
}

func TestBackendLoginWatcherCancelsWhenContextAlreadyDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	handler, sc, backend, resultChan := newBackendLoginFollowupHandler(
		ctx, version.Minecraft_1_20.Protocol, &config.Config{}, nil, phase.Vanilla)
	handler.Activated()

	var r *connResponse
	select {
	case r = <-resultChan:
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not cancel a login whose context was already done before activation")
	}
	require.NotNil(t, r)
	require.ErrorContains(t, r.error, "context deadline exceeded while logging into backend server")
	require.Eventually(t, func() bool {
		return backend.closeCount.Load() == 1 && sc.conn() == nil
	}, 2*time.Second, 5*time.Millisecond,
		"watcher must close and detach the backend after reporting timeout")
}

func TestLoginPluginResponseWriteFailureAbortsLogin(t *testing.T) {
	writeErr := errors.New("backend write failed")

	type eventSetup func(event.Manager)
	cases := []struct {
		name       string
		cfg        *config.Config
		setupEvent eventSetup
		channel    string
		data       []byte
	}{
		{
			name:    "velocity forwarding reply",
			cfg:     &config.Config{Forwarding: config.Forwarding{Mode: config.VelocityForwardingMode, VelocitySecret: "secret"}},
			channel: velocity.IpForwardingChannel,
			data:    []byte{velocity.DefaultForwardingVersion},
		},
		{
			name:    "no event subscribers",
			cfg:     &config.Config{},
			channel: "test:unhandled",
		},
		{
			name:    "event denied",
			cfg:     &config.Config{},
			channel: "test:denied",
			setupEvent: func(m event.Manager) {
				event.Subscribe(m, 0, func(*ServerLoginPluginMessageEvent) {})
			},
		},
		{
			name:    "event allowed",
			cfg:     &config.Config{},
			channel: "test:allowed",
			setupEvent: func(m event.Manager) {
				event.Subscribe(m, 0, func(e *ServerLoginPluginMessageEvent) {
					e.Result().Response = []byte{1, 2, 3}
				})
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			eventMgr := event.New()
			if tc.setupEvent != nil {
				tc.setupEvent(eventMgr)
			}
			handler, sc, backend, resultChan := newBackendLoginFollowupHandler(
				context.Background(), version.Minecraft_1_20_3.Protocol, tc.cfg, eventMgr, phase.Vanilla)
			backend.writeErr = writeErr

			handler.handleLoginPluginMessage(&packet.LoginPluginMessage{
				ID:      7,
				Channel: tc.channel,
				Data:    tc.data,
			})

			select {
			case r := <-resultChan:
				require.NotNil(t, r)
				require.ErrorIs(t, r.error, writeErr)
			case <-time.After(2 * time.Second):
				t.Fatal("LoginPluginResponse write failure did not unblock the waiting result channel")
			}
			require.EqualValues(t, 1, backend.closeCount.Load())
			require.Nil(t, sc.conn(), "backend must be disconnected after the failed response write")
			require.True(t, handler.finished.Load())
		})
	}
}

func TestPostLoginEventFiredOnceOnModernForgeRelayPath(t *testing.T) {
	eventMgr := event.New()
	var postLogins atomic.Int32
	event.Subscribe(eventMgr, 0, func(*PostLoginEvent) { postLogins.Add(1) })

	handler, _, _, _ := newBackendLoginFollowupHandler(
		context.Background(), version.Minecraft_1_20.Protocol, &config.Config{}, eventMgr, phase.ModernForge)
	player := handler.serverConn.player
	relay := newModernForgeLoginRelay(
		newLoginInboundConn(&initialInbound{MinecraftConn: player.MinecraftConn}),
		player,
		&packet.ServerLoginSuccess{Username: "ForgePlayer"},
	)
	player.mu.Lock()
	player.forgeLoginRelay = relay
	player.mu.Unlock()

	handler.handleServerLoginSuccess(&packet.ServerLoginSuccess{})

	require.EqualValues(t, 1, postLogins.Load(),
		"pre-1.20.2 Modern Forge login must fire PostLoginEvent exactly once")
}

func TestPostLoginEventNotDuplicatedOnNonRelayBackendLogin(t *testing.T) {
	eventMgr := event.New()
	var postLogins atomic.Int32
	event.Subscribe(eventMgr, 0, func(*PostLoginEvent) { postLogins.Add(1) })

	handler, _, _, _ := newBackendLoginFollowupHandler(
		context.Background(), version.Minecraft_1_20.Protocol, &config.Config{}, eventMgr, phase.Vanilla)

	handler.handleServerLoginSuccess(&packet.ServerLoginSuccess{})

	require.EqualValues(t, 0, postLogins.Load(),
		"non-relay backend login must not fire PostLoginEvent a second time")
}
