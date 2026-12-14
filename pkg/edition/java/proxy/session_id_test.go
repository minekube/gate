package proxy

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/util/uuid"
)

func TestProxySessionIDSharedUntilProxyEmpties(t *testing.T) {
	p := &Proxy{
		playerIDs: map[uuid.UUID]*connectedPlayer{},
	}

	first := p.sessionID()
	require.Equal(t, first, p.sessionID())

	playerID := uuid.New()
	p.playerIDs[playerID] = nil
	p.resetSessionIDIfEmpty()
	require.Equal(t, first, p.sessionID())

	delete(p.playerIDs, playerID)
	p.resetSessionIDIfEmpty()
	require.NotEqual(t, first, p.sessionID())
}

// TestProxySessionIDConcurrentWithReset runs the shared session id accessors
// concurrently; both are guarded by muP now, so -race must stay quiet and no
// caller can observe a zero id.
func TestProxySessionIDConcurrentWithReset(t *testing.T) {
	p := &Proxy{
		playerIDs: map[uuid.UUID]*connectedPlayer{},
	}

	const goroutines = 4
	const iterations = 200
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				if id := p.sessionID(); id == uuid.Nil {
					t.Errorf("sessionID returned nil UUID")
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < iterations; j++ {
			p.resetSessionIDIfEmpty()
		}
	}()
	wg.Wait()
}
