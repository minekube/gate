package netmc

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
)

// A backend read loop forwards packets with WriteCoalesced, which only stages
// bytes in the connection writer and returns. When the player socket stops
// draining, those staged bytes must not grow without bound: one slow session
// must fail closed instead of taking the whole proxy guest into swap.
//
// The error is matched by its message on purpose: the base tree does not
// define the sentinel, so a reference to it here would turn the RED run into a
// compile error instead of a failing assertion. Production returns
// ErrWriteBufferFull with exactly this text.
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
	if err == nil {
		t.Fatal("WriteCoalesced accepted 64 MiB of staged writes while the socket was stalled, want the write buffer full error")
	}
	if !strings.Contains(err.Error(), "write buffer full") {
		t.Fatalf("WriteCoalesced error = %v, want the write buffer full error", err)
	}
}
