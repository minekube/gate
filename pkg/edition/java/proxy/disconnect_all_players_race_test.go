package proxy

import (
	"fmt"
	"sync"
	"testing"

	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/util/uuid"
)

// TestDisconnectAllAndPlayersRaceWithUnregister pins that DisconnectAll and
// Players work on a stable snapshot of the player registry instead of ranging
// over the live map after releasing muP.
//
// Both used to alias p.playerIDs under RLock and iterate the map after
// unlocking, while unregisterConnection deletes from the same map under the
// write lock. Under -race this is a data race, and Go can abort the process
// with "concurrent map iteration and map write".
func TestDisconnectAllAndPlayersRaceWithUnregister(t *testing.T) {
	p := newDuplicateLoginTestProxy()

	const players = 8
	ids := make([]uuid.UUID, 0, players)
	byID := make(map[uuid.UUID]*connectedPlayer, players)
	for i := 0; i < players; i++ {
		id := uuid.New()
		conn := newDuplicateLoginTestConn(state.Play)
		// Closed connection: Active() is false, so Disconnect is a no-op and
		// this test exercises only the registry iteration.
		_ = conn.Close()
		pl := newDuplicateLoginTestPlayer(p, conn, fmt.Sprintf("Player%d", i), id)
		ids = append(ids, id)
		byID[id] = pl
		p.playerIDs[id] = pl
	}

	const iterations = 300
	var wg sync.WaitGroup
	start := make(chan struct{})

	// Player registry writer: unregisters and re-registers a player, the way
	// a disconnect teardown racing a reconnect does.
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		id := ids[0]
		pl := byID[id]
		for i := 0; i < iterations; i++ {
			p.unregisterConnection(pl)
			p.muP.Lock()
			p.playerIDs[id] = pl
			p.muP.Unlock()
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < iterations; i++ {
			p.DisconnectAll(nil)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < iterations; i++ {
			if got := len(p.Players()); got == 0 {
				t.Errorf("Players returned no players while %d were registered", players)
				return
			}
		}
	}()

	close(start)
	wg.Wait()
}
