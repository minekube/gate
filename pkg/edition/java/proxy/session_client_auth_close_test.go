package proxy

import (
	"context"
	"net"
	"sync/atomic"
	"testing"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

type cancelableTestConn struct {
	*testMinecraftConn
	ctx        context.Context
	cancel     context.CancelFunc
	closeCount atomic.Int32
}

func newCancelableTestConn(protocol proto.Protocol) *cancelableTestConn {
	ctx, cancel := context.WithCancel(context.Background())
	return &cancelableTestConn{
		testMinecraftConn: &testMinecraftConn{protocol: protocol},
		ctx:               ctx,
		cancel:            cancel,
	}
}

func (c *cancelableTestConn) Context() context.Context { return c.ctx }
func (c *cancelableTestConn) Close() error {
	c.closeCount.Add(1)
	c.cancel()
	return nil
}

type trackingAuthRegistrar struct {
	canRegistrations atomic.Int32
	registrations    atomic.Int32
	unregistrations  atomic.Int32
	allow            bool
}

func (r *trackingAuthRegistrar) canRegisterConnection(*connectedPlayer) bool {
	r.canRegistrations.Add(1)
	return r.allow
}

func (r *trackingAuthRegistrar) registerConnection(*connectedPlayer) bool {
	r.registrations.Add(1)
	return true
}

func (r *trackingAuthRegistrar) unregisterConnection(*connectedPlayer) bool {
	r.unregistrations.Add(1)
	return true
}

func newAuthCloseTestHandler(
	client *cancelableTestConn,
	registrar playerRegistrar,
	eventMgr event.Manager,
) *authSessionHandler {
	cfg := &config.Config{}
	proxy := &Proxy{cfg: cfg, log: logr.Discard(), event: eventMgr}
	inbound := newLoginInboundConn(&initialInbound{
		MinecraftConn: client,
		virtualHost:   &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565},
	})
	deps := &sessionHandlerDeps{
		proxy:          proxy,
		registrar:      registrar,
		eventMgr:       eventMgr,
		configProvider: &testConfigProvider{cfg: cfg},
	}
	return newAuthSessionHandler(
		inbound,
		&profile.GameProfile{ID: uuid.New(), Name: "CloseTester"},
		false,
		"",
		deps,
	).(*authSessionHandler)
}

func TestAuthHandlerActivatedAbortsWhenClosedInProfileEvent(t *testing.T) {
	client := newCancelableTestConn(version.Minecraft_1_20.Protocol)
	eventMgr := event.New()
	registrar := &trackingAuthRegistrar{allow: true}
	handler := newAuthCloseTestHandler(client, registrar, eventMgr)
	event.Subscribe(eventMgr, 0, func(*GameProfileRequestEvent) {
		_ = client.Close()
	})

	handler.Activated()

	require.Nil(t, handler.connectedPlayer.Load(),
		"a connection closed during the profile event must not create a player")
	require.EqualValues(t, 0, registrar.canRegistrations.Load())
	require.EqualValues(t, 0, registrar.registrations.Load())
}

func TestAuthHandlerActivatedDoesNotCompleteLoginWhenClosedInPermissionsEvent(t *testing.T) {
	client := newCancelableTestConn(version.Minecraft_1_20.Protocol)
	eventMgr := event.New()
	registrar := &trackingAuthRegistrar{allow: true}
	handler := newAuthCloseTestHandler(client, registrar, eventMgr)
	var logins atomic.Int32
	event.Subscribe(eventMgr, 0, func(*LoginEvent) { logins.Add(1) })
	event.Subscribe(eventMgr, 0, func(*PermissionsSetupEvent) {
		_ = client.Close()
	})

	handler.Activated()

	require.EqualValues(t, 1, registrar.canRegistrations.Load())
	require.EqualValues(t, 0, registrar.registrations.Load(),
		"a connection closed during permissions setup must not register a player")
	require.EqualValues(t, 0, logins.Load(),
		"a closed session must not proceed to login completion")
}

// closesAtContextCheck flips its connection closed on the Nth Context() call,
// simulating a concurrent disconnect landing between the first activity check
// and the final check right before registration.
type closesAtContextCheck struct {
	*testMinecraftConn
	calls      atomic.Int32
	closeAfter int32
	ctx        context.Context
	cancel     context.CancelFunc
}

func newClosesAtContextCheckConn(protocol proto.Protocol, closeAfter int32) *closesAtContextCheck {
	ctx, cancel := context.WithCancel(context.Background())
	return &closesAtContextCheck{
		testMinecraftConn: &testMinecraftConn{protocol: protocol},
		closeAfter:        closeAfter,
		ctx:               ctx,
		cancel:            cancel,
	}
}

func (c *closesAtContextCheck) Context() context.Context {
	if c.calls.Add(1) >= c.closeAfter {
		c.cancel()
	}
	return c.ctx
}

func (c *closesAtContextCheck) Close() error {
	c.cancel()
	return nil
}

func TestAuthHandlerRechecksActiveBeforeRegisterConnection(t *testing.T) {
	// First Active() check (after LoginEvent) sees the connection open; the
	// second check immediately before registerConnection sees it closed.
	client := newClosesAtContextCheckConn(version.Minecraft_1_20.Protocol, 3)
	eventMgr := event.New()
	registrar := &trackingAuthRegistrar{allow: true}
	cfg := &config.Config{}
	proxy := &Proxy{cfg: cfg, log: logr.Discard(), event: eventMgr}
	inbound := newLoginInboundConn(&initialInbound{
		MinecraftConn: &testMinecraftConn{protocol: version.Minecraft_1_20.Protocol},
		virtualHost:   &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565},
	})
	deps := &sessionHandlerDeps{
		proxy:          proxy,
		registrar:      registrar,
		eventMgr:       eventMgr,
		configProvider: &testConfigProvider{cfg: cfg},
	}
	handler := newAuthSessionHandler(
		inbound,
		&profile.GameProfile{ID: uuid.New(), Name: "CloseTester"},
		false,
		"",
		deps,
	).(*authSessionHandler)

	player := newConnectedPlayer(
		client,
		&profile.GameProfile{ID: uuid.New(), Name: "CloseTester"},
		&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565},
		0,
		false,
		nil,
		deps,
	)
	handler.connectedPlayer.Store(player)

	handler.completeLoginProtocolPhaseAndInitialize(player)

	require.EqualValues(t, 0, registrar.registrations.Load(),
		"a player whose connection closed before registration must not be registered")
}
