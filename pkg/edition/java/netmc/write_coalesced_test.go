package netmc

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/gate/proto"
)

// writeCountingConn counts the writes that reach the socket. Each one is a
// syscall and, with Go's TCP_NODELAY default, at least one TCP segment, which
// is what a forwarding proxy pays for in kernel CPU.
type writeCountingConn struct {
	net.Conn
	mu     sync.Mutex
	writes int
}

// Write counts writes that reached the peer; a write to the closed socket
// fails and is not counted.
func (c *writeCountingConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	if err == nil {
		c.mu.Lock()
		c.writes++
		c.mu.Unlock()
	}
	return n, err
}

func (c *writeCountingConn) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writes
}

// newCoalescingTestConn returns a play-state client connection whose socket
// writes are counted, plus a reader that collects everything that reaches the
// peer.
func newCoalescingTestConn(t *testing.T) (MinecraftConn, *writeCountingConn, func(n int) []byte) {
	t.Helper()
	peer, proxySide := net.Pipe()
	counting := &writeCountingConn{Conn: proxySide}
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		counting, proto.ServerBound, // a client connection: writes are clientbound
		30*time.Second, 10*time.Second, -1, nil,
	)
	conn.SetActiveSessionHandler(state.Play, nopSessionHandler{})
	t.Cleanup(func() {
		_ = conn.Close()
		_ = peer.Close()
	})

	var (
		mu       sync.Mutex
		received bytes.Buffer
	)
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, err := peer.Read(buf)
			mu.Lock()
			received.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	awaitBytes := func(n int) []byte {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			mu.Lock()
			if received.Len() >= n {
				out := append([]byte(nil), received.Bytes()...)
				mu.Unlock()
				return out
			}
			mu.Unlock()
			if time.Now().After(deadline) {
				t.Fatalf("peer received %d bytes, want %d: a coalesced write was never flushed", received.Len(), n)
			}
			time.Sleep(time.Millisecond)
		}
	}
	return conn, counting, awaitBytes
}

// framed is what the encoder puts on the wire for an uncompressed payload
// shorter than 128 bytes: a one-byte length prefix and the payload.
func framed(payloads ...[]byte) []byte {
	var out []byte
	for _, p := range payloads {
		out = append(out, byte(len(p)))
		out = append(out, p...)
	}
	return out
}

// TestWriteCoalescedBatchesABurstIntoOneSocketWrite is the CPU fix: a backend
// tick arrives as dozens of small packets, and Write flushed each one on its
// own, so every forwarded packet cost a syscall and a TCP segment. A burst of
// coalesced writes must leave as a single socket write, in order.
func TestWriteCoalescedBatchesABurstIntoOneSocketWrite(t *testing.T) {
	conn, counting, awaitBytes := newCoalescingTestConn(t)

	var payloads [][]byte
	for i := range 50 {
		payloads = append(payloads, []byte{0x40, byte(i), 0xAA, 0xBB})
	}
	for _, p := range payloads {
		if err := conn.WriteCoalesced(p); err != nil {
			t.Fatalf("WriteCoalesced: %v", err)
		}
	}

	want := framed(payloads...)
	if got := awaitBytes(len(want)); !bytes.Equal(got, want) {
		t.Fatalf("peer received %x, want %x", got, want)
	}
	// One write is expected; a scheduler pause longer than the window in the
	// middle of the burst may split it, so only "far fewer than one per
	// packet" is asserted to keep the test deterministic under load.
	if got := counting.count(); got > 5 {
		t.Fatalf("a burst of 50 coalesced packets took %d socket writes, want about 1", got)
	}
}

// TestWriteFlushesEveryPacket is the control for the test above: the
// immediate path keeps its one-write-per-packet behavior, which is what the
// burst used to cost before forwarding switched to WriteCoalesced.
func TestWriteFlushesEveryPacket(t *testing.T) {
	conn, counting, awaitBytes := newCoalescingTestConn(t)

	var payloads [][]byte
	for i := range 50 {
		payloads = append(payloads, []byte{0x40, byte(i), 0xAA, 0xBB})
	}
	for _, p := range payloads {
		if err := conn.Write(p); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	awaitBytes(len(framed(payloads...)))
	if got := counting.count(); got != len(payloads) {
		t.Fatalf("immediate writes took %d socket writes, want %d", got, len(payloads))
	}
}

// TestWriteCoalescedLoneWriteIsFlushedWithinTheWindow guards against stranding:
// a coalesced write that no later write follows must still reach the peer on
// its own, within a bound a player cannot notice.
func TestWriteCoalescedLoneWriteIsFlushedWithinTheWindow(t *testing.T) {
	conn, _, awaitBytes := newCoalescingTestConn(t)

	start := time.Now()
	if err := conn.WriteCoalesced([]byte{0x40, 0x01}); err != nil {
		t.Fatalf("WriteCoalesced: %v", err)
	}
	awaitBytes(len(framed([]byte{0x40, 0x01})))
	if elapsed := time.Since(start); elapsed > 250*time.Millisecond {
		t.Fatalf("a lone coalesced write took %v to reach the peer", elapsed)
	}

	// The window re-arms after it fired: a second lone write is flushed too.
	if err := conn.WriteCoalesced([]byte{0x40, 0x02}); err != nil {
		t.Fatalf("WriteCoalesced: %v", err)
	}
	awaitBytes(len(framed([]byte{0x40, 0x01}, []byte{0x40, 0x02})))
}

// TestImmediateWriteFlushesPendingCoalescedWritesInOrder: a packet Gate writes
// itself (keep-alive, disconnect, ...) must not overtake forwarded packets that
// are still waiting for the window, and it carries them out with it.
func TestImmediateWriteFlushesPendingCoalescedWritesInOrder(t *testing.T) {
	conn, counting, awaitBytes := newCoalescingTestConn(t)

	first := []byte{0x40, 0x01}
	second := []byte{0x40, 0x02}
	if err := conn.WriteCoalesced(first); err != nil {
		t.Fatalf("WriteCoalesced: %v", err)
	}
	if err := conn.WriteCoalesced(second); err != nil {
		t.Fatalf("WriteCoalesced: %v", err)
	}
	if err := conn.WritePacket(&packet.KeepAlive{RandomID: 7}); err != nil {
		t.Fatalf("WritePacket: %v", err)
	}

	got := awaitBytes(len(framed(first, second)) + 1)
	if !bytes.HasPrefix(got, framed(first, second)) {
		t.Fatalf("the immediate packet overtook the coalesced ones: got %x", got)
	}
	if n := counting.count(); n > 2 {
		t.Fatalf("the immediate write and the pending coalesced packets took %d socket writes, want at most 2", n)
	}
}

// TestWriteCoalescedAfterCloseFails keeps the closed-connection contract of
// the other write methods.
func TestWriteCoalescedAfterCloseFails(t *testing.T) {
	conn, counting, _ := newCoalescingTestConn(t)
	_ = conn.Close()
	if err := conn.WriteCoalesced([]byte{0x40}); err == nil {
		t.Fatal("WriteCoalesced on a closed connection must fail")
	}
	time.Sleep(3 * coalescedFlushDelay)
	if n := counting.count(); n != 0 {
		t.Fatalf("a closed connection was written to %d times", n)
	}
}

// TestWriteCoalescedPendingAtCloseIsNotWrittenAfterClose: a connection closed
// while a coalesced flush is pending must not be written by the timer, and its
// teardown runs exactly once.
func TestWriteCoalescedPendingAtCloseIsNotWrittenAfterClose(t *testing.T) {
	conn, counting, _ := newCoalescingTestConn(t)
	var disconnected atomic.Int32
	conn.SetActiveSessionHandler(state.Play, countingDisconnectHandler{n: &disconnected})

	if err := conn.WriteCoalesced([]byte{0x40, 0x01}); err != nil {
		t.Fatalf("WriteCoalesced: %v", err)
	}
	_ = conn.Close()
	// Under load the window may fire before Close; only writes after the
	// close are a bug.
	atClose := counting.count()
	time.Sleep(3 * coalescedFlushDelay)

	if n := counting.count() - atClose; n != 0 {
		t.Fatalf("the pending flush delivered %d writes after the close", n)
	}
	if n := disconnected.Load(); n != 1 {
		t.Fatalf("Disconnected ran %d times, want 1", n)
	}
}

// TestWriteCoalescedStalledPeerHitsTheWriteDeadline: the timer's flush to a
// peer that stopped reading is bounded by the same write budget as an
// immediate write, and closes the connection as a write-deadline close.
func TestWriteCoalescedStalledPeerHitsTheWriteDeadline(t *testing.T) {
	peer, proxySide := net.Pipe() // nobody reads from peer
	defer peer.Close()
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		proxySide, proto.ServerBound,
		30*time.Second, 50*time.Millisecond, -1, nil,
	)
	conn.SetActiveSessionHandler(state.Play, nopSessionHandler{})

	if err := conn.WriteCoalesced([]byte{0x40, 0x01}); err != nil {
		t.Fatalf("WriteCoalesced: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !Closed(conn) {
		if time.Now().After(deadline) {
			t.Fatal("a coalesced flush to a stalled peer never closed the connection")
		}
		time.Sleep(time.Millisecond)
	}
	if kind, _, ok := DeadlineClose(conn); !ok || kind != DeadlineWrite {
		t.Fatalf("close kind = %v (recorded %v), want %v", kind, ok, DeadlineWrite)
	}
}

type countingDisconnectHandler struct {
	nopSessionHandler
	n *atomic.Int32
}

func (h countingDisconnectHandler) Disconnected() { h.n.Add(1) }

var _ io.Writer = (*writeCountingConn)(nil)
