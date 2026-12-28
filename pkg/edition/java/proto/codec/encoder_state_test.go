package codec

import (
	"bytes"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

func TestEncoderWritePacketInState(t *testing.T) {
	var buf bytes.Buffer
	enc := NewEncoder(&buf, proto.ServerBound, logr.Discard())
	enc.SetProtocol(version.Minecraft_1_21_11.Protocol)
	enc.SetState(state.Config)

	n, written, err := enc.WritePacketInState(state.Config, &packet.KeepAlive{RandomID: 42})
	if err != nil {
		t.Fatalf("unexpected error writing in matching state: %v", err)
	}
	if !written || n == 0 || buf.Len() == 0 {
		t.Fatalf("expected packet written in Config state, got written=%v n=%d len=%d", written, n, buf.Len())
	}

	buf.Reset()
	enc.SetState(state.Play)
	n, written, err = enc.WritePacketInState(state.Config, &packet.KeepAlive{RandomID: 42})
	if err != nil {
		t.Fatalf("unexpected error when state changed: %v", err)
	}
	if written || n != 0 || buf.Len() != 0 {
		t.Fatalf("expected packet dropped after state changed to Play, got written=%v n=%d len=%d", written, n, buf.Len())
	}
}

func TestEncoderWritePacketInStateConcurrentSetState(t *testing.T) {
	var buf bytes.Buffer
	enc := NewEncoder(&buf, proto.ServerBound, logr.Discard())
	enc.SetProtocol(version.Minecraft_1_21_11.Protocol)
	enc.SetState(state.Config)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 200 {
			enc.SetState(state.Play)
			enc.SetState(state.Config)
		}
	}()
	go func() {
		defer wg.Done()
		for i := range 200 {
			if _, _, err := enc.WritePacketInState(state.Config, &packet.KeepAlive{RandomID: int64(i)}); err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
		}
	}()
	wg.Wait()
}
