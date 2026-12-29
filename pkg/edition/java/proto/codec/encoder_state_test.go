package codec

import (
	"bytes"
	"errors"
	"io"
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

	configReg := state.FromDirection(proto.ServerBound, state.Config, version.Minecraft_1_21_11.Protocol)
	configKeepAliveID, ok := configReg.PacketID(&packet.KeepAlive{})
	if !ok {
		t.Fatal("KeepAlive packet ID not found in Config registry")
	}

	var writtenCount int
	firstWriteDone := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		// Keep the first write in Config; subsequent writes race with state changes.
		<-firstWriteDone
		for range 200 {
			enc.SetState(state.Play)
			enc.SetState(state.Config)
		}
	}()
	go func() {
		defer wg.Done()
		for i := range 200 {
			_, written, err := enc.WritePacketInState(state.Config, &packet.KeepAlive{RandomID: int64(i)})
			if i == 0 {
				close(firstWriteDone)
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if written {
				writtenCount++
			}
		}
	}()
	wg.Wait()
	if writtenCount == 0 {
		t.Fatal("expected at least one successful Config write")
	}

	dec := NewDecoder(&buf, proto.ServerBound, logr.Discard())
	dec.SetProtocol(version.Minecraft_1_21_11.Protocol)
	dec.SetState(state.Config)

	decodedCount := 0
	for {
		pc, err := dec.Decode()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("failed to decode frame %d in Config state: %v", decodedCount, err)
		}
		if pc.PacketID != configKeepAliveID {
			t.Fatalf("frame %d encoded with packet ID %#x, expected Config KeepAlive ID %#x", decodedCount, pc.PacketID, configKeepAliveID)
		}
		if _, ok := pc.Packet.(*packet.KeepAlive); !ok {
			t.Fatalf("frame %d decoded as %T, expected *packet.KeepAlive", decodedCount, pc.Packet)
		}
		decodedCount++
	}
	if decodedCount != writtenCount {
		t.Fatalf("decoded %d frames, expected %d written frames", decodedCount, writtenCount)
	}
}
