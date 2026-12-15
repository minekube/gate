package netmc

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"

	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/gate/proto"
)

type reentrantCloseHandler struct {
	conn     MinecraftConn
	calls    atomic.Int32
	closeErr chan error
}

func (h *reentrantCloseHandler) HandlePacket(*proto.PacketContext) {}
func (h *reentrantCloseHandler) Activated()                        {}
func (h *reentrantCloseHandler) Deactivated()                      {}
func (h *reentrantCloseHandler) Disconnected() {
	h.calls.Add(1)
	h.closeErr <- h.conn.Close()
}

func TestCloseKnownReentrantCloseDoesNotDeadlock(t *testing.T) {
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	h := &reentrantCloseHandler{conn: conn, closeErr: make(chan error, 1)}
	conn.SetActiveSessionHandler(state.Handshake, h)

	done := make(chan error, 1)
	go func() { done <- conn.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("outer Close returned %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close deadlocked re-entering closeKnown from Disconnected")
	}
	select {
	case err := <-h.closeErr:
		if !errors.Is(err, ErrClosedConn) {
			t.Fatalf("reentrant Close = %v, want ErrClosedConn", err)
		}
	case <-time.After(time.Second):
		t.Fatal("reentrant Close did not return")
	}
	if got := h.calls.Load(); got != 1 {
		t.Fatalf("Disconnected calls = %d, want 1", got)
	}
}

type blockingDisconnectHandler struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (h *blockingDisconnectHandler) HandlePacket(*proto.PacketContext) {}
func (h *blockingDisconnectHandler) Activated()                        {}
func (h *blockingDisconnectHandler) Deactivated()                      {}
func (h *blockingDisconnectHandler) Disconnected() {
	h.calls.Add(1)
	close(h.entered)
	<-h.release
}

func TestConcurrentCloseReturnsErrClosedConnDuringTeardown(t *testing.T) {
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	h := &blockingDisconnectHandler{entered: make(chan struct{}), release: make(chan struct{})}
	conn.SetActiveSessionHandler(state.Handshake, h)
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(h.release) }) }
	t.Cleanup(release)

	first := make(chan error, 1)
	go func() { first <- conn.Close() }()
	select {
	case <-h.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Disconnected never started")
	}

	second := make(chan error, 1)
	go func() { second <- conn.Close() }()
	select {
	case err := <-second:
		if !errors.Is(err, ErrClosedConn) {
			t.Fatalf("concurrent Close = %v, want ErrClosedConn", err)
		}
	case <-time.After(time.Second):
		release()
		t.Fatal("concurrent Close blocked on teardown instead of returning ErrClosedConn")
	}

	release()
	select {
	case err := <-first:
		if err != nil {
			t.Fatalf("first Close returned %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first Close did not finish after teardown was released")
	}
	if got := h.calls.Load(); got != 1 {
		t.Fatalf("Disconnected calls = %d, want 1", got)
	}
}
