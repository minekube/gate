package proxy

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"
	"go.minekube.com/common/minecraft/component"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/state/states"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

func writeAskPacks(c net.Conn, server string) error {
	return swWriteCB(c, swProtocol.Protocol, state.Config,
		&config.KnownPacks{Packs: []config.KnownPack{{Namespace: "test", Id: server, Version: "1"}}})
}

// askPacks asks the client which packs it knows. The client answers with what it
// was asked. Like vanilla, the server gives up on an answer it did not ask for.
func askPacks(t *testing.T, c net.Conn, server string) error {
	if err := writeAskPacks(c, server); err != nil {
		return err
	}
	idKnownPacks := swServerBoundID(t, swProtocol.Protocol, state.Config, &config.KnownPacks{})
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		id, body, err := ctReadPacket(c)
		if err != nil {
			return fmt.Errorf("%s waits for the known packs: %w", server, err)
		}
		if id != idKnownPacks {
			continue
		}
		var want bytesWriter
		(&config.KnownPack{Namespace: "test", Id: server, Version: "1"}).Write(&want)
		if got := string(body[1:]); got != string(want) {
			return fmt.Errorf("%s got the answer to another server: %q", server, got)
		}
		return nil
	}
}

type bytesWriter []byte

func (b *bytesWriter) Write(p []byte) (int, error) { *b = append(*b, p...); return len(p), nil }

// askingServer is a nextServer that needs to know the packs of the client.
func askingServer(t *testing.T, id uuid.UUID, login, configuration time.Duration) ackServer {
	idFinished := swServerBoundID(t, swProtocol.Protocol, state.Config, &config.FinishedUpdate{})
	return ackBackend(t, func(c net.Conn) error {
		time.Sleep(login)
		if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
			return err
		}
		time.Sleep(configuration)
		if err := askPacks(t, c, "hub"); err != nil {
			return err
		}
		if err := ackBackendJoin(c, idFinished, 2); err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, c)
		return nil
	})
}

// A server can be lost while the client still has to say which packs it knows.
// That answer is for the lost server. The next one did not ask yet, or gets it
// next to its own, and a vanilla or Paper server ends the connection then.
func TestKnownPacksOnlyReachTheServerThatAsked(t *testing.T) {
	const answer = 100 * time.Millisecond
	for _, tt := range []struct {
		name                 string
		login, configuration time.Duration
	}{
		{"while the next server logs in", 2 * answer, 0},
		{"before the next server asks", 0, 2 * answer},
		{"after the next server asked", 0, 0},
	} {
		t.Run("reconfiguration, "+tt.name, func(t *testing.T) {
			t.Parallel()
			id, begin := uuid.New(), make(chan struct{})
			hub := askingServer(t, id, tt.login, tt.configuration)
			servers := map[string]string{"hub": hub.addr, "current": currentServer(t, id, func(c net.Conn) error {
				<-begin
				if err := reconfigure(t, c, false); err != nil {
					return err
				}
				return writeAskPacks(c, "current") // and closes the connection
			})}
			client := &reconfigClient{packsDelay: answer}
			_, _, logs := startReconfigPlayer(t, servers, id, client)
			close(begin)
			requireJoin(t, client, logs, hub, "start", "finish", "join 2")
		})
		t.Run("first join, "+tt.name, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()
			hub := askingServer(t, id, tt.login, tt.configuration)
			first := ackBackend(t, func(c net.Conn) error {
				if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
					return err
				}
				return writeAskPacks(c, "first")
			})
			_, logs, conn := ackStartProxy(t, map[string]string{"first": first.addr, "hub": hub.addr},
				[]string{"first", "hub"}, 5*time.Second, id, reconfigPlayerName)
			swClientLogin(t, conn, swProtocol.Protocol, id, reconfigPlayerName)
			client := &reconfigClient{conn: conn, packsDelay: answer}
			client.run(t)
			requireJoin(t, client, logs, hub, "finish", "join 2")
		})
	}
}

func requireJoin(t *testing.T, client *reconfigClient, logs *logCapture, next ackServer, want ...string) {
	t.Helper()
	var seen []string
	for {
		select {
		case err := <-next.err:
			t.Fatalf("the next server ended the connection: %v, the client saw %v\n%v", err, seen, logs.snapshot())
		case e := <-client.events:
			seen = append(seen, e)
			if e == "join 2" || e == "disconnect" || e == "closed" {
				require.Equal(t, want, seen, "%v", logs.snapshot())
				return
			}
		case <-time.After(8 * time.Second):
			t.Fatalf("the client was left alone, it saw %v\n%v", seen, logs.snapshot())
		}
	}
}

// The current server can be lost while a switch to another one is on its way. The
// switch may still work, so the player is left to it. If it fails as well, the
// player has no server and must be moved on, exactly once.
func TestCurrentServerLostDuringSwitch(t *testing.T) {
	kick := func(c net.Conn) error {
		return swWriteCB(c, swProtocol.Protocol, state.Play,
			packet.NewDisconnect(&component.Text{Content: "maintenance"}, swProtocol.Protocol, states.PlayState))
	}
	lost := func(net.Conn) error { return nil }
	indicated := func(r ConnectionRequest) { r.ConnectWithIndication(context.Background()) }
	plain := func(r ConnectionRequest) { _, _ = r.Connect(context.Background()) }

	for _, tt := range []struct {
		name        string
		leave       func(net.Conn) error
		connect     func(ConnectionRequest)
		noHub       bool
		noFailover  bool
		switchWorks bool
		atOnce      bool // the server and the switch fail at the same time
		want        []string
		wantKicks   int64
	}{
		{name: "lost", leave: lost, connect: indicated, want: []string{"start", "finish", "join 2"}, wantKicks: 1},
		{name: "kicked", leave: kick, connect: indicated, want: []string{"start", "finish", "join 2"}, wantKicks: 1},
		{name: "lost, plain request", leave: lost, connect: plain, want: []string{"start", "finish", "join 2"}, wantKicks: 1},
		{name: "kicked, plain request", leave: kick, connect: plain, want: []string{"start", "finish", "join 2"}, wantKicks: 1},
		{name: "no other server", leave: lost, connect: indicated, noHub: true, want: []string{"disconnect"}, wantKicks: 1},
		{name: "failover is off", leave: lost, connect: indicated, noFailover: true, want: []string{"disconnect"}},
		{name: "the switch works", leave: lost, connect: indicated, switchWorks: true, want: []string{"start", "finish", "join 3"}},
		{name: "kicked, the switch works", leave: kick, connect: indicated, switchWorks: true, want: []string{"start", "finish", "join 3"}},
		{name: "at once", leave: lost, connect: indicated, atOnce: true, want: []string{"start", "finish", "join 2"}, wantKicks: 1},
		{name: "kicked at once", leave: kick, connect: indicated, atOnce: true, want: []string{"start", "finish", "join 2"}, wantKicks: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()
			leave, dialed, end := make(chan struct{}), make(chan struct{}), make(chan struct{})
			idFinished := swServerBoundID(t, swProtocol.Protocol, state.Config, &config.FinishedUpdate{})
			servers := map[string]string{
				"current": currentServer(t, id, func(c net.Conn) error {
					<-leave
					return tt.leave(c)
				}),
				"target": ackBackend(t, func(c net.Conn) error {
					close(dialed)
					<-end
					if !tt.switchWorks {
						return nil
					}
					if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
						return err
					}
					if err := ackBackendJoin(c, idFinished, 3); err != nil {
						return err
					}
					_, _ = io.Copy(io.Discard, c)
					return nil
				}).addr,
			}
			if !tt.noHub {
				servers["hub"] = nextServer(t, id, 0, 0)
			}
			client := &reconfigClient{}
			p, player, logs := startReconfigPlayer(t, servers, id, client)
			p.cfg.FailoverOnUnexpectedServerDisconnect = !tt.noFailover
			var kicks atomic.Int64 // from the current server
			event.Subscribe(p.Event(), 1, func(e *KickedFromServerEvent) {
				if e.Server().ServerInfo().Name() == "current" {
					kicks.Add(1)
				}
			})
			go tt.connect(player.CreateConnectionRequest(p.Server("target")))
			<-dialed
			close(leave)
			if !tt.atOnce {
				require.Eventually(t, func() bool {
					return p.Server("current").Players().Len() == 0
				}, 3*time.Second, time.Millisecond)
			}
			close(end)
			seen := awaitEvent(t, client.events, logs, "join 2", "join 3", "disconnect", "closed")
			require.Equal(t, tt.want, seen, "%v", logs.snapshot())
			require.Equal(t, tt.wantKicks, kicks.Load())
			select {
			case e := <-client.events:
				if e != "closed" {
					t.Fatalf("the player was moved on twice, the client saw %q as well", e)
				}
			case <-time.After(50 * time.Millisecond):
			}
		})
	}
}

// A proxy behind Gate can still be configuring the client when Gate switches the
// player to another server. A client can only be configured by one of them at a
// time: the next server waits until the client is done, or the proxy is lost.
func TestSwitchWaitsForReconfigurationOfCurrentServer(t *testing.T) {
	for _, tt := range []struct {
		name  string
		leave bool
		want  []string
	}{
		{"finished", false, []string{"start", "finish", "start", "finish", "join 2"}},
		{"lost", true, []string{"start", "finish", "join 2"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()
			begin, started, switching := make(chan struct{}), make(chan struct{}), make(chan struct{})
			currentErr := make(chan error, 1)
			servers := map[string]string{
				"current": currentServer(t, id, func(c net.Conn) (err error) {
					defer func() { currentErr <- err }()
					<-begin
					if err := reconfigure(t, c, false); err != nil {
						return err
					}
					close(started)
					<-switching
					if tt.leave {
						return nil
					}
					// What the client says is still for this server
					if _, err := swReadBackend(c, 3*time.Second, "a packet Gate does not know", nil, 0x7f); err != nil {
						return err
					}
					if err := askPacks(t, c, "current"); err != nil {
						return err
					}
					if err := swWriteCB(c, swProtocol.Protocol, state.Config, &packet.ResourcePackRequest{
						ID: uuid.New(), URL: "http://localhost/pack.zip",
					}); err != nil {
						return err
					}
					if _, err := swReadBackend(c, 3*time.Second, "resource pack answer", nil,
						swServerBoundID(t, swProtocol.Protocol, state.Config, &packet.ResourcePackResponse{})); err != nil {
						return err
					}
					if err := swWriteCB(c, swProtocol.Protocol, state.Config, &config.FinishedUpdate{}); err != nil {
						return err
					}
					_, _ = io.Copy(io.Discard, c)
					return nil
				}),
			}
			hub := ackBackend(t, func(c net.Conn) error {
				if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
					return err
				}
				if err := writeAskPacks(c, "hub"); err != nil {
					return err
				}
				time.Sleep(50 * time.Millisecond) // Gate could pass it on now
				close(switching)
				if _, err := swReadBackend(c, 5*time.Second, "known packs", nil,
					swServerBoundID(t, swProtocol.Protocol, state.Config, &config.KnownPacks{})); err != nil {
					return err
				}
				if err := ackBackendJoin(c, swServerBoundID(t, swProtocol.Protocol, state.Config, &config.FinishedUpdate{}), 2); err != nil {
					return err
				}
				_, _ = io.Copy(io.Discard, c)
				return nil
			})
			servers["hub"] = hub.addr
			client := &reconfigClient{}
			p, player, logs := startReconfigPlayer(t, servers, id, client)
			close(begin)
			<-started
			go player.CreateConnectionRequest(p.Server("hub")).ConnectWithIndication(context.Background())
			<-switching
			client.write(0x7f, 1)
			requireJoin(t, client, logs, hub, tt.want...)
			require.NoError(t, <-currentErr)
		})
	}
}

// Once the loss of the current server moves the player on, a switch that fails at
// the same time must not do so as well.
func TestFailedSwitchLeavesPlayerToTheLossOfTheirServer(t *testing.T) {
	player, one, two := newSwitchingPlayer(t)
	require.True(t, player.leaveToSwitch(one, func() {}), "a switch is on its way")
	require.False(t, player.supersededBy(two), "the switch has to report its failure")

	require.True(t, player.clearInFlightConnectionIf(two))
	require.False(t, player.leaveToSwitch(one, func() {}), "nobody else is there to move the player on")
	require.True(t, player.supersededBy(two))

	// A plugin sends the player to another server meanwhile, and that fails later
	three, _, ok := player.claimInFlightConnection(newRegisteredServer(NewServerInfo("three", nil)), nil)
	require.True(t, ok)
	require.True(t, player.clearConnectedServerIf(one))
	require.False(t, player.supersededBy(three), "the player has no server now")
}

// A server that is lost right when it ends the configuration must not end it for
// the next server, which the client already belongs to.
func TestLostServerDoesNotEndTheConfigurationOfTheNext(t *testing.T) {
	handler, player, lostConn, conn := newTestConfigHandler(t)
	player.setConnectedServer(lostConn)
	require.Same(t, lostConn, player.configuringServer())
	player.setInFlightConnection(newServerConnection(newRegisteredServer(NewServerInfo("next", nil)), nil, player))
	require.Same(t, lostConn, player.configuringServer())

	lostConn.disconnect()
	lostConn.mu.Lock()
	lostConn.connection = &closedTestConn{conn} // as seen by a reader that got it before
	lostConn.mu.Unlock()
	require.Nil(t, handler.handleBackendFinishUpdate(lostConn, &config.FinishedUpdate{}))
}

type closedTestConn struct{ *testMinecraftConn }

func (*closedTestConn) Context() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// The proxy the player is on may never end its reconfiguration, and a plugin may
// ask for a switch without a deadline. The next server must not wait forever.
func TestSwitchGivesUpOnAnEndlessReconfiguration(t *testing.T) {
	t.Parallel()
	id, begin, started, end := uuid.New(), make(chan struct{}), make(chan struct{}), make(chan struct{})
	servers := map[string]string{
		"target": nextServer(t, id, 0, 0),
		"hub":    nextServer(t, id, 0, 0),
		"current": currentServer(t, id, func(c net.Conn) error {
			<-begin
			if err := reconfigure(t, c, false); err != nil {
				return err
			}
			close(started)
			<-end
			err := swWriteCB(c, swProtocol.Protocol, state.Config, &config.FinishedUpdate{})
			_ = c.SetReadDeadline(time.Time{})
			_, _ = io.Copy(io.Discard, c)
			return err
		}),
	}
	p, logs, conn := ackStartProxy(t, servers, []string{"current"}, 500*time.Millisecond, id, reconfigPlayerName)
	client := &reconfigClient{}
	player := joinReconfigPlayer(t, p, logs, conn, id, client)
	current := player.connectedServer()
	close(begin)
	<-started

	failed := make(chan error, 1)
	go func() {
		_, err := player.CreateConnectionRequest(p.Server("target")).Connect(context.Background())
		failed <- err
	}()
	select {
	case err := <-failed:
		require.ErrorIs(t, err, errClientNotReady)
	case <-time.After(5 * time.Second):
		t.Fatalf("the switch hangs\n%v", logs.snapshot())
	}
	require.Same(t, current, player.connectedServer())
	require.True(t, current.active(), "the player is still on their server")

	// The next switch works, once the client is free
	close(end)
	awaitEvent(t, client.events, logs, "finish")
	go player.CreateConnectionRequest(p.Server("hub")).ConnectWithIndication(context.Background())
	require.Equal(t, []string{"start", "finish", "join 2"}, awaitEvent(t, client.events, logs, "join 2", "disconnect", "closed"))
}

// The next server can hang up while it waits. Gate finds out when it is its turn,
// and the player goes on as from any server that is lost in its configuration.
func TestNextServerLostWhileItWaits(t *testing.T) {
	t.Parallel()
	id, begin, started, gone := uuid.New(), make(chan struct{}), make(chan struct{}), make(chan struct{})
	servers := map[string]string{
		"hub": nextServer(t, id, 0, 0),
		"target": ackBackend(t, func(c net.Conn) error {
			defer time.AfterFunc(50*time.Millisecond, func() { close(gone) })
			return ackBackendLogin(c, id, reconfigPlayerName)
		}).addr,
		"current": currentServer(t, id, func(c net.Conn) error {
			<-begin
			if err := reconfigure(t, c, false); err != nil {
				return err
			}
			close(started)
			<-gone
			err := swWriteCB(c, swProtocol.Protocol, state.Config, &config.FinishedUpdate{})
			_, _ = io.Copy(io.Discard, c)
			return err
		}),
	}
	client := &reconfigClient{}
	p, player, logs := startReconfigPlayer(t, servers, id, client)
	close(begin)
	<-started
	go player.CreateConnectionRequest(p.Server("target")).ConnectWithIndication(context.Background())
	seen := awaitEvent(t, client.events, logs, "join 2", "disconnect", "closed")
	require.Equal(t, "join 2", seen[len(seen)-1], "%v", seen)
}

// The client can answer to the start of a reconfiguration by its server at any
// moment of a switch by Gate. It must not be asked a second time, and if that server
// has ended the configuration as well, the next one has to wait for the answer.
func TestClientAnswersWhileItsServerIsLeft(t *testing.T) {
	inConfig := func(p *connectedPlayer) (*clientConfigSessionHandler, bool) {
		h, ok := p.ActiveSessionHandler().(*clientConfigSessionHandler)
		return h, ok
	}
	for _, tt := range []struct {
		name   string
		finish bool
		until  func(player *connectedPlayer, left any) bool
		want   []string
	}{
		{"the start", false, func(p *connectedPlayer, _ any) bool {
			_, ok := inConfig(p)
			return ok
		}, []string{"start", "finish", "join 2"}},
		{"the start, and owes the end", true, func(p *connectedPlayer, _ any) bool {
			h, ok := inConfig(p)
			if !ok {
				return false
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.mu.finishSent
		}, []string{"start", "finish", "start", "finish", "join 2"}},
		{"the start and the end", true, func(p *connectedPlayer, left any) bool {
			h, ok := p.ActiveSessionHandler().(*clientPlaySessionHandler)
			return ok && any(h) != left
		}, []string{"start", "finish", "start", "finish", "join 2"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			id, begin, asked, leaving := uuid.New(), make(chan struct{}), make(chan struct{}), make(chan struct{})
			idFinished := swServerBoundID(t, swProtocol.Protocol, state.Config, &config.FinishedUpdate{})
			hub := ackBackend(t, func(c net.Conn) error {
				<-asked
				if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
					return err
				}
				if err := ackBackendJoin(c, idFinished, 2); err != nil {
					return err
				}
				_, _ = io.Copy(io.Discard, c)
				return nil
			})
			servers := map[string]string{"hub": hub.addr, "current": currentServer(t, id, func(c net.Conn) error {
				<-begin
				_ = reconfigure(t, c, tt.finish) // may be left before
				_, _ = io.Copy(io.Discard, c)
				return nil
			})}
			client := &reconfigClient{startWait: leaving, finishDelay: 30 * time.Millisecond}
			p, player, logs := startReconfigPlayer(t, servers, id, client)
			left := any(player.ActiveSessionHandler())
			var once sync.Once
			logs.onLine(func(line string) {
				if !strings.Contains(line, "switching servers") {
					return
				}
				once.Do(func() { // doSwitch, before it leaves the server
					close(leaving)
					for end := time.Now().Add(3 * time.Second); !tt.until(player, left) && time.Now().Before(end); {
						time.Sleep(100 * time.Microsecond)
					}
				})
			})
			go player.CreateConnectionRequest(p.Server("hub")).ConnectWithIndication(context.Background())
			close(begin)
			require.Equal(t, []string{"start"}, awaitEvent(t, client.events, logs, "start"))
			close(asked)
			requireJoin(t, client, logs, hub, tt.want[1:]...)
		})
	}
}

// The current server can send the player back to the configuration while they are
// already there for the next server.
func TestClientInItsConfigurationIsNotSentThereAgain(t *testing.T) {
	conn := &testMinecraftConn{}
	player := &connectedPlayer{MinecraftConn: conn, log: logr.Discard()}
	player.bundleHandler = &resourcepack.BundleDelimiterHandler{Player: player}
	conn.activeHandler = newClientConfigSessionHandler(player)
	player.switchToConfigState()
	require.Empty(t, conn.writtenPackets)
}

// switchProbeConn calls onSwitch when its next session handler is active, but the
// switch to it has not returned yet.
type switchProbeConn struct {
	*duplicateLoginTestConn
	onSwitch func()
}

func (c *switchProbeConn) SwitchSessionHandler(*state.Registry) bool {
	c.onSwitch()
	return true
}

// The next server can find the handler of the configuration right when the client
// is back in it. The end of the last cycle must not count as the end of this one.
func TestNextServerDoesNotTakeTheLastCycleForThisOne(t *testing.T) {
	handler, player, current, _ := newTestConfigHandler(t)
	conn := &switchProbeConn{duplicateLoginTestConn: newDuplicateLoginTestConn(state.Config)}
	player.MinecraftConn = conn
	player.setInFlightConnection(current)
	require.NotNil(t, handler.handleBackendFinishUpdate(current, &config.FinishedUpdate{}))
	handler.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})
	play, ok := conn.ActiveSessionHandler().(*clientPlaySessionHandler)
	require.True(t, ok)

	player.setConnectedServer(current)
	next := newServerConnection(newRegisteredServer(NewServerInfo("next", nil)), nil, player)
	player.setInFlightConnection(next)
	var turn atomic.Bool
	conn.onSwitch = func() {
		require.True(t, handler.awaitTurn(next, func() { turn.Store(true) }), "the client belongs to the current server")
	}
	current.connection = &chunk4FakeBackendConn{testMinecraftConn: &testMinecraftConn{}}
	player.pendingConfigurationSwitch.Store(true) // the current server asked the client
	play.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})
	require.False(t, turn.Load(), "the next server started before the client was done")
	handler.serverLost()
	require.True(t, turn.Load())
}

// Without failover a lost server ends the session, but only of a player who is
// still on it. A switch can come first, or start right after another one failed.
func TestLateLossDoesNotEndANewerSwitch(t *testing.T) {
	for _, arrived := range []bool{false, true} {
		t.Run(fmt.Sprintf("arrived=%v", arrived), func(t *testing.T) {
			player, one, two := newSwitchingPlayer(t)
			player.proxy.cfg.FailoverOnUnexpectedServerDisconnect = false
			one.connection = &closedTestConn{&testMinecraftConn{}}
			one.failOver(player.log)
			require.NotNil(t, one.onSwitchFailed)
			loss := one.onSwitchFailed

			if arrived {
				player.setConnectedServer(two)
			} else {
				require.True(t, player.clearInFlightConnectionIf(two))
				_, _, ok := player.claimInFlightConnection(newRegisteredServer(NewServerInfo("three", nil)), nil)
				require.True(t, ok)
			}
			loss()
			require.True(t, player.Active(), "the player was disconnected")
		})
	}
}
