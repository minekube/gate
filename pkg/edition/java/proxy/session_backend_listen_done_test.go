package proxy

import (
	"context"
	"sync"
	"testing"
	"time"
)

// listenDoneTestHandler is the Activated/Deactivated surface shared by the two
// backend session handlers that watch the switch request context.
type listenDoneTestHandler interface {
	Activated()
	Deactivated()
}

// listenDoneTestCases builds each backend handler with only the fields its
// Activated/Deactivated path touches. A zero serverConnection is safe to
// disconnect (it has no connection and returns immediately).
var listenDoneTestCases = []struct {
	name    string
	handler func(*connRequestCxt) listenDoneTestHandler
}{
	{
		name: "backendTransitionSessionHandler",
		handler: func(req *connRequestCxt) listenDoneTestHandler {
			return &backendTransitionSessionHandler{requestCtx: req, serverConn: &serverConnection{}}
		},
	},
	{
		name: "backendLoginSessionHandler",
		handler: func(req *connRequestCxt) listenDoneTestHandler {
			return &backendLoginSessionHandler{requestCtx: req, serverConn: &serverConnection{}}
		},
	},
}

func newListenDoneRequestCxt(ctx context.Context) (*connRequestCxt, chan *connResponse) {
	resp := make(chan *connResponse, 1)
	return &connRequestCxt{Context: ctx, response: resp}, resp
}

// TestBackendListenDoneLateActivatedAfterDeactivatedIsInert covers the server
// switch interleaving where the player's read loop replaces the handler and runs
// Deactivated before the goroutine that activated it reaches Activated. That late
// Activated must not arm a timeout watcher which would later fire an expired
// request context and disconnect the session that has already moved on.
func TestBackendListenDoneLateActivatedAfterDeactivatedIsInert(t *testing.T) {
	for _, tc := range listenDoneTestCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			req, resp := newListenDoneRequestCxt(ctx)
			h := tc.handler(req)

			h.Deactivated()
			h.Activated()
			cancel()

			select {
			case r := <-resp:
				t.Fatalf("late Activated armed a timeout watcher after Deactivated: %+v", r)
			case <-time.After(200 * time.Millisecond):
			}
		})
	}
}

// TestBackendListenDoneActiveActivationStillTimesOut guards the watcher itself:
// an activated handler whose request context expires must still resolve the
// request with the timeout error.
func TestBackendListenDoneActiveActivationStillTimesOut(t *testing.T) {
	for _, tc := range listenDoneTestCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			req, resp := newListenDoneRequestCxt(ctx)
			h := tc.handler(req)

			h.Activated()
			cancel()

			select {
			case r := <-resp:
				if r.error == nil {
					t.Fatalf("expected a timeout error, got %+v", r.connectionResult)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("activated handler did not time out after request context expired")
			}
		})
	}
}

// TestBackendListenDoneConcurrentActivateDeactivate runs the two lifecycle calls
// on separate goroutines with no ordering between them, as SetActiveSessionHandler
// and a concurrent server switch do. Run with -race: the old field assign/read
// was a data race and could close a channel before it was created.
func TestBackendListenDoneConcurrentActivateDeactivate(t *testing.T) {
	for _, tc := range listenDoneTestCases {
		t.Run(tc.name, func(t *testing.T) {
			const iterations = 200
			for i := 0; i < iterations; i++ {
				ctx, cancel := context.WithCancel(context.Background())
				req, resp := newListenDoneRequestCxt(ctx)
				h := tc.handler(req)

				start := make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					<-start
					h.Activated()
				}()
				go func() {
					defer wg.Done()
					<-start
					h.Deactivated()
				}()
				close(start)
				wg.Wait()

				// Deactivated is idempotent: a second call must not panic.
				h.Deactivated()
				cancel()

				select {
				case r := <-resp:
					t.Fatalf("iteration %d: spurious result after deactivation: %+v", i, r)
				default:
				}
			}
		})
	}
}
