package proxy

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"
	"go.minekube.com/common/minecraft/component"

	"go.minekube.com/gate/pkg/edition/java/proto/packet/chat"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

// chunk5TestConn is a client or backend connection that can block in
// WritePacket and run the owning player's teardown from Close, mirroring the
// real connection lifecycle.
type chunk5TestConn struct {
	*duplicateLoginTestConn
	writes    atomic.Int32
	entered   chan struct{}
	release   chan struct{}
	teardown  func()
	closeOnce sync.Once
}

func newChunk5TestConn(registry *state.Registry, blocked bool) *chunk5TestConn {
	c := &chunk5TestConn{
		duplicateLoginTestConn: newDuplicateLoginTestConn(registry),
		entered:                make(chan struct{}, 8),
		release:                make(chan struct{}),
	}
	if !blocked {
		close(c.release)
	}
	return c
}

func (c *chunk5TestConn) WritePacket(proto.Packet) error {
	c.writes.Add(1)
	select {
	case c.entered <- struct{}{}:
	default:
	}
	<-c.release
	return nil
}

func (c *chunk5TestConn) Close() error {
	_ = c.duplicateLoginTestConn.Close()
	c.closeOnce.Do(func() {
		if c.teardown != nil {
			c.teardown()
		}
	})
	return nil
}

func newChunk5Player(
	t *testing.T,
	p *Proxy,
	conn *chunk5TestConn,
	name string,
	id uuid.UUID,
) *connectedPlayer {
	t.Helper()
	player := newDuplicateLoginTestPlayer(p, conn, name, id)
	conn.teardown = player.teardown
	player.chatQueue = newChatQueue(player)
	require.True(t, p.registerConnection(player))
	return player
}

// TestSpoofChatInputRacesWithDiscardChatQueue races reads of p.chatQueue
// against server-switch swaps. Run with -race it pins the unsynchronized
// pointer race; after the race the current queue must still carry a packet.
func TestSpoofChatInputRacesWithDiscardChatQueue(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	client := &recordingConn{
		testMinecraftConn: &testMinecraftConn{},
		protocol:          version.Minecraft_1_21_5.Protocol,
	}
	player := newDuplicateLoginTestPlayer(p, client, "ChatRace", uuid.New())
	player.chatQueue = newChatQueue(player)

	backend := &recordingConn{
		testMinecraftConn: &testMinecraftConn{},
		protocol:          version.Minecraft_1_21_5.Protocol,
	}
	sc := &serverConnection{player: player, log: logr.Discard()}
	sc.connection = backend
	player.setConnectedServer(sc)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 300; j++ {
				_ = player.SpoofChatInput("say hi")
			}
		}()
	}
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 150; j++ {
				player.discardChatQueue()
				runtime.Gosched()
			}
		}()
	}
	close(start)
	wg.Wait()

	cq := player.chatQueue
	require.NotNil(t, cq)
	require.False(t, cq.closed.Load(), "current chat queue must stay open after swaps")
	cq.QueuePacketWithFunction(func(*ChatState) proto.Packet {
		return &chat.UnsignedPlayerCommand{
			SessionPlayerCommand: chat.SessionPlayerCommand{Command: "current"},
		}
	})
	require.Eventually(t, func() bool {
		for _, pkt := range backend.written() {
			if cmd, ok := pkt.(*chat.UnsignedPlayerCommand); ok && cmd.Command == "current" {
				return true
			}
		}
		return false
	}, 3*time.Second, 10*time.Millisecond, "packet queued on the current chat queue was not written")
}

// TestChatQueueReResolvesBackendAfterSwitch pins that a chat task blocked
// behind another entry must resolve the player's current backend when it
// writes, never the backend captured at enqueue time.
func TestChatQueueReResolvesBackendAfterSwitch(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	player := newDuplicateLoginTestPlayer(p, &recordingConn{
		testMinecraftConn: &testMinecraftConn{},
		protocol:          version.Minecraft_1_21_5.Protocol,
	}, "ChatSwitch", uuid.New())
	player.chatQueue = newChatQueue(player)
	cq := player.chatQueue

	oldBackend := &recordingConn{
		testMinecraftConn: &testMinecraftConn{},
		protocol:          version.Minecraft_1_21_5.Protocol,
	}
	oldSC := &serverConnection{player: player, log: logr.Discard()}
	oldSC.connection = oldBackend
	player.setConnectedServer(oldSC)

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		cq.QueuePacketWithFunction(func(*ChatState) proto.Packet {
			close(entered)
			<-release
			return &chat.UnsignedPlayerCommand{
				SessionPlayerCommand: chat.SessionPlayerCommand{Command: "switched"},
			}
		})
	}()
	<-entered

	newBackend := &recordingConn{
		testMinecraftConn: &testMinecraftConn{},
		protocol:          version.Minecraft_1_21_5.Protocol,
	}
	newSC := &serverConnection{player: player, log: logr.Discard()}
	newSC.connection = newBackend
	oldSC.disconnect()
	player.setConnectedServer(newSC)

	close(release)
	<-done
	require.Eventually(t, func() bool {
		return len(newBackend.written()) == 1
	}, 3*time.Second, 10*time.Millisecond, "queued chat packet did not resolve the new backend")
	require.Empty(t, oldBackend.written(), "queued chat packet was written to the old backend")
}

// TestTeardownClosesChatQueueAndDropsQueuedWrites pins that player teardown
// closes the chat queue and that a blocked task released after teardown writes
// nothing to the old backend.
func TestTeardownClosesChatQueueAndDropsQueuedWrites(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	player := newDuplicateLoginTestPlayer(p, &recordingConn{
		testMinecraftConn: &testMinecraftConn{},
		protocol:          version.Minecraft_1_21_5.Protocol,
	}, "ChatTeardown", uuid.New())
	cq := newChatQueue(player)
	player.chatQueue = cq

	backend := &recordingConn{
		testMinecraftConn: &testMinecraftConn{},
		protocol:          version.Minecraft_1_21_5.Protocol,
	}
	sc := &serverConnection{player: player, log: logr.Discard()}
	sc.connection = backend
	player.setConnectedServer(sc)

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		cq.QueuePacketWithFunction(func(*ChatState) proto.Packet {
			close(entered)
			<-release
			return &chat.UnsignedPlayerCommand{
				SessionPlayerCommand: chat.SessionPlayerCommand{Command: "late"},
			}
		})
	}()
	<-entered

	player.teardown()
	close(release)
	<-done
	time.Sleep(50 * time.Millisecond)

	require.True(t, cq.closed.Load(), "teardown must close the player's chat queue")
	require.Empty(t, backend.written(), "queued chat packet was written after teardown")

	cq.QueuePacketWithFunction(func(*ChatState) proto.Packet {
		return &chat.UnsignedPlayerCommand{
			SessionPlayerCommand: chat.SessionPlayerCommand{Command: "closed"},
		}
	})
	time.Sleep(50 * time.Millisecond)
	require.Empty(t, backend.written(), "closed chat queue accepted a new packet")
}

// TestTeardownClearsBackendOwnershipFields pins that teardown leaves no stale
// serverConnection in connectionInFlight or CurrentServer.
func TestTeardownClearsBackendOwnershipFields(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	player := newDuplicateLoginTestPlayer(p, &recordingConn{
		testMinecraftConn: &testMinecraftConn{},
		protocol:          version.Minecraft_1_21_5.Protocol,
	}, "TeardownOwner", uuid.New())
	player.chatQueue = newChatQueue(player)

	connected := &serverConnection{player: player, log: logr.Discard()}
	connected.connection = &recordingConn{testMinecraftConn: &testMinecraftConn{}}
	inFlight := &serverConnection{player: player, log: logr.Discard()}
	inFlight.connection = &recordingConn{testMinecraftConn: &testMinecraftConn{}}
	player.mu.Lock()
	player.connectedServer_ = connected
	player.connInFlight = inFlight
	player.connInFlightStart = time.Now()
	player.mu.Unlock()

	player.teardown()

	require.Nil(t, player.CurrentServer(), "teardown left a stale CurrentServer")
	require.Nil(t, player.connectionInFlight(), "teardown left a stale connectionInFlight")
	player.mu.RLock()
	require.Nil(t, player.connectedServer_)
	require.Nil(t, player.connInFlight)
	require.True(t, player.connInFlightStart.IsZero())
	player.mu.RUnlock()
	require.True(t, player.chatQueue.closed.Load())
}

// TestConcurrentDisconnectSendsOneFarewell pins the single-owner CAS around
// the farewell write: a second Disconnect/DisconnectAll while the first is in
// WritePacket must not send a second disconnect packet.
func TestConcurrentDisconnectSendsOneFarewell(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	conn := newChunk5TestConn(state.Play, true)
	player := newChunk5Player(t, p, conn, "DoubleDisconnect", uuid.New())
	reason := &component.Translation{Key: "multiplayer.disconnect.generic"}

	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		player.Disconnect(reason)
	}()
	select {
	case <-conn.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first disconnect never entered WritePacket")
	}

	secondDone := make(chan struct{})
	go func() {
		defer close(secondDone)
		p.DisconnectAll(reason)
	}()
	time.Sleep(100 * time.Millisecond)
	close(conn.release)

	select {
	case <-firstDone:
	case <-time.After(5 * time.Second):
		t.Fatal("first disconnect did not return after release")
	}
	select {
	case <-secondDone:
	case <-time.After(5 * time.Second):
		t.Fatal("second disconnect did not return")
	}
	require.Equal(t, int32(1), conn.writes.Load(),
		"concurrent Disconnect and DisconnectAll both sent a farewell")
}

// TestDisconnectAllSeesConcurrentRegistration pins that DisconnectAll loops
// past its initial snapshot so a player registering while it waits is also
// disconnected before it returns.
func TestDisconnectAllSeesConcurrentRegistration(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	conn1 := newChunk5TestConn(state.Play, true)
	player1 := newChunk5Player(t, p, conn1, "FirstPlayer", uuid.New())
	reason := &component.Translation{Key: "multiplayer.disconnect.generic"}

	done := make(chan struct{})
	go func() {
		defer close(done)
		p.DisconnectAll(reason)
	}()
	select {
	case <-conn1.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("DisconnectAll never reached the first player's write")
	}

	conn2 := newChunk5TestConn(state.Play, false)
	player2 := newChunk5Player(t, p, conn2, "SecondPlayer", uuid.New())
	require.Equal(t, 2, p.PlayerCount())

	close(conn1.release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("DisconnectAll did not finish")
	}
	require.Equal(t, 0, p.PlayerCount(),
		"DisconnectAll returned while a concurrent registration remained")
	_ = player1
	_ = player2
}

// TestPanickingCommandCreatorDoesNotStrandChatQueue pins that a panicking
// command packet creator completes its future and the queue continues with the
// next command.
func TestPanickingCommandCreatorDoesNotStrandChatQueue(t *testing.T) {
	player, backend, h := newChatCmdFixture(version.Minecraft_1_21_5.Protocol, forwardEvent)
	_ = player

	h.queueCommandResult("boom", time.Now(), nil,
		func(*CommandExecuteEvent, *chat.LastSeenMessages) proto.Packet {
			panic("packet creator exploded")
		})
	h.queueCommandResult("next", time.Now(), nil,
		func(*CommandExecuteEvent, *chat.LastSeenMessages) proto.Packet {
			return &chat.UnsignedPlayerCommand{
				SessionPlayerCommand: chat.SessionPlayerCommand{Command: "next"},
			}
		})

	require.Eventually(t, func() bool {
		return len(backend.written()) == 1
	}, 3*time.Second, 10*time.Millisecond, "chat queue stalled after a panicking packet creator")
	cmd, ok := backend.written()[0].(*chat.UnsignedPlayerCommand)
	require.True(t, ok, "expected UnsignedPlayerCommand, got %T", backend.written()[0])
	require.Equal(t, "next", cmd.Command)
}
