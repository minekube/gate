package queue

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

func TestPlayPacketQueueConcurrentQueueAndRelease(t *testing.T) {
	q := NewPlayPacketQueue(version.Minecraft_1_21_11.Protocol, proto.ClientBound)

	const (
		producers       = 4
		perProducer     = 200
		releaseWorkers  = 2
		releasesPerLoop = 200
	)
	var (
		queued   atomic.Int64
		released atomic.Int64
		wg       sync.WaitGroup
	)
	start := make(chan struct{})
	sink := func(proto.Packet) error {
		released.Add(1)
		return nil
	}
	flush := func() error { return nil }

	for range producers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for range perProducer {
				ok, err := q.Queue(&dummyPlayPacket{})
				if err != nil {
					t.Errorf("Queue: %v", err)
					return
				}
				if ok {
					queued.Add(1)
				}
			}
		}()
	}
	for range releaseWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for range releasesPerLoop {
				if err := q.ReleaseQueue(sink, flush); err != nil {
					t.Errorf("ReleaseQueue: %v", err)
					return
				}
			}
		}()
	}

	close(start)
	wg.Wait()

	// Drain packets queued after a release worker's final pass.
	for {
		before := released.Load()
		require.NoError(t, q.ReleaseQueue(sink, flush))
		if released.Load() == before {
			break
		}
	}
	require.Equal(t, queued.Load(), released.Load(),
		"every queued packet must be released exactly once")
}
