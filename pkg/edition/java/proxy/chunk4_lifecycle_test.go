package proxy

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"

	nwconfig "go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proxy/bungeecord"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

func chunk4FullPlayer(p *Proxy, conn netmc.MinecraftConn, name string, id uuid.UUID) *connectedPlayer {
	return newConnectedPlayer(conn, &profile.GameProfile{ID: id, Name: name}, nil, 0, false, nil, &sessionHandlerDeps{
		proxy:          p,
		registrar:      p,
		eventMgr:       p.event,
		configProvider: p,
	})
}

type chunk4BlockingDialInfo struct {
	ServerInfo
	dialed  chan struct{}
	once    sync.Once
	release <-chan struct{}
}

func (d *chunk4BlockingDialInfo) Dial(ctx context.Context, _ Player) (net.Conn, error) {
	d.once.Do(func() { close(d.dialed) })
	select {
	case <-d.release:
		return nil, errors.New("dial released")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// An in-progress or already-connected request must not clear another
// request's in-flight connection when it returns a non-success status.
func TestConnectionInProgressDoesNotClearInFlightConnection(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	player := newDuplicateLoginTestPlayer(p, newDuplicateLoginTestConn(state.Play), "Inflight", uuid.New())
	release := make(chan struct{})
	info := &chunk4BlockingDialInfo{
		ServerInfo: NewServerInfo("stall", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565}),
		dialed:     make(chan struct{}),
		release:    release,
	}
	server := newRegisteredServer(info)

	ctx, cancel := context.WithCancel(context.Background())
	firstDone := make(chan error, 1)
	go func() {
		_, err := player.CreateConnectionRequest(server).Connect(ctx)
		firstDone <- err
	}()
	select {
	case <-info.dialed:
	case <-time.After(2 * time.Second):
		t.Fatal("first connection request never reached dial")
	}
	firstConn := player.connectionInFlight()
	require.NotNil(t, firstConn)

	second := player.CreateConnectionRequest(newRegisteredServer(NewServerInfo("other", chunk4Addr(25566))))
	result, err := second.Connect(context.Background())
	require.NoError(t, err)
	require.True(t, result.Status().ConnectionInProgress(), "second request status = %v", result.Status())
	require.Same(t, firstConn, player.connectionInFlight(), "a concurrent in-progress request cleared the first request's in-flight connection")

	cancel()
	close(release)
	select {
	case <-firstDone:
	case <-time.After(2 * time.Second):
		t.Fatal("first connection request did not return after cancel")
	}
	require.Nil(t, player.connectionInFlight(), "cancelled internalConnect leaked its in-flight slot")
	require.Nil(t, player.connectedServer(), "cancelled internalConnect installed a connected server")
}

func chunk4Addr(port int) *net.TCPAddr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}
}

// A superseded serverConnection is not active and cannot route packets,
// including unknown packets that used to be forwarded before shouldHandle.
func TestStaleBackendConnectionIsInactiveAndDropsPackets(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	clientConn := newDuplicateLoginTestConn(state.Play)
	player := newDuplicateLoginTestPlayer(p, clientConn, "Stale", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))

	current := newServerConnection(server, nil, player)
	current.connection = &testMinecraftConn{}
	player.setConnectedServer(current)
	require.True(t, current.active())

	old := newServerConnection(server, nil, player)
	old.connection = &testMinecraftConn{}
	require.False(t, old.active(), "a superseded backend connection must not be active")

	oldHandler := &backendPlaySessionHandler{
		serverConn:                 old,
		bungeeCordMessageResponder: bungeecord.NopMessageResponder,
		log:                        logr.Discard(),
	}
	oldHandler.HandlePacket(&proto.PacketContext{Payload: []byte{0x40, 0x01}})
	require.Empty(t, clientConn.coalescedPayloads, "unknown packet from a stale backend was forwarded to the player")

	oldConfigConn := newServerConnection(server, nil, player)
	oldConfigConn.connection = &testMinecraftConn{}
	configHandler := &backendConfigSessionHandler{
		serverConn: oldConfigConn,
		requestCtx: &connRequestCxt{Context: context.Background(), response: make(chan *connResponse, 1)},
		log:        logr.Discard(),
	}
	configHandler.HandlePacket(&proto.PacketContext{Payload: []byte{0x41, 0x02}})
	require.Empty(t, clientConn.coalescedPayloads, "unknown packet from a stale config backend was forwarded to the player")
}

// An obsolete backend's Disconnected must not unregister the player's newer
// connection on the same server or drive failover against it.
func TestStaleBackendDisconnectDoesNotClearCurrentServerOrRegistration(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	p.cfg = &nwconfig.Config{FailoverOnUnexpectedServerDisconnect: true}
	clientConn := newDuplicateLoginTestConn(state.Play)
	player := newDuplicateLoginTestPlayer(p, clientConn, "Switch", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))

	current := newServerConnection(server, nil, player)
	current.connection = &testMinecraftConn{}
	player.setConnectedServer(current)
	currentHandler := &backendPlaySessionHandler{serverConn: current, log: logr.Discard()}
	currentHandler.Activated()
	require.Equal(t, 1, server.Players().Len())

	old := newServerConnection(server, nil, player)
	old.connection = &testMinecraftConn{}
	oldHandler := &backendPlaySessionHandler{serverConn: old, log: logr.Discard()}
	oldHandler.Disconnected()

	require.Equal(t, 1, server.Players().Len(), "stale backend teardown removed the current registration")
	require.Same(t, current, player.connectedServer(), "stale backend teardown cleared the current server")
}

type chunk4CountingConn struct {
	*duplicateLoginTestConn
	switches   atomic.Int32
	activeSets atomic.Int32
}

func (c *chunk4CountingConn) SwitchSessionHandler(*state.Registry) bool {
	c.switches.Add(1)
	return true
}

func (c *chunk4CountingConn) SetActiveSessionHandler(registry *state.Registry, h netmc.SessionHandler) {
	c.activeSets.Add(1)
	c.duplicateLoginTestConn.SetActiveSessionHandler(registry, h)
}

// An obsolete backend's Disconnected during an in-progress switch must not
// clear the new in-flight connection, unregister it, or disconnect the player.
func TestStaleBackendDisconnectDuringSwitchKeepsInFlightConnection(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	p.cfg = &nwconfig.Config{FailoverOnUnexpectedServerDisconnect: true}
	clientConn := newDuplicateLoginTestConn(state.Play)
	player := newDuplicateLoginTestPlayer(p, clientConn, "InSwitch", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))

	switchingTo := newServerConnection(server, nil, player)
	switchingTo.connection = &testMinecraftConn{}
	player.setInFlightConnection(switchingTo)
	switchHandler := &backendPlaySessionHandler{serverConn: switchingTo, log: logr.Discard()}
	switchHandler.Activated()
	require.Equal(t, 1, server.Players().Len())

	old := newServerConnection(server, nil, player)
	old.connection = &testMinecraftConn{}
	oldHandler := &backendPlaySessionHandler{serverConn: old, log: logr.Discard()}
	oldHandler.Disconnected()

	require.Same(t, switchingTo, player.connectionInFlight(), "stale backend disconnect cleared the in-flight switch")
	require.True(t, switchingTo.active())
	require.Equal(t, 1, server.Players().Len(), "stale backend teardown removed the in-flight registration")
}

// Old-backend packets after doSwitch (current server cleared, new connection
// in flight in CONFIG) must be dropped rather than forwarded to the player.
func TestOldBackendPacketAfterDoSwitchIsDropped(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	clientConn := newDuplicateLoginTestConn(state.Play)
	player := newDuplicateLoginTestPlayer(p, clientConn, "AfterDoSwitch", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))
	old := newServerConnection(server, nil, player)
	old.connection = &testMinecraftConn{}

	switchingTo := newServerConnection(server, nil, player)
	switchingTo.connection = &testMinecraftConn{}
	player.setInFlightConnection(switchingTo)

	handler := &backendPlaySessionHandler{
		serverConn:                 old,
		bungeeCordMessageResponder: bungeecord.NopMessageResponder,
		log:                        logr.Discard(),
	}
	handler.HandlePacket(&proto.PacketContext{Payload: []byte{0x40, 0x09}})
	require.Empty(t, clientConn.coalescedPayloads, "old backend packet after doSwitch was forwarded to the player")
}

// Cancelling/disconnecting during the client config handoff must resolve the
// switch future so the waiting backend login path cannot hang forever.
func TestCancelDuringConfigHandoffCompletesSwitchFuture(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	conn := newDuplicateLoginTestConn(state.Play)
	player := chunk4FullPlayer(p, conn, "ConfigCancel", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))
	switchingTo := newServerConnection(server, nil, player)
	switchingTo.connection = &testMinecraftConn{}
	player.setInFlightConnection(switchingTo)

	handler := newClientPlaySessionHandler(player)
	fut := handler.doSwitch()
	completed := make(chan struct{})
	fut.ThenAccept(func(any) { close(completed) })
	handler.Disconnected()

	select {
	case <-completed:
	case <-time.After(2 * time.Second):
		t.Fatal("config switch future was never completed after handoff cancellation")
	}
}

// A stale destination in handleBackendJoinGame must fail cleanly without
// clearing the current server or writing any client state.
func TestHandleBackendJoinGameStaleDestinationFailsWithoutMutation(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	conn := newDuplicateLoginTestConn(state.Play)
	player := chunk4FullPlayer(p, conn, "JoinStale", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))
	current := newServerConnection(server, nil, player)
	current.connection = &testMinecraftConn{}
	player.setConnectedServer(current)

	old := newServerConnection(server, nil, player)
	old.connection = &testMinecraftConn{}
	playHandler := newClientPlaySessionHandler(player)
	err := playHandler.handleBackendJoinGame(&proto.PacketContext{}, &packet.JoinGame{}, old)
	require.Error(t, err)
	require.Same(t, current, player.connectedServer(), "stale JoinGame destination cleared the current server")
	require.Empty(t, conn.writtenPackets, "stale JoinGame destination wrote packets to the client")
}

// Duplicate JoinGame on an established backend connection must be dropped,
// not forwarded raw to the client.
func TestDuplicateJoinGameOnEstablishedBackendIsDropped(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	clientConn := newDuplicateLoginTestConn(state.Play)
	player := newDuplicateLoginTestPlayer(p, clientConn, "DupJoin", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))
	conn := newServerConnection(server, nil, player)
	conn.connection = &testMinecraftConn{}
	player.setConnectedServer(conn)
	handler := &backendPlaySessionHandler{
		serverConn:                 conn,
		bungeeCordMessageResponder: bungeecord.NopMessageResponder,
		log:                        logr.Discard(),
	}
	handler.HandlePacket(&proto.PacketContext{Packet: &packet.JoinGame{}, Payload: []byte{0x40, 0x10}})
	require.Empty(t, clientConn.coalescedPayloads, "duplicate JoinGame was forwarded to the player")
}

// The duplicate-JoinGame guard must still let a proxy-style switch's JoinGame
// through: when the reconfiguration cycle on the same backend connection has
// completed, exactly the next JoinGame is forwarded to the client, and any
// further JoinGame on that connection is dropped again.
func TestSwitchJoinGameForwardedOnceAfterBackendConfigCycle(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	clientConn := newDuplicateLoginTestConn(state.Play)
	player := newDuplicateLoginTestPlayer(p, clientConn, "SwitchJoin", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))
	conn := newServerConnection(server, nil, player)
	conn.connection = &testMinecraftConn{}
	player.setConnectedServer(conn)
	handler := &backendPlaySessionHandler{
		serverConn:                 conn,
		bungeeCordMessageResponder: bungeecord.NopMessageResponder,
		log:                        logr.Discard(),
	}

	// Unarmed: a second JoinGame on an established connection is a duplicate.
	handler.HandlePacket(&proto.PacketContext{Packet: &packet.JoinGame{}, Payload: []byte{0x01}})
	require.Empty(t, clientConn.coalescedPayloads, "duplicate JoinGame was forwarded to the player")

	// A proxy-style reconfiguration cycle on the same connection completed
	// (armed by backendConfigSessionHandler.handleFinishedUpdate).
	conn.switchJoinPending.Store(true)
	handler.HandlePacket(&proto.PacketContext{Packet: &packet.JoinGame{}, Payload: []byte{0x02}})
	handler.HandlePacket(&proto.PacketContext{Packet: &packet.JoinGame{}, Payload: []byte{0x03}})
	require.Len(t, clientConn.coalescedPayloads, 1, "exactly the switch's JoinGame must be forwarded")
	require.Equal(t, []byte{0x02}, clientConn.coalescedPayloads[0])
	require.False(t, conn.switchJoinPending.Load(), "switch JoinGame one-shot was not consumed")
}

// Duplicate finish-update signals on the play and config client handlers must
// be idempotent: they must not repeat the handler switch or resend state.
func TestDuplicateFinishedUpdateIsIdempotent(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	conn := &chunk4CountingConn{duplicateLoginTestConn: newDuplicateLoginTestConn(state.Play)}
	player := newDuplicateLoginTestPlayer(p, conn, "Finish", uuid.New())

	playHandler := newClientPlaySessionHandler(player)
	player.bundleHandler = &resourcepack.BundleDelimiterHandler{Player: player}
	player.switchToConfigState()
	playHandler.handleFinishedUpdate(&config.FinishedUpdate{})
	playHandler.handleFinishedUpdate(&config.FinishedUpdate{})
	require.Equal(t, int32(1), conn.switches.Load(), "duplicate FinishedUpdate repeated the play->config switch")
	// Second update must be ignored; the pending flag was cleared by the first.
	nextHandler := newClientPlaySessionHandler(player)
	nextHandler.handleFinishedUpdate(&config.FinishedUpdate{})
	require.Equal(t, int32(1), conn.switches.Load(), "a finished update without a pending switch must not switch again")

	configConn := &chunk4CountingConn{duplicateLoginTestConn: newDuplicateLoginTestConn(state.Config)}
	configPlayer := newDuplicateLoginTestPlayer(p, configConn, "ConfigFinish", uuid.New())
	configHandler := newClientConfigSessionHandler(configPlayer)
	configHandler.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})
	configHandler.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})
	require.Equal(t, int32(1), configConn.activeSets.Load(), "duplicate FinishedUpdate created a second play handler")
}

type chunk4FakeReader struct{}

func (chunk4FakeReader) ReadPacket() (*proto.PacketContext, error) { return nil, nil }
func (chunk4FakeReader) ReadBuffered() ([]byte, error)             { return nil, nil }
func (chunk4FakeReader) SetProtocol(proto.Protocol)                {}
func (chunk4FakeReader) SetState(*state.Registry)                  {}
func (chunk4FakeReader) SetCompressionThreshold(int) error         { return nil }
func (chunk4FakeReader) EnableEncryption([]byte) error             { return nil }

type chunk4FakeBackendConn struct {
	*testMinecraftConn
}

func (c *chunk4FakeBackendConn) Reader() netmc.Reader { return chunk4FakeReader{} }

// Duplicate backend FinishedUpdate must not write a second FinishedUpdate to
// the client or schedule the transition twice.
func TestDuplicateBackendFinishedUpdateIsIdempotent(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	clientConn := &chunk4CountingConn{duplicateLoginTestConn: newDuplicateLoginTestConn(state.Config)}
	player := newDuplicateLoginTestPlayer(p, clientConn, "BackendFinish", uuid.New())
	configHandler := newClientConfigSessionHandler(player)
	clientConn.SetActiveSessionHandler(state.Config, configHandler)

	backendConn := &chunk4FakeBackendConn{testMinecraftConn: &testMinecraftConn{}}
	serverConn := newServerConnection(newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565))), nil, player)
	serverConn.connection = backendConn
	player.setInFlightConnection(serverConn)
	require.True(t, serverConn.active())

	handlerIface, err := newBackendConfigSessionHandler(serverConn, &connRequestCxt{
		Context:  context.Background(),
		response: make(chan *connResponse, 1),
	})
	require.NoError(t, err)
	handler := handlerIface.(*backendConfigSessionHandler)
	handler.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})
	handler.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})

	var finishedUpdates int
	for _, pkt := range clientConn.writtenPackets {
		if _, ok := pkt.(*config.FinishedUpdate); ok {
			finishedUpdates++
		}
	}
	require.Equal(t, 1, finishedUpdates, "duplicate backend FinishedUpdate wrote %d client FinishedUpdate packets", finishedUpdates)
}

// A stale transition must not clear the current server or send JoinGame to
// the client when the player has already moved to a newer connection.
func TestStaleTransitionJoinGameDoesNotClearCurrentServer(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	clientConn := newDuplicateLoginTestConn(state.Play)
	player := newDuplicateLoginTestPlayer(p, clientConn, "Transition", uuid.New())
	server := newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565)))
	current := newServerConnection(server, nil, player)
	current.connection = &testMinecraftConn{}
	player.setConnectedServer(current)

	old := newServerConnection(server, nil, player)
	old.connection = &testMinecraftConn{}
	handler := &backendTransitionSessionHandler{
		serverConn: old,
		requestCtx: &connRequestCxt{Context: context.Background(), response: make(chan *connResponse, 1)},
		eventMgr:   p.event,
		log:        logr.Discard(),
	}
	handler.handleJoinGame(&proto.PacketContext{}, &packet.JoinGame{})
	require.Same(t, current, player.connectedServer(), "stale transition cleared the current connected server")
	require.False(t, current.connection == nil)
}
