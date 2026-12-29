package proxy

import (
	"bytes"
	"fmt"
	"io"
	"net"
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
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/internal/tablist"
	"go.minekube.com/gate/pkg/util/uuid"
)

const reconfigPlayerName = "Reconfig"

// startReconfigClient plays a client that needs answerDelay to finish a
// configuration. It returns what the client is told: "finish", "disconnect",
// "closed" and "join <entity id>".
func startReconfigClient(t *testing.T, conn net.Conn, answerDelay time.Duration) <-chan string {
	t.Helper()
	protocol := swProtocol.Protocol
	var (
		idConfigFinish     = swID(t, protocol, state.Config, &config.FinishedUpdate{})
		idConfigDisconnect = swID(t, protocol, state.Config, &packet.Disconnect{})
		idPlayStart        = swID(t, protocol, state.Play, &config.StartUpdate{})
		idPlayJoin         = swID(t, protocol, state.Play, &packet.JoinGame{})
		idPlayDisconnect   = swID(t, protocol, state.Play, &packet.Disconnect{})
		idFinished         = swServerBoundID(t, protocol, state.Config, &config.FinishedUpdate{})
		idStarted          = swServerBoundID(t, protocol, state.Play, &config.FinishedUpdate{})
	)
	events := make(chan string, 1000)
	answer := func(id int) {
		var b bytes.Buffer
		util.PanicWriter(&b).VarInt(id)
		_ = ctWriteFrame(conn, b.Bytes())
	}
	go func() {
		defer close(events)
		current := state.Config
		for {
			id, body, err := ctReadPacket(conn)
			if err != nil {
				events <- "closed"
				return
			}
			switch {
			case current == state.Config && id == idConfigFinish:
				events <- "finish"
				time.Sleep(answerDelay)
				answer(idFinished)
				current = state.Play
			case current == state.Play && id == idPlayStart:
				answer(idStarted)
				current = state.Config
			case current == state.Play && id == idPlayJoin:
				entity, _ := util.ReadInt(bytes.NewReader(body))
				events <- fmt.Sprintf("join %d", entity)
			case current == state.Config && id == idConfigDisconnect, current == state.Play && id == idPlayDisconnect:
				events <- "disconnect"
			}
		}
	}()
	return events
}

// awaitEvent returns the first event of the client that is one of want.
func awaitEvent(t *testing.T, events <-chan string, logs *logCapture, want ...string) string {
	t.Helper()
	var seen []string
	deadline := time.After(8 * time.Second)
	for {
		select {
		case e, ok := <-events:
			require.True(t, ok, "the client is gone, it saw %v\n%v", seen, logs.snapshot())
			seen = append(seen, e)
			for _, w := range want {
				if e == w {
					return e
				}
			}
		case <-deadline:
			t.Fatalf("the client was left alone, it waits for %v and saw %v\n%v", want, seen, logs.snapshot())
		}
	}
}

func startReconfigPlayer(t *testing.T, servers map[string]string, id uuid.UUID, answerDelay time.Duration) (*Proxy, *connectedPlayer, *logCapture, <-chan string) {
	t.Helper()
	p, logs, conn := ackStartProxy(t, servers, []string{"current"}, 5*time.Second, id, reconfigPlayerName)
	swClientLogin(t, conn, swProtocol.Protocol, id, reconfigPlayerName)
	events := startReconfigClient(t, conn, answerDelay)
	awaitEvent(t, events, logs, "join 1")
	player := p.Player(id).(*connectedPlayer)
	require.Eventually(t, func() bool {
		return player.connectedServer() != nil && player.connectionInFlight() == nil
	}, 3*time.Second, time.Millisecond)
	return p, player, logs, events
}

// A proxy behind Gate can send the player back to the configuration on the
// connection they are already on. When that connection is lost in the middle,
// the player must be moved on, whether the client has finished or not.
func TestLostServerDuringReconfigurationMovesPlayerOn(t *testing.T) {
	for _, tt := range []struct {
		name     string
		fallback bool
		finish   bool
		want     string
	}{
		{"after the end, with a fallback", true, true, "join 2"},
		{"after the end, without a fallback", false, true, "disconnect"},
		{"before the end, with a fallback", true, false, "join 2"},
		{"before the end, without a fallback", false, false, "disconnect"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var (
				protocol   = swProtocol.Protocol
				idFinished = swServerBoundID(t, protocol, state.Config, &config.FinishedUpdate{})
				idStarted  = swServerBoundID(t, protocol, state.Play, &config.FinishedUpdate{})
				id         = uuid.New()
				begin      = make(chan struct{})
			)
			servers := map[string]string{"current": ackBackend(t, func(c net.Conn) error {
				if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
					return err
				}
				if err := ackBackendJoin(c, idFinished, 1); err != nil {
					return err
				}
				<-begin
				if err := swWriteCB(c, protocol, state.Play, &config.StartUpdate{}); err != nil {
					return err
				}
				if _, err := swReadBackend(c, 5*time.Second, "start acknowledged", nil, idStarted); err != nil {
					return err
				}
				if tt.finish {
					if err := swWriteCB(c, protocol, state.Config, &config.FinishedUpdate{}); err != nil {
						return err
					}
					time.Sleep(30 * time.Millisecond)
				}
				return nil // closes the connection, before the client has answered
			}).addr}
			if tt.fallback {
				servers["hub"] = ackBackend(t, func(c net.Conn) error {
					time.Sleep(300 * time.Millisecond) // the client has answered by now
					if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
						return err
					}
					if err := ackBackendJoin(c, idFinished, 2); err != nil {
						return err
					}
					_, _ = io.Copy(io.Discard, c)
					return nil
				}).addr
			}
			p, _, logs, events := startReconfigPlayer(t, servers, id, 150*time.Millisecond)
			close(begin)
			require.Equal(t, tt.want, awaitEvent(t, events, logs, tt.want, "closed"))
			require.Eventually(t, func() bool {
				return p.Server("current").Players().Len() == 0
			}, 3*time.Second, time.Millisecond, "the lost server still lists the player")
		})
	}
}

// The client's reader can be what finds the connection of the server closed, by
// writing to it. The next server waits for answers that only this reader can
// read, so it must not be held up by the way to that server.
func TestLostServerDoesNotHoldUpTheReader(t *testing.T) {
	t.Parallel()
	idFinished := swServerBoundID(t, swProtocol.Protocol, state.Config, &config.FinishedUpdate{})
	id := uuid.New()
	current := ackBackend(t, func(c net.Conn) error {
		if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
			return err
		}
		if err := ackBackendJoin(c, idFinished, 1); err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, c)
		return nil
	})
	p, player, _, _ := startReconfigPlayer(t, map[string]string{"current": current.addr}, id, 0)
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
		idStarted  = swServerBoundID(t, protocol, state.Play, &config.FinishedUpdate{})
		id         = uuid.New()
		next       = make(chan uuid.UUID)
	)
	current := ackBackend(t, func(c net.Conn) error {
		if err := ackBackendLogin(c, id, reconfigPlayerName); err != nil {
			return err
		}
		if err := ackBackendJoin(c, idFinished, 1); err != nil {
			return err
		}
		entity := 1
		for other := range next {
			entity++
			if err := swWriteCB(c, protocol, state.Play, &config.StartUpdate{}); err != nil {
				return err
			}
			if _, err := swReadBackend(c, 5*time.Second, "start acknowledged", nil, idStarted); err != nil {
				return err
			}
			if err := swWriteCB(c, protocol, state.Config, &config.FinishedUpdate{}); err != nil {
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
	_, player, logs, events := startReconfigPlayer(t, map[string]string{"current": current.addr}, id, 0)
	player.tabList = &slowTabList{player.tabList}
	for i := range switches {
		other := uuid.New()
		next <- other
		awaitEvent(t, events, logs, fmt.Sprintf("join %d", i+2))
		time.Sleep(5 * time.Millisecond) // a late cleanup would come now
		require.Contains(t, player.tabList.Entries(), other, "switch %d", i+1)
	}
}
