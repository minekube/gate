package proxy

import (
	"context"
	"slices"
	"sync"
	"time"

	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
)

// joinBudget is the context of a join that ends after the connection timeout.
// The timeout is meant for the backend, so it does not run while the player answers
// a question that the backend asked in its configuration, which happens at human
// speed. It starts anew with the answer, or when the backend goes on without one.
// Meanwhile the read timeouts of both connections still end a join whose backend or
// client is gone.
type joinBudget struct {
	context.Context // the parent

	timeout time.Duration
	done    chan struct{}

	mu            sync.Mutex
	packs         []*resourcepack.Info // requested by the backend, without a final answer
	codeOfConduct bool                 // shown by the backend and not accepted yet
	configured    bool                 // the backend has finished its configuration, so it waits for no answer
	started       time.Time            // when the timeout has begun to run, also after an answer
	deadline      time.Time            // zero while a question is open
	timer         *time.Timer
	err           error
}

func newJoinBudget(parent context.Context, timeout time.Duration) (*joinBudget, context.CancelFunc) {
	b := &joinBudget{Context: parent, timeout: timeout, done: make(chan struct{})}
	b.mu.Lock()
	b.timer = time.AfterFunc(timeout, b.expire)
	b.startLocked()
	b.mu.Unlock()
	stop := context.AfterFunc(parent, func() { b.end(parent.Err()) })
	return b, func() {
		stop()
		b.end(context.Canceled)
	}
}

func (b *joinBudget) startLocked() {
	b.started = time.Now()
	b.deadline = b.started.Add(b.timeout)
	b.timer.Reset(b.timeout)
}

// update changes the open questions, and stops or starts the timeout accordingly.
func (b *joinBudget) update(change func()) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.configured || b.err != nil {
		return
	}
	wasWaiting := b.waitingLocked()
	change()
	waiting := b.waitingLocked()
	switch {
	case waiting && !wasWaiting:
		b.deadline = time.Time{}
		b.timer.Stop()
	case wasWaiting && !waiting:
		b.startLocked()
	}
}

func (b *joinBudget) waitingLocked() bool { return len(b.packs) != 0 || b.codeOfConduct }

func (b *joinBudget) codeOfConductShown()    { b.update(func() { b.codeOfConduct = true }) }
func (b *joinBudget) codeOfConductAccepted() { b.update(func() { b.codeOfConduct = false }) }

// backendConfigured ends the time for questions: the backend has finished its
// configuration, whatever the player has not answered.
func (b *joinBudget) backendConfigured() {
	b.update(func() {
		b.packs = nil
		b.codeOfConduct = false
		b.configured = true
	})
}

// packQueued stops the timeout until the player has answered pack. Call it when pack is
// queued, and settlePacks after it, since the answer may already have arrived.
func (b *joinBudget) packQueued(pack *resourcepack.Info) {
	b.update(func() { b.packs = append(b.packs, pack) })
}

// settlePacks forgets the packs that are not outstanding anymore. A pack is queued
// only once, so one that has left the queue never returns. IsOutstanding can wait for a
// write to a connection, so it is not called under the lock of the budget.
func (b *joinBudget) settlePacks(packs resourcepack.Handler) {
	if b == nil {
		return
	}
	b.mu.Lock()
	open := slices.Clone(b.packs)
	b.mu.Unlock()
	for _, pack := range open {
		if !packs.IsOutstanding(pack) {
			b.update(func() {
				b.packs = slices.DeleteFunc(b.packs, func(it *resourcepack.Info) bool { return it == pack })
			})
		}
	}
}

// runningSince returns when the timeout has begun to run, and false while the
// player has a question to answer.
func (b *joinBudget) runningSince() (time.Time, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.started, !b.waitingLocked()
}

func (b *joinBudget) expire() {
	b.mu.Lock()
	defer b.mu.Unlock()
	// The timer may have fired just before it was stopped or started anew.
	if b.deadline.IsZero() || time.Now().Before(b.deadline) {
		return
	}
	b.endLocked(context.DeadlineExceeded)
}

func (b *joinBudget) end(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.endLocked(err)
}

func (b *joinBudget) endLocked(err error) {
	if b.err != nil {
		return
	}
	b.err = err
	b.timer.Stop()
	close(b.done)
}

func (b *joinBudget) Done() <-chan struct{} { return b.done }

func (b *joinBudget) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

func (b *joinBudget) Deadline() (time.Time, bool) {
	b.mu.Lock()
	deadline := b.deadline
	b.mu.Unlock()
	if parent, ok := b.Context.Deadline(); ok && (deadline.IsZero() || parent.Before(deadline)) {
		return parent, true
	}
	return deadline, !deadline.IsZero()
}

type joinBudgetKey struct{}

func (b *joinBudget) Value(key any) any {
	if key == (joinBudgetKey{}) {
		return b
	}
	return b.Context.Value(key)
}

// joinBudgetOf returns the budget that ctx is derived from. It is nil if the caller
// of the connection request brought a context of their own, whose deadline is theirs.
func joinBudgetOf(ctx context.Context) *joinBudget {
	b, _ := ctx.Value(joinBudgetKey{}).(*joinBudget)
	return b
}
