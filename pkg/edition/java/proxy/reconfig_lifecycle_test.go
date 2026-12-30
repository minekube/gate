package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"
	"go.minekube.com/common/minecraft/component"

	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/tablist/playerinfo"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/state/states"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/internal/tablist"
	"go.minekube.com/gate/pkg/util/uuid"
)

const reconfigPlayerName = "Reconfig"

// reconfigClient plays a client. Like vanilla it is in play as soon as it is told
// that its configuration has ended, and it goes on reading until it has answered.
type reconfigClient struct {
	conn        net.Conn
	startDelay  time.Duration // before it answers to the start of a configuration
	startWait   chan struct{} // what the answer to the start of a configuration waits for
	finishDelay time.Duration // before it answers to the end of a configuration
	finishWait  chan struct{} // what the answer to every end but the first waits for
	packsDelay  time.Duration // before it answers which packs it knows

	mu     sync.Mutex  // guards writes
	events chan string // what the client is told, see run
}

func (c *reconfigClient) write(id int, body ...byte) {
	var b bytes.Buffer
	util.PanicWriter(&b).VarInt(id)
	b.Write(body)
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = ctWriteFrame(c.conn, b.Bytes())
}

// run reports "start", "finish", "join <entity id>", "disconnect" and "closed".
func (c *reconfigClient) run(t *testing.T) {
	protocol := swProtocol.Protocol
	var (
		idConfigFinish     = swID(t, protocol, state.Config, &config.FinishedUpdate{})
		idConfigDisconnect = swID(t, protocol, state.Config, &packet.Disconnect{})
		idAskPacks         = swID(t, protocol, state.Config, &config.KnownPacks{})
		idKnownPacks       = swServerBoundID(t, protocol, state.Config, &config.KnownPacks{})
		idConfigPack       = swID(t, protocol, state.Config, &packet.ResourcePackRequest{})
		idConfigPackDone   = swServerBoundID(t, protocol, state.Config, &packet.ResourcePackResponse{})
		idPlayStart        = swID(t, protocol, state.Play, &config.StartUpdate{})
		idPlayJoin         = swID(t, protocol, state.Play, &packet.JoinGame{})
		idPlayDisconnect   = swID(t, protocol, state.Play, &packet.Disconnect{})
		idFinished         = swServerBoundID(t, protocol, state.Config, &config.FinishedUpdate{})
		idStarted          = swServerBoundID(t, protocol, state.Play, &config.FinishedUpdate{})
	)
	c.events = make(chan string, 1000)
	go func() {
		defer close(c.events)
		current, ends := state.Config, 0
		for {
			id, body, err := ctReadPacket(c.conn)
			if err != nil {
				c.events <- "closed"
				return
			}
			switch {
			case current == state.Config && id == idConfigFinish:
				c.events <- "finish"
				current = state.Play
				ends++
				go func(first bool) {
					time.Sleep(c.finishDelay)
					if !first && c.finishWait != nil {
						<-c.finishWait
					}
					c.write(idFinished)
				}(ends == 1)
			case current == state.Config && id == idAskPacks:
				time.Sleep(c.packsDelay)
				c.write(idKnownPacks, body...)
			case current == state.Config && id == idConfigPack:
				c.write(idConfigPackDone, append(body[:16:16], 0)...) // loaded
			case current == state.Play && id == idPlayStart:
				c.events <- "start"
				time.Sleep(c.startDelay)
				if c.startWait != nil {
					<-c.startWait
				}
				c.write(idStarted)
				current = state.Config
			case current == state.Play && id == idPlayJoin:
				entity, _ := util.ReadInt(bytes.NewReader(body))
				c.events <- fmt.Sprintf("join %d", entity)
			case current == state.Config && id == idConfigDisconnect, current == state.Play && id == idPlayDisconnect:
				c.events <- "disconnect"
			}
		}
	}()
}

// awaitEvent returns what the client saw up to the first event that is one of want.
func awaitEvent(t *testing.T, events <-chan string, logs *logCapture, want ...string) []string {
	t.Helper()
	var seen []string
	deadline := time.After(8 * time.Second)
	for {
		select {
		case e, ok := <-events:
			require.True(t, ok, "the client is gone, it saw %v\n%v", seen, logs.snapshot())
			seen = append(seen, e)
			if slices.Contains(want, e) {
				return seen
			}
		case <-deadline:
			t.Fatalf("the client was left alone, it waits for %v and saw %v\n%v", want, seen, logs.snapshot())
		}
	}
}

func startReconfigPlayer(t *testing.T, servers map[string]string, id uuid.UUID, client *reconfigClient) (*Proxy, *connectedPlayer, *logCapture) {
	t.Helper()
	p, logs, conn := ackStartProxy(t, servers, []string{"current"}, 5*time.Second, id, reconfigPlayerName)
	return p, joinReconfigPlayer(t, p, logs, conn, id, client), logs
}

func joinReconfigPlayer(t *testing.T, p *Proxy, logs *logCapture, conn net.Conn, id uuid.UUID, client *reconfigClient) *connectedPlayer {
	t.Helper()
	swClientLogin(t, conn, swProtocol.Protocol, id, reconfigPlayerName)
	client.conn = conn
	client.run(t)
	awaitEvent(t, client.events, logs, "join 1")
	player := p.Player(id).(*connectedPlayer)
	require.Eventually(t, func() bool {
		return player.connectedServer() != nil && player.connectionInFlight() == nil
	}, 3*time.Second, time.Millisecond)
	return player
}

// currentServer is a server that lets the player join and then runs script.
func currentServer(t *testing.T, id uuid.UUID, script func(net.Conn) error) string {
	t.Helper()
	idFinished := swServerBoundID(t, swProtocol.Protocol, state.Config, &config.FinishedUpdate{})
	return ackBackend(t, func(c net.Conn) error {
		if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
			return err
		}
		if err := ackBackendJoin(c, idFinished, 1); err != nil {
			return err
		}
		return script(c)
	}).addr
}

// nextServer is a server the player can go on to. It takes the given times
// before the login and before the end of the configuration.
func nextServer(t *testing.T, id uuid.UUID, login, configuration time.Duration) string {
	t.Helper()
	idFinished := swServerBoundID(t, swProtocol.Protocol, state.Config, &config.FinishedUpdate{})
	return ackBackend(t, func(c net.Conn) error {
		time.Sleep(login)
		if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
			return err
		}
		time.Sleep(configuration)
		if err := ackBackendJoin(c, idFinished, 2); err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, c)
		return nil
	}).addr
}

// reconfigure sends the player back to the configuration, and ends it if finish.
func reconfigure(t *testing.T, c net.Conn, finish bool) error {
	protocol := swProtocol.Protocol
	if err := swWriteCB(c, protocol, state.Play, &config.StartUpdate{}); err != nil {
		return err
	}
	if _, err := swReadBackend(c, 5*time.Second, "start acknowledged", nil,
		swServerBoundID(t, protocol, state.Play, &config.FinishedUpdate{})); err != nil || !finish {
		return err
	}
	return swWriteCB(c, protocol, state.Config, &config.FinishedUpdate{})
}

// A proxy behind Gate can send the player back to the configuration on the
// connection they are already on. When that connection is lost in the middle,
// the player must be moved on, whether the client has finished or not, and
// whether the next server is quicker than the client's answer or not.
func TestLostServerDuringReconfigurationMovesPlayerOn(t *testing.T) {
	const answer = 150 * time.Millisecond
	joined := []string{"start", "finish", "start", "finish", "join 2"}
	for _, tt := range []struct {
		name                 string
		finish, next         bool
		login, configuration time.Duration
		want                 []string
	}{
		{"after the end", true, true, 0, 0, joined},
		{"after the end, slow login", true, true, 2 * answer, 0, joined},
		{"after the end, slow configuration", true, true, 0, 2 * answer, joined},
		{"after the end, no other server", true, false, 0, 0, []string{"start", "finish", "disconnect"}},
		{"before the end", false, true, 0, 0, []string{"start", "finish", "join 2"}},
		{"before the end, no other server", false, false, 0, 0, []string{"start", "disconnect"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			id, begin := uuid.New(), make(chan struct{})
			servers := map[string]string{"current": currentServer(t, id, func(c net.Conn) error {
				<-begin
				err := reconfigure(t, c, tt.finish)
				time.Sleep(answer / 5)
				return err // closes the connection, before the client has answered
			})}
			if tt.next {
				servers["hub"] = nextServer(t, id, tt.login, tt.configuration)
			}
			client := &reconfigClient{finishDelay: answer}
			p, _, logs := startReconfigPlayer(t, servers, id, client)
			close(begin)
			require.Equal(t, tt.want, awaitEvent(t, client.events, logs, "join 2", "disconnect", "closed"))
			require.Eventually(t, func() bool {
				return p.Server("current").Players().Len() == 0
			}, 3*time.Second, time.Millisecond, "the lost server still lists the player")
		})
	}
}

// The server can also be lost before the client has answered to the start of the
// reconfiguration. The client must not be asked to start another one.
func TestLostServerBeforeReconfigurationMovesPlayerOn(t *testing.T) {
	t.Parallel()
	id, begin := uuid.New(), make(chan struct{})
	servers := map[string]string{
		"hub": nextServer(t, id, 0, 0),
		"current": currentServer(t, id, func(c net.Conn) error {
			<-begin
			err := swWriteCB(c, swProtocol.Protocol, state.Play, &config.StartUpdate{})
			time.Sleep(10 * time.Millisecond)
			_ = c.(*net.TCPConn).SetLinger(0)
			return err
		}),
	}
	client := &reconfigClient{startDelay: 150 * time.Millisecond}
	_, _, logs := startReconfigPlayer(t, servers, id, client)
	close(begin)
	// Gate does not read from the server now, so it is a write that finds the
	// connection closed
	for range 5 {
		time.Sleep(20 * time.Millisecond)
		client.write(0x7f, 1)
	}
	require.Equal(t, []string{"start", "finish", "join 2"}, awaitEvent(t, client.events, logs, "join 2", "disconnect", "closed"))
}

// A server that kicks the player during a reconfiguration closes the connection
// as well, and the client may still write to it. That is one kick, not two.
func TestKickDuringReconfigurationIsHandledOnce(t *testing.T) {
	for _, finish := range []bool{false, true} {
		t.Run(fmt.Sprintf("finish=%v", finish), func(t *testing.T) {
			t.Parallel()
			protocol, id, begin := swProtocol.Protocol, uuid.New(), make(chan struct{})
			servers := map[string]string{
				"lobby": nextServer(t, id, 0, 0),
				"current": currentServer(t, id, func(c net.Conn) error {
					<-begin
					if err := reconfigure(t, c, finish); err != nil {
						return err
					}
					registry, kickState := state.Config, states.ConfigState
					if finish {
						registry, kickState = state.Play, states.PlayState
					}
					err := swWriteCB(c, protocol, registry,
						packet.NewDisconnect(&component.Text{Content: "maintenance"}, protocol, kickState))
					time.Sleep(10 * time.Millisecond)
					_ = c.(*net.TCPConn).SetLinger(0)
					return err
				}),
			}
			client := &reconfigClient{finishDelay: 50 * time.Millisecond}
			p, _, logs := startReconfigPlayer(t, servers, id, client)
			var kicks atomic.Int64
			event.Subscribe(p.Event(), 1, func(e *KickedFromServerEvent) {
				kicks.Add(1)
				time.Sleep(100 * time.Millisecond) // the client writes meanwhile
				e.SetResult(&RedirectPlayerKickResult{Server: p.Server("lobby")})
			})
			close(begin)
			if !finish {
				go func() {
					for range 5 {
						time.Sleep(15 * time.Millisecond)
						client.write(0x7f, 1)
					}
				}()
			}
			seen := awaitEvent(t, client.events, logs, "join 2", "disconnect", "closed")
			require.Equal(t, "join 2", seen[len(seen)-1])
			require.EqualValues(t, 1, kicks.Load())
		})
	}
}

// slowCloseInfo dials connections whose close takes a moment.
type slowCloseInfo struct {
	ServerInfo
	closing chan struct{}
}

func (i *slowCloseInfo) Dial(ctx context.Context, _ Player) (net.Conn, error) {
	c, err := new(net.Dialer).DialContext(ctx, "tcp", i.Addr().String())
	return &slowCloseConn{Conn: c, closing: i.closing}, err
}

type slowCloseConn struct {
	net.Conn
	closing chan struct{}
	once    sync.Once
}

func (c *slowCloseConn) Close() error {
	c.once.Do(func() { close(c.closing) })
	time.Sleep(5 * time.Millisecond)
	return c.Conn.Close()
}

// The client answers while the connection of the server is being closed, so the
// failed answer to that server and the close notice the loss at the same time.
func TestAnswerDuringCloseDoesNotLeavePlayerAlone(t *testing.T) {
	t.Parallel()
	id, begin, closing := uuid.New(), make(chan struct{}), make(chan struct{})
	addr := currentServer(t, id, func(c net.Conn) error {
		<-begin
		err := reconfigure(t, c, true)
		time.Sleep(20 * time.Millisecond)
		return err
	})
	p, logs, conn := ackStartProxy(t, map[string]string{"other": addr}, []string{"current"}, 5*time.Second, id, reconfigPlayerName)
	_, err := p.Register(&slowCloseInfo{ServerInfo: NewServerInfo("current", p.Server("other").ServerInfo().Addr()), closing: closing})
	require.NoError(t, err)
	client := &reconfigClient{finishWait: closing}
	joinReconfigPlayer(t, p, logs, conn, id, client)
	close(begin)
	awaitEvent(t, client.events, logs, "disconnect", "closed")
}

// The client's reader can be what finds the connection of the server closed, by
// writing to it. The next server waits for answers that only this reader can
// read, so it must not be held up by the way to that server.
func TestLostServerDoesNotHoldUpTheReader(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	current := currentServer(t, id, func(c net.Conn) error {
		_, _ = io.Copy(io.Discard, c)
		return nil
	})
	p, player, _ := startReconfigPlayer(t, map[string]string{"current": current}, id, &reconfigClient{})
	kicked, release := make(chan struct{}), make(chan struct{})
	event.Subscribe(p.Event(), 1, func(*KickedFromServerEvent) {
		close(kicked)
		<-release
	})
	defer close(release)

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_ = player.connectedServer().conn().Close()
	}()
	for what, done := range map[string]chan struct{}{"the failover": kicked, "the close": closed} {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s is held up", what)
		}
	}
}

// slowTabList stands for a client that takes its data slowly.
type slowTabList struct{ tablist.InternalTabList }

func (s *slowTabList) HeaderFooter() (component.Component, component.Component) {
	time.Sleep(2 * time.Millisecond)
	return s.InternalTabList.HeaderFooter()
}

// The next server sends its players as soon as it is told that the client has
// finished. Cleaning up the tab list of the last server must not remove them.
func TestReconfigurationKeepsTabListOfNextServer(t *testing.T) {
	t.Parallel()
	const switches = 20
	var (
		protocol   = swProtocol.Protocol
		idFinished = swServerBoundID(t, protocol, state.Config, &config.FinishedUpdate{})
		id         = uuid.New()
		next       = make(chan uuid.UUID)
	)
	current := currentServer(t, id, func(c net.Conn) error {
		entity := 1
		for other := range next {
			entity++
			if err := reconfigure(t, c, true); err != nil {
				return err
			}
			if _, err := swReadBackend(c, 5*time.Second, "finished", nil, idFinished); err != nil {
				return err
			}
			if err := swWriteCB(c, protocol, state.Play, &playerinfo.Upsert{
				ActionSet: []playerinfo.UpsertAction{playerinfo.AddPlayerAction, playerinfo.UpdateListedAction},
				Entries:   []*playerinfo.Entry{{ProfileID: other, Listed: true, Profile: profile.GameProfile{ID: other, Name: "Other"}}},
			}); err != nil {
				return err
			}
			if err := swWriteCB(c, protocol, state.Play, swJoinGame(entity)); err != nil {
				return err
			}
		}
		return nil
	})
	defer close(next)
	client := &reconfigClient{}
	_, player, logs := startReconfigPlayer(t, map[string]string{"current": current}, id, client)
	player.tabList = &slowTabList{player.tabList}
	for i := range switches {
		other := uuid.New()
		next <- other
		awaitEvent(t, client.events, logs, fmt.Sprintf("join %d", i+2))
		time.Sleep(5 * time.Millisecond) // a late cleanup would come now
		require.Contains(t, player.tabList.Entries(), other, "switch %d", i+1)
	}
}
