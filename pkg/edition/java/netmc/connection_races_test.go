package netmc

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

	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/chat"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

// raceTestConn is a concurrency-safe net.Conn for connection race tests.
type raceTestConn struct {
	closeOnce sync.Once
	closed    chan struct{}
	writeErr  atomic.Pointer[error]
}

func newRaceTestConn() *raceTestConn {
	return &raceTestConn{closed: make(chan struct{})}
}

func (c *raceTestConn) Read([]byte) (int, error) {
	<-c.closed
	return 0, io.EOF
}

func (c *raceTestConn) Write(b []byte) (int, error) {
	if e := c.writeErr.Load(); e != nil {
		return 0, *e
	}
	return len(b), nil
}

func (c *raceTestConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

func (c *raceTestConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *raceTestConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *raceTestConn) SetDeadline(time.Time) error      { return nil }
func (c *raceTestConn) SetReadDeadline(time.Time) error  { return nil }
func (c *raceTestConn) SetWriteDeadline(time.Time) error { return nil }

func TestConcurrentProtocolStateAndPlayQueueAccessIsRaceFree(t *testing.T) {
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetProtocol(version.Minecraft_1_21_6.Protocol)
	conn.SetState(state.Config)

	pkt := &packet.HeaderAndFooter{
		Header: *chat.FromComponent(new(component.Text)),
		Footer: *chat.FromComponent(new(component.Text)),
	}

	const workers, iterations = 6, 150
	start := make(chan struct{})
	var wg sync.WaitGroup
	run := func(fn func(i int)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < iterations; i++ {
				fn(i)
			}
		}()
	}
	run(func(int) { _ = conn.Protocol() })
	run(func(i int) {
		if i%2 == 0 {
			conn.SetProtocol(version.Minecraft_1_20.Protocol)
		} else {
			conn.SetProtocol(version.Minecraft_1_21_6.Protocol)
		}
	})
	run(func(i int) {
		if i%2 == 0 {
			conn.SetState(state.Config)
		} else {
			conn.SetState(state.Play)
		}
	})
	run(func(int) { conn.EnablePlayPacketQueue() })
	run(func(int) { _ = conn.BufferPacket(pkt) })
	run(func(int) { _ = conn.BufferPacket(pkt) })

	close(start)
	wg.Wait()
}

type stateReadingSessionHandler struct {
	conn         MinecraftConn
	disconnected atomic.Int32
}

func (h *stateReadingSessionHandler) HandlePacket(*proto.PacketContext) {}
func (h *stateReadingSessionHandler) Activated()                        {}
func (h *stateReadingSessionHandler) Deactivated()                      {}
func (h *stateReadingSessionHandler) Disconnected() {
	h.disconnected.Add(1)
	// A session handler teardown may read connection state; this must not
	// deadlock with a state transition that is releasing the play packet queue.
	_ = h.conn.State()
	_ = h.conn.Protocol()
}

func TestPlayPacketQueueReleaseDoesNotHoldConnLockDuringSinks(t *testing.T) {
	base := newRaceTestConn()
	writeErr := errors.New("peer went away")
	base.writeErr.Store(&writeErr)
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		base, proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	handler := &stateReadingSessionHandler{conn: conn}
	conn.SetActiveSessionHandler(state.Handshake, handler)
	conn.SetProtocol(version.Minecraft_1_21_6.Protocol)
	conn.SetState(state.Config)

	// This packet is not registered in CONFIG, so it is queued and then
	// released when the outbound state switches to PLAY. The release write
	// fails, closing the connection and calling Disconnected while the
	// release sinks run.
	if err := conn.BufferPacket(&packet.HeaderAndFooter{
		Header: *chat.FromComponent(new(component.Text)),
		Footer: *chat.FromComponent(new(component.Text)),
	}); err != nil {
		t.Fatalf("buffer play packet in config state: %v", err)
	}

	done := make(chan struct{})
	go func() {
		conn.SetOutboundState(state.Play)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("SetOutboundState deadlocked: queue release sinks ran while holding c.mu")
	}
	if got := handler.disconnected.Load(); got != 1 {
		t.Fatalf("Disconnected called %d times, want 1 after the failed release write", got)
	}
}

func TestEnablePlayPacketQueueWaitsForLock(t *testing.T) {
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	t.Cleanup(func() { _ = conn.Close() })
	mc := conn.(*minecraftConn)

	mc.mu.Lock()
	done := make(chan struct{})
	go func() {
		conn.EnablePlayPacketQueue()
		close(done)
	}()
	select {
	case <-done:
		mc.mu.Unlock()
		t.Fatal("EnablePlayPacketQueue returned through the TryLock fallthrough while c.mu was held")
	case <-time.After(100 * time.Millisecond):
	}
	if mc.playPacketQueue != nil {
		mc.mu.Unlock()
		t.Fatal("EnablePlayPacketQueue mutated playPacketQueue while c.mu was held elsewhere")
	}
	mc.mu.Unlock()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("EnablePlayPacketQueue did not finish after c.mu was released")
	}
	if mc.playPacketQueue == nil {
		t.Fatal("EnablePlayPacketQueue did not activate the play packet queue")
	}
}

type reentrantActivatedHandler struct {
	conn      MinecraftConn
	activated atomic.Int32
}

func (h *reentrantActivatedHandler) HandlePacket(*proto.PacketContext) {}
func (h *reentrantActivatedHandler) Disconnected()                     {}
func (h *reentrantActivatedHandler) Deactivated()                      {}
func (h *reentrantActivatedHandler) Activated() {
	h.activated.Add(1)
	// Activated runs on the connection's goroutine and may call back into the
	// connection; it must not be called while sessionHandlerMu is held.
	_ = h.conn.ActiveSessionHandler()
}

func TestSwitchSessionHandlerDoesNotHoldLockDuringActivated(t *testing.T) {
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetActiveSessionHandler(state.Handshake, nopSessionHandler{})
	handler := &reentrantActivatedHandler{conn: conn}
	conn.AddSessionHandler(state.Play, handler)

	done := make(chan struct{})
	go func() {
		if !conn.SwitchSessionHandler(state.Play) {
			t.Errorf("SwitchSessionHandler returned false for registered PLAY handler")
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("SwitchSessionHandler deadlocked: Activated was called while sessionHandlerMu was held")
	}
	if got := handler.activated.Load(); got != 1 {
		t.Fatalf("Activated called %d times, want 1", got)
	}
}
