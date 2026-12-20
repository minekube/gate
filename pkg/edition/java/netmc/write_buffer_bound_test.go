package netmc

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
)

// A backend read loop forwards packets with WriteCoalesced, which only stages
// bytes in the connection writer and returns. When the player socket stops
// draining, those staged bytes must not grow without bound: one slow session
// must fail closed instead of taking the whole proxy guest into swap.
func TestWriteBufferGrowthIsBoundedWhenTheSocketStalls(t *testing.T) {
	conn := newStalledWriteConn()
	mc := newStalledPlayConn(t, conn)

	flushed := make(chan error, 1)
	go func() { flushed <- mc.WritePacket(&packet.KeepAlive{RandomID: 1}) }()
	select {
	case <-conn.firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the first write never reached the stalled socket")
	}

	payload := bytes.Repeat([]byte{0xAB}, 1<<20)
	var err error
	for range 64 {
		if err = mc.WriteCoalesced(payload); err != nil {
			break
		}
	}
	if !errors.Is(err, ErrWriteBufferFull) {
		t.Fatalf("WriteCoalesced error = %v after 64 MiB staged, want ErrWriteBufferFull", err)
	}
}
