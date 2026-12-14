package codec

import (
	"bytes"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

// SetState and SetProtocol each read-modify-write the registry pair. A
// concurrent pair must not lose the other update: after both complete, the
// registry must carry both the new state and the new protocol.
func TestDecoderConcurrentSetStateAndSetProtocolDoNotLoseUpdates(t *testing.T) {
	d := NewDecoder(bytes.NewReader(nil), proto.ServerBound, logr.Discard())
	for i := 0; i < 200; i++ {
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			d.SetState(state.Config)
		}()
		go func() {
			defer wg.Done()
			<-start
			d.SetProtocol(version.Minecraft_1_21_6.Protocol)
		}()
		close(start)
		wg.Wait()

		require.Equal(t, state.Config, d.state.Load())
		require.Equal(t, version.Minecraft_1_21_6.Protocol, d.registry.Load().Protocol)
	}
}
