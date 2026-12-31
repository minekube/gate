package proxy

import (
	"context"
	"sync"
	"time"
)

// playerQuestion is something a joining player has to answer before the backend goes on.
type playerQuestion uint8

const (
	resourcePackQuestion playerQuestion = 1 << iota
	codeOfConductQuestion
)

// joinBudget is the context of a join that ends after the connection timeout.
// The timeout is meant for the backend, so it does not run while the player
// answers a question of the backend, which happens at human speed. It starts anew
// with the answer. Meanwhile the read timeouts of both connections still end a join
// whose backend or client is gone.
type joinBudget struct {
	context.Context // the parent

	timeout time.Duration
	done    chan struct{}

	mu       sync.Mutex
	open     playerQuestion // the questions without an answer
	started  time.Time      // when the timeout has begun to run, also after an answer
	deadline time.Time      // zero while a question is open
	timer    *time.Timer
	err      error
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

// ask stops the timeout until the question is answered.
func (b *joinBudget) ask(question playerQuestion) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open |= question
	b.deadline = time.Time{}
	b.timer.Stop()
}

// answered starts the timeout anew if this was the last open question.
func (b *joinBudget) answered(question playerQuestion) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.open&question == 0 {
		return
	}
	b.open &^= question
	if b.open == 0 && b.err == nil {
		b.startLocked()
	}
}

// runningSince returns when the timeout has begun to run, and false while the
// player has a question to answer.
func (b *joinBudget) runningSince() (time.Time, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.started, b.open == 0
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
