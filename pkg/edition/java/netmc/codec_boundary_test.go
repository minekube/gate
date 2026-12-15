package netmc

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

type gatedTransformWriter struct {
	Writer
	entered     chan struct{}
	release     chan struct{}
	enteredOnce sync.Once
}

func (w *gatedTransformWriter) gate() {
	w.enteredOnce.Do(func() { close(w.entered) })
	<-w.release
}

func (w *gatedTransformWriter) SetCompressionThreshold(threshold int) error {
	w.gate()
	return w.Writer.SetCompressionThreshold(threshold)
}

func (w *gatedTransformWriter) EnableEncryption(secret []byte) error {
	w.gate()
	return w.Writer.EnableEncryption(secret)
}

func newCodecBoundaryTestConn(t *testing.T) (MinecraftConn, *minecraftConn) {
	t.Helper()
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetProtocol(version.Minecraft_1_21_6.Protocol)
	conn.SetState(state.Play)
	return conn, conn.(*minecraftConn)
}

func TestCompressionToggleQuiescesInFlightWrites(t *testing.T) {
	conn, mc := newCodecBoundaryTestConn(t)
	gate := &gatedTransformWriter{
		Writer:  mc.wr,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	mc.wr = gate

	toggleErr := make(chan error, 1)
	go func() { toggleErr <- conn.SetCompressionThreshold(64) }()
	<-gate.entered

	writeErr := make(chan error, 1)
	go func() { writeErr <- conn.WritePacket(&packet.KeepAlive{RandomID: 7}) }()
	select {
	case err := <-writeErr:
		close(gate.release)
		t.Fatalf("WritePacket slipped between decoder and encoder compression update (err=%v)", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(gate.release)
	select {
	case err := <-toggleErr:
		if err != nil {
			t.Fatalf("SetCompressionThreshold: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SetCompressionThreshold did not complete")
	}
	select {
	case err := <-writeErr:
		if err != nil {
			t.Fatalf("WritePacket: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WritePacket did not complete after compression toggle")
	}
}

func TestEncryptionToggleQuiescesInFlightWrites(t *testing.T) {
	conn, mc := newCodecBoundaryTestConn(t)
	gate := &gatedTransformWriter{
		Writer:  mc.wr,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	mc.wr = gate
	secret := []byte("0123456789abcdef")

	go func() { _ = conn.EnableEncryption(secret) }()
	<-gate.entered

	writeErr := make(chan error, 1)
	go func() { writeErr <- conn.WritePacket(&packet.KeepAlive{RandomID: 9}) }()
	select {
	case err := <-writeErr:
		close(gate.release)
		t.Fatalf("WritePacket slipped between decoder and encoder encryption update (err=%v)", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(gate.release)
	select {
	case err := <-writeErr:
		if err != nil {
			t.Fatalf("WritePacket: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WritePacket did not complete after encryption toggle")
	}
}

type gatedTransformReader struct {
	Reader
	entered     chan struct{}
	release     chan struct{}
	enteredOnce sync.Once
	readCalled  atomic.Bool
}

func (r *gatedTransformReader) SetCompressionThreshold(threshold int) error {
	r.enteredOnce.Do(func() { close(r.entered) })
	<-r.release
	return r.Reader.SetCompressionThreshold(threshold)
}

func (r *gatedTransformReader) ReadPacket() (*proto.PacketContext, error) {
	r.readCalled.Store(true)
	return nil, io.EOF
}

func TestCompressionToggleQuiescesReadLoop(t *testing.T) {
	conn, mc := newCodecBoundaryTestConn(t)
	gate := &gatedTransformReader{
		Reader:  mc.rd,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	mc.rd = gate

	toggleErr := make(chan error, 1)
	go func() { toggleErr <- conn.SetCompressionThreshold(64) }()
	<-gate.entered

	go mc.startReadLoop()
	time.Sleep(100 * time.Millisecond)
	if gate.readCalled.Load() {
		close(gate.release)
		t.Fatal("read loop entered the decoder while compression toggle was only half applied")
	}

	close(gate.release)
	select {
	case err := <-toggleErr:
		if err != nil {
			t.Fatalf("SetCompressionThreshold: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SetCompressionThreshold did not complete")
	}
	deadline := time.Now().Add(2 * time.Second)
	for !gate.readCalled.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !gate.readCalled.Load() {
		t.Fatal("read loop did not resume after compression toggle")
	}
}

func TestConcurrentCompressionAndEncryptionTogglesWithTraffic(t *testing.T) {
	conn, _ := newCodecBoundaryTestConn(t)
	secret := []byte("0123456789abcdef")

	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 100; i++ {
				_ = conn.BufferPacket(&packet.KeepAlive{RandomID: int64(i)})
				_ = conn.Flush()
				_ = conn.BufferPayload([]byte{0x20, byte(i)})
			}
		}()
	}
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 100; i++ {
			if i%2 == 0 {
				_ = conn.SetCompressionThreshold(32)
			} else {
				_ = conn.SetCompressionThreshold(-1)
			}
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 50; i++ {
			_ = conn.EnableEncryption(secret)
		}
	}()
	close(start)
	wg.Wait()
}
