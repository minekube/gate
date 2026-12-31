package proxy

import (
	"bytes"
	"context"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	configpkt "go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

// queuedPacks is a queue of resource packs without a player.
type queuedPacks struct {
	resourcepack.Handler
	queue []*resourcepack.Info
}

func (q *queuedPacks) IsOutstanding(pack *resourcepack.Info) bool {
	return slices.Contains(q.queue, pack)
}

func TestJoinBudgetWaitsForThePlayer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, cancel := newJoinBudget(context.Background(), time.Second)
		defer cancel()
		pack, packOfProxy := &resourcepack.Info{}, &resourcepack.Info{}
		packs := &queuedPacks{queue: []*resourcepack.Info{packOfProxy, pack}}

		time.Sleep(900 * time.Millisecond)
		b.packQueued(pack)
		b.settlePacks(packs)
		b.codeOfConductShown()
		_, hasDeadline := b.Deadline()
		require.False(t, hasDeadline, "no deadline while the player reads")
		time.Sleep(time.Hour)
		packs.queue = []*resourcepack.Info{packOfProxy}
		b.settlePacks(packs)
		time.Sleep(time.Hour)
		require.NoError(t, b.Err(), "the code of conduct is still open")

		b.codeOfConductAccepted()
		time.Sleep(900 * time.Millisecond)
		b.codeOfConductAccepted() // must not give more time
		b.settlePacks(packs)
		require.NoError(t, b.Err(), "the whole timeout runs again after the answer")
		time.Sleep(200 * time.Millisecond)
		<-b.Done()
		require.ErrorIs(t, b.Err(), context.DeadlineExceeded)
	})
}

func TestJoinBudgetWaitsForNothingOnceTheBackendIsConfigured(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, cancel := newJoinBudget(context.Background(), time.Second)
		defer cancel()
		b.packQueued(&resourcepack.Info{})
		b.codeOfConductShown()
		time.Sleep(time.Hour)

		b.backendConfigured()
		b.packQueued(&resourcepack.Info{})
		configured := time.Now()
		<-b.Done()
		require.Equal(t, time.Second, time.Since(configured))
	})
}

func TestJoinBudgetEndsWithItsParent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, cancelParent := context.WithCancel(context.Background())
		b, cancel := newJoinBudget(parent, time.Second)
		defer cancel()
		b.codeOfConductShown()
		child, cancelChild := context.WithCancel(b)
		defer cancelChild()
		require.Same(t, b, joinBudgetOf(child))
		cancelParent()
		<-child.Done()
		require.ErrorIs(t, b.Err(), context.Canceled)
	})
}

func TestStalledInFlightConnectWaitsForThePlayer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, cancel := newJoinBudget(context.Background(), time.Second)
		defer cancel()
		conn := &serverConnection{}
		conn.joinBudget.Store(b)
		player := &connectedPlayer{connInFlight: conn, connInFlightStart: time.Now()}

		b.codeOfConductShown()
		time.Sleep(time.Hour)
		require.False(t, stalledInFlightConnect(player, 2*time.Second), "the player reads the question")
		b.codeOfConductAccepted()
		require.False(t, stalledInFlightConnect(player, 2*time.Second), "the timeout has just begun anew")
		time.Sleep(3 * time.Second)
		require.True(t, stalledInFlightConnect(player, 2*time.Second))
	})
}

// joinQuestion is something a backend asks the player in the configuration phase.
type joinQuestion struct {
	ask     proto.Packet
	answers []proto.Packet
}

func packQuestion() joinQuestion {
	id := uuid.New()
	hash := strings.Repeat(id.String()[:8], 5) // another pack each time
	return joinQuestion{
		&packet.ResourcePackRequest{ID: id, URL: "http://127.0.0.1/pack.zip", Hash: hash, Required: true},
		[]proto.Packet{
			&packet.ResourcePackResponse{ID: id, Status: packet.AcceptedResourcePackResponseStatus},
			&packet.ResourcePackResponse{ID: id, Status: packet.DownloadedResourcePackResponseStatus},
			&packet.ResourcePackResponse{ID: id, Status: packet.SuccessfulResourcePackResponseStatus},
		},
	}
}

func joinQuestions() map[string]joinQuestion {
	var conduct bytes.Buffer
	util.PanicWriter(&conduct).String("Be kind.")
	return map[string]joinQuestion{
		"resource pack": packQuestion(),
		"code of conduct": {
			&configpkt.CodeOfConductPacket{Data: conduct.Bytes()},
			[]proto.Packet{&configpkt.CodeOfConductAcceptPacket{}},
		},
	}
}

const joinTestTimeout = 500 * time.Millisecond

// joinUntilQuestion joins a backend that asks question, and returns once the client has it.
// The backend goes on with script.
func joinUntilQuestion(t *testing.T, question proto.Packet, script func(net.Conn) error) (*Proxy, *swClient, ackServer) {
	t.Helper()
	protocol := swProtocol.Protocol
	id, name := uuid.New(), "Reader"
	backend := ackBackend(t, func(conn net.Conn) error {
		if err := ackBackendLogin(conn, id, name); err != nil {
			return err
		}
		if err := swWriteCB(conn, protocol, state.Config, question); err != nil {
			return err
		}
		return script(conn)
	})
	p, _, conn := ackStartProxy(t, map[string]string{"smp": backend.addr}, []string{"smp"}, joinTestTimeout, id, name)
	c := swClientLogin(t, conn, protocol, id, name)
	_, err := c.readUntil(swID(t, protocol, state.Config, question), "the question", 5*time.Second)
	require.NoError(t, err)
	return p, c, backend
}

func writeServerBound(t *testing.T, c *swClient, p proto.Packet) {
	t.Helper()
	var frame bytes.Buffer
	util.PanicWriter(&frame).VarInt(swServerBoundID(t, c.protocol, c.state, p))
	require.NoError(t, p.Encode(&proto.PacketContext{Direction: proto.ServerBound, Protocol: c.protocol}, &frame))
	require.NoError(t, ctWriteFrame(c.conn, frame.Bytes()))
}

// A player reads a question for as long as they want. That must not use up the
// connection timeout, which is there for the backend.
func TestJoinSurvivesASlowAnswer(t *testing.T) {
	for name, question := range joinQuestions() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			protocol := swProtocol.Protocol
			idFinish := swServerBoundID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
			last := swServerBoundID(t, protocol, state.Config, question.answers[0])
			stop := make(chan struct{})
			t.Cleanup(func() { close(stop) })
			_, c, backend := joinUntilQuestion(t, question.ask, func(conn net.Conn) error {
				for range question.answers {
					if _, err := swReadBackend(conn, 10*time.Second, "answer", nil, last); err != nil {
						return err
					}
				}
				if err := ackBackendJoin(conn, idFinish, 1001); err != nil {
					return err
				}
				<-stop
				return nil
			})

			time.Sleep(3 * joinTestTimeout)
			for _, answer := range question.answers {
				writeServerBound(t, c, answer)
			}
			_, err := c.readUntil(swID(t, protocol, state.Config, &configpkt.FinishedUpdate{}), "config FinishedUpdate", 5*time.Second)
			if err != nil {
				select {
				case backendErr := <-backend.err:
					t.Fatalf("%v; backend: %v", err, backendErr)
				default:
					t.Fatal(err)
				}
			}
			require.NoError(t, c.writeID(idFinish))
			c.state = state.Play
			_, err = c.readUntil(swID(t, protocol, state.Play, &packet.JoinGame{}), "JoinGame", 5*time.Second)
			require.NoError(t, err)
		})
	}
}

// reportClose returns a script that reports when Gate closes the connection.
func reportClose(closed chan<- time.Time) func(net.Conn) error {
	return func(conn net.Conn) error {
		_ = conn.SetReadDeadline(time.Time{}) // the login has set one
		_, _ = io.Copy(io.Discard, conn)
		closed <- time.Now()
		return nil
	}
}

func requireClosed(t *testing.T, closed <-chan time.Time) time.Time {
	t.Helper()
	select {
	case at := <-closed:
		return at
	case <-time.After(5 * time.Second):
		t.Fatal("Gate keeps the connection to the backend")
		return time.Time{}
	}
}

// The connection timeout still bounds a backend that has the answer and does not go on.
func TestJoinIsBoundedAfterTheAnswer(t *testing.T) {
	for name, question := range joinQuestions() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			closed := make(chan time.Time, 1)
			_, c, _ := joinUntilQuestion(t, question.ask, reportClose(closed))
			time.Sleep(2 * joinTestTimeout)
			answered := time.Now()
			for _, answer := range question.answers {
				writeServerBound(t, c, answer)
			}
			at := requireClosed(t, closed)
			require.GreaterOrEqual(t, at.Sub(answered), joinTestTimeout-50*time.Millisecond, "the whole timeout runs again")
		})
	}
}

// Without the timeout, only the connections end the join of a player who leaves at the question.
func TestJoinEndsWhenThePlayerLeavesAtTheQuestion(t *testing.T) {
	for name, question := range joinQuestions() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			closed := make(chan time.Time, 1)
			p, c, _ := joinUntilQuestion(t, question.ask, reportClose(closed))
			require.NoError(t, c.conn.Close())
			requireClosed(t, closed)
			require.Eventually(t, func() bool { return p.PlayerCount() == 0 }, 5*time.Second, 10*time.Millisecond)
		})
	}
}

// A backend may finish its configuration without waiting for the player. From then
// on, only the backend can be the reason for a join that takes long.
func TestJoinIsBoundedWhenTheBackendDoesNotWaitForTheAnswer(t *testing.T) {
	t.Parallel()
	protocol := swProtocol.Protocol
	idFinish := swServerBoundID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	closed := make(chan time.Time, 1)
	_, c, _ := joinUntilQuestion(t, packQuestion().ask, func(conn net.Conn) error {
		if err := swWriteCB(conn, protocol, state.Config, &configpkt.FinishedUpdate{}); err != nil {
			return err
		}
		return reportClose(closed)(conn)
	})
	_, err := c.readUntil(swID(t, protocol, state.Config, &configpkt.FinishedUpdate{}), "config FinishedUpdate", 5*time.Second)
	require.NoError(t, err)
	require.NoError(t, c.writeID(idFinish))
	requireClosed(t, closed)
}

// A pack that the proxy sent is no question of the backend.
func TestJoinIsBoundedWhileAPackOfTheProxyIsOpen(t *testing.T) {
	t.Parallel()
	closed := make(chan time.Time, 1)
	question := packQuestion()
	p, c, _ := joinUntilQuestion(t, question.ask, reportClose(closed))
	player := p.Players()[0].(*connectedPlayer)
	require.NoError(t, player.resourcePackHandler.QueueResourcePack(&resourcepack.Info{
		ID: uuid.New(), URL: "http://127.0.0.1/proxy.zip", Origin: resourcepack.PluginOnProxyOrigin,
	}))
	for _, answer := range question.answers {
		writeServerBound(t, c, answer)
	}
	requireClosed(t, closed)
}

// Nobody has asked the player yet while a plugin looks at the request.
func TestJoinIsBoundedWhileAPluginHandlesTheRequest(t *testing.T) {
	t.Parallel()
	protocol := swProtocol.Protocol
	id, name := uuid.New(), "Reader"
	closed, release := make(chan time.Time, 1), make(chan struct{})
	t.Cleanup(func() { close(release) })
	backend := ackBackend(t, func(conn net.Conn) error {
		if err := ackBackendLogin(conn, id, name); err != nil {
			return err
		}
		if err := swWriteCB(conn, protocol, state.Config, packQuestion().ask); err != nil {
			return err
		}
		return reportClose(closed)(conn)
	})
	p, _, conn := ackStartProxy(t, map[string]string{"smp": backend.addr}, []string{"smp"}, joinTestTimeout, id, name)
	event.Subscribe(p.Event(), 0, func(*ServerResourcePackSendEvent) { <-release })
	swClientLogin(t, conn, protocol, id, name)
	requireClosed(t, closed)
}

// The answer to a pack arrives while a plugin still looks at the request for the
// next one. The player must have time for that one too.
func TestJoinSurvivesASlowAnswerToTheSecondPack(t *testing.T) {
	t.Parallel()
	protocol := swProtocol.Protocol
	first, second := packQuestion(), packQuestion()
	closed, askSecond := make(chan time.Time, 1), make(chan struct{})
	p, c, _ := joinUntilQuestion(t, first.ask, func(conn net.Conn) error {
		<-askSecond
		if err := swWriteCB(conn, protocol, state.Config, second.ask); err != nil {
			return err
		}
		return reportClose(closed)(conn)
	})
	entered, release := make(chan struct{}), make(chan struct{})
	event.Subscribe(p.Event(), 0, func(*ServerResourcePackSendEvent) {
		close(entered)
		<-release
	})
	close(askSecond)
	<-entered
	for _, answer := range first.answers {
		writeServerBound(t, c, answer)
	}
	budget := p.Players()[0].(*connectedPlayer).connectionInFlight().joinBudget.Load()
	require.Eventually(t, func() bool {
		_, running := budget.runningSince()
		return running
	}, 5*time.Second, time.Millisecond, "the first pack is answered")
	close(release)
	_, err := c.readUntil(swID(t, protocol, state.Config, second.ask), "the second pack", 5*time.Second)
	require.NoError(t, err)
	select {
	case <-closed:
		t.Fatal("the player was thrown out while they read the question")
	case <-time.After(3 * joinTestTimeout):
	}
}

// packJoin is a join in progress whose player and backend are fake connections.
func packJoin(t *testing.T, protocol proto.Protocol) (*backendConfigSessionHandler, *joinBudget) {
	t.Helper()
	budget, cancel := newJoinBudget(context.Background(), time.Hour)
	t.Cleanup(cancel)
	player := &connectedPlayer{MinecraftConn: &testMinecraftConn{protocol: protocol}, log: logr.Discard()}
	player.sessionHandlerDeps = &sessionHandlerDeps{proxy: &Proxy{event: event.Nop}}
	player.resourcePackHandler = resourcepack.NewHandler(player, event.Nop)
	conn := &serverConnection{player: player, connection: &testMinecraftConn{protocol: protocol}, log: logr.Discard()}
	conn.joinBudget.Store(budget)
	return &backendConfigSessionHandler{serverConn: conn, log: logr.Discard()}, budget
}

// A legacy player who declined a pack is not asked about the next optional one.
func TestJoinBudgetRunsAfterAnAutomaticDecline(t *testing.T) {
	backend, budget := packJoin(t, version.Minecraft_1_20_2.Protocol)
	backend.handleResourcePackRequest(&packet.ResourcePackRequest{URL: "http://127.0.0.1/first.zip"})
	_, running := budget.runningSince()
	require.False(t, running, "the player reads the question")

	packs := backend.serverConn.player.resourcePackHandler
	_, err := packs.OnResourcePackResponse(&resourcepack.ResponseBundle{Status: packet.DeclinedResourcePackResponseStatus})
	require.NoError(t, err)
	budget.settlePacks(packs)
	backend.handleResourcePackRequest(&packet.ResourcePackRequest{URL: "http://127.0.0.1/second.zip"})
	_, running = budget.runningSince()
	require.True(t, running, "nobody asks the player")
}

func TestJoinBudgetRunsOnceTheBackendRemovesThePack(t *testing.T) {
	backend, budget := packJoin(t, version.Minecraft_1_20_3.Protocol)
	id := uuid.New()
	backend.handleResourcePackRequest(&packet.ResourcePackRequest{ID: id, URL: "http://127.0.0.1/pack.zip"})
	_, running := budget.runningSince()
	require.False(t, running, "the player reads the question")

	backend.handleRemoveResourcePackRequest(&packet.RemoveResourcePack{ID: id})
	_, running = budget.runningSince()
	require.True(t, running, "the backend has withdrawn the question")
}

// budgetReporter is a player who reports the budget of each join.
type budgetReporter struct {
	Player
	ConnectionRequest
	budgets chan *joinBudget
}

func (r *budgetReporter) CreateConnectionRequest(RegisteredServer) ConnectionRequest { return r }

func (r *budgetReporter) ConnectWithIndication(ctx context.Context) bool {
	r.budgets <- joinBudgetOf(ctx)
	return true
}

// One player who reads a question must not change the timeout of the others.
func TestPlayersSentTogetherHaveTheirOwnBudgets(t *testing.T) {
	cfg := config.DefaultConfig
	p := &Proxy{
		cfg:     &cfg,
		servers: map[string]*registeredServer{"smp": newRegisteredServer(nil)},
	}
	player := &budgetReporter{budgets: make(chan *joinBudget, 2)}
	require.NoError(t, connectPlayersToServer(nil, p, "smp", player, player))
	first, second := <-player.budgets, <-player.budgets
	require.NotNil(t, first)
	require.NotSame(t, first, second)
}
