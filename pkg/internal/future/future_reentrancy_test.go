package future

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestThenAcceptCallbackReentrantCompleteDoesNotDeadlock(t *testing.T) {
	f := New[int]()
	done := make(chan struct{})
	f.ThenAccept(func(v int) {
		f.Complete(v + 1)
		f.ThenAccept(func(int) {})
		close(done)
	})
	go f.Complete(1)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ThenAccept callback deadlocked completing its own future")
	}
}

func TestThenAcceptOnCompletedFutureReentrantDoesNotDeadlock(t *testing.T) {
	f := New[int]()
	f.Complete(1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.ThenAccept(func(v int) {
			f.Complete(v + 1)
		})
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ThenAccept on a completed future deadlocked in its callback")
	}
}

func TestPanickingCallbackDoesNotStrandLaterCallbacks(t *testing.T) {
	f := New[int]()
	got := make(chan int, 1)
	f.ThenAccept(func(int) {
		panic("callback exploded")
	})
	f.ThenAccept(func(v int) {
		got <- v
	})

	require.NotPanics(t, func() {
		f.Complete(7)
	})
	select {
	case v := <-got:
		require.Equal(t, 7, v)
	case <-time.After(2 * time.Second):
		t.Fatal("later callback was stranded by an earlier panicking callback")
	}
}

func TestThenComposeCallbackPanicCompletesOutput(t *testing.T) {
	f := New[int]()
	out := ThenCompose(f, func(int) *Future[int] {
		panic("compose callback exploded")
	})
	got := make(chan int, 1)
	out.ThenAccept(func(v int) {
		got <- v
	})
	require.NotPanics(t, func() {
		f.Complete(1)
	})
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("ThenCompose output was never completed after callback panic")
	}
}
