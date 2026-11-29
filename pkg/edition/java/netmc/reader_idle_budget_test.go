package netmc

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"

	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/gate/proto"
)

// budgetConn records the idle budget every read installs and fails each read
// immediately, so a ReadPacket returns without blocking and the budget it armed
// can be inspected one read at a time.
type budgetConn struct {
	mu      sync.Mutex
	budgets []time.Duration
}

func (c *budgetConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *budgetConn) Write(p []byte) (int, error)      { return len(p), nil }
func (c *budgetConn) Close() error                     { return nil }
func (c *budgetConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *budgetConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *budgetConn) SetDeadline(time.Time) error      { return nil }
func (c *budgetConn) SetWriteDeadline(time.Time) error { return nil }

func (c *budgetConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.budgets = append(c.budgets, time.Until(t))
	c.mu.Unlock()
	return nil
}

// last returns the budget installed by the most recent read.
func (c *budgetConn) last(t *testing.T) time.Duration {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.budgets) == 0 {
		t.Fatal("the reader installed no read deadline")
	}
	return c.budgets[len(c.budgets)-1]
}

// assertBudget pins the installed deadline to want. Deadlines are wall-clock
// instants, so the comparison allows for the microseconds spent arming it.
func assertBudget(t *testing.T, what string, got, want time.Duration) {
	t.Helper()
	const slack = 100 * time.Millisecond
	if got < want-slack || got > want+slack {
		t.Fatalf("%s: installed read deadline %s, want %s", what, got, want)
	}
}

// TestReaderIdleBudgetFollowsConnectionState pins which budget each protocol
// state arms.
//
// readTimeout is the "the peer went silent" budget and is only evidence of a
// dead peer in states with a liveness contract (PLAY's keep-alives). The
// CONFIGURATION state is progressed by the player - Paper's Code of Conduct
// screen, a resource-pack download, a config dialog - and both legs are
// legitimately silent while a human decides, so it arms configReadTimeout
// instead. That state is where a CoC join used to be reaped (Velocity#1731 is
// the same still-open failure upstream).
func TestReaderIdleBudgetFollowsConnectionState(t *testing.T) {
	const readTimeout = 2 * time.Second
	const configReadTimeout = 30 * time.Second

	base := &budgetConn{}
	r := NewReader(base, proto.ServerBound, readTimeout, configReadTimeout, logr.Discard())

	for _, tc := range []struct {
		name string
		st   *state.Registry
		want time.Duration
	}{
		{name: "handshake", st: state.Handshake, want: readTimeout},
		{name: "login", st: state.Login, want: readTimeout},
		{name: "play", st: state.Play, want: readTimeout},
		{name: "config", st: state.Config, want: configReadTimeout},
		{name: "play again after configuration", st: state.Play, want: readTimeout},
	} {
		r.SetState(tc.st)
		// The read fails on the fake's EOF; the deadline is installed first,
		// which is the behaviour under test.
		if _, err := r.ReadPacket(); err == nil {
			t.Fatalf("%s: expected the fake connection's read to fail", tc.name)
		}
		if got := r.ArmedReadTimeout(); got != tc.want {
			t.Fatalf("%s: ArmedReadTimeout() = %s, want %s", tc.name, got, tc.want)
		}
		assertBudget(t, tc.name, base.last(t), tc.want)
	}
}

// TestReaderConfigurationStateFallsBackToReadTimeout pins the documented way to
// keep the pre-fix behaviour: a non-positive configReadTimeout means the
// configuration state is armed with readTimeout too.
func TestReaderConfigurationStateFallsBackToReadTimeout(t *testing.T) {
	const readTimeout = 2 * time.Second

	for _, configReadTimeout := range []time.Duration{0, -time.Second} {
		base := &budgetConn{}
		r := NewReader(base, proto.ServerBound, readTimeout, configReadTimeout, logr.Discard())
		r.SetState(state.Config)
		if _, err := r.ReadPacket(); err == nil {
			t.Fatal("expected the fake connection's read to fail")
		}
		if got := r.ArmedReadTimeout(); got != readTimeout {
			t.Fatalf("configReadTimeout=%s: ArmedReadTimeout() = %s, want readTimeout %s",
				configReadTimeout, got, readTimeout)
		}
	}
}

// TestSilentPeerReapingByState is the liveness half of the split: the budget
// for the state a connection is in is still enforced against a peer that really
// did go quiet, so relaxing the configuration state cannot turn into "never
// reaped".
//
// The budgets are deliberately far apart, so each arm can only pass when the
// right one was armed: a silent PLAY peer must be closed by readTimeout even
// though a much larger configuration budget is configured, and a silent CONFIG
// peer must be closed by the configuration budget even when it is the small one.
func TestSilentPeerReapingByState(t *testing.T) {
	const readTimeout = 80 * time.Millisecond
	const configReadTimeout = 10 * time.Second

	for _, tc := range []struct {
		name   string
		st     *state.Registry
		read   time.Duration
		config time.Duration
		want   time.Duration
	}{
		{name: "play uses readTimeout", st: state.Play, read: readTimeout, config: configReadTimeout, want: readTimeout},
		{name: "config uses configReadTimeout", st: state.Config, read: configReadTimeout, config: readTimeout, want: readTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			peer, proxySide := net.Pipe() // the peer never sends a byte
			defer peer.Close()
			defer proxySide.Close()

			conn, readLoop := NewMinecraftConn(
				context.Background(), proxySide, proto.ClientBound,
				tc.read, tc.config, 30*time.Second, -1, nil,
			)
			conn.SetActiveSessionHandler(tc.st, nopSessionHandler{})
			go readLoop()

			deadline := time.Now().Add(3 * time.Second)
			for !Closed(conn) && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			if !Closed(conn) {
				t.Fatalf("a silent peer in %s was not closed: no budget was enforced", tc.st)
			}
			kind, budget, ok := DeadlineClose(conn)
			if !ok {
				t.Fatalf("the connection in %s was closed without naming a deadline", tc.st)
			}
			if kind != DeadlineRead {
				t.Fatalf("closed on %q, want the read deadline", kind)
			}
			assertBudget(t, "recorded budget", budget, tc.want)
		})
	}
}
