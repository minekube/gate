package proxy

import (
	"bytes"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	configpkt "go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

func TestJoinBudgetWaitsForThePlayer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, cancel := newJoinBudget(context.Background(), time.Second)
		defer cancel()

		time.Sleep(900 * time.Millisecond)
		b.ask(resourcePackQuestion)
		b.ask(codeOfConductQuestion)
		_, ok := b.Deadline()
		require.False(t, ok, "no deadline while the player reads")
		time.Sleep(time.Hour)
		b.answered(resourcePackQuestion)
		time.Sleep(time.Hour)
		require.NoError(t, b.Err(), "one question is still open")

		b.answered(codeOfConductQuestion)
		time.Sleep(900 * time.Millisecond)
		b.answered(codeOfConductQuestion) // must not give more time
		require.NoError(t, b.Err(), "the whole timeout runs again after the answer")
		time.Sleep(200 * time.Millisecond)
		synctest.Wait()
		<-b.Done()
		require.ErrorIs(t, b.Err(), context.DeadlineExceeded)
	})
}

func TestJoinBudgetEndsWithItsParent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, cancelParent := context.WithCancel(context.Background())
		b, cancel := newJoinBudget(parent, time.Second)
		defer cancel()
		b.ask(resourcePackQuestion)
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

		b.ask(resourcePackQuestion)
		time.Sleep(time.Hour)
		require.False(t, stalledInFlightConnect(player, 2*time.Second), "the player reads the question")
		b.answered(resourcePackQuestion)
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

func joinQuestions() map[string]joinQuestion {
	id := uuid.New()
	pack := &packet.ResourcePackRequest{ID: id, URL: "http://127.0.0.1/pack.zip", Hash: strings.Repeat("a", 40), Required: true}
	var conduct bytes.Buffer
	util.PanicWriter(&conduct).String("Be kind.")
	return map[string]joinQuestion{
		"resource pack": {pack, []proto.Packet{
			&packet.ResourcePackResponse{ID: id, Status: packet.AcceptedResourcePackResponseStatus},
			&packet.ResourcePackResponse{ID: id, Status: packet.DownloadedResourcePackResponseStatus},
			&packet.ResourcePackResponse{ID: id, Status: packet.SuccessfulResourcePackResponseStatus},
		}},
		"code of conduct": {&configpkt.CodeOfConductPacket{Data: conduct.Bytes()}, []proto.Packet{
			&configpkt.CodeOfConductAcceptPacket{},
		}},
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
		_, _ = io.Copy(io.Discard, conn)
		closed <- time.Now()
		return nil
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
			select {
			case at := <-closed:
				require.GreaterOrEqual(t, at.Sub(answered), joinTestTimeout-50*time.Millisecond, "the whole timeout runs again")
			case <-time.After(5 * time.Second):
				t.Fatal("the join is not bounded anymore")
			}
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
			select {
			case <-closed:
			case <-time.After(5 * time.Second):
				t.Fatal("Gate keeps the connection to the backend")
			}
			require.Eventually(t, func() bool { return p.PlayerCount() == 0 }, 5*time.Second, 10*time.Millisecond)
		})
	}
}
