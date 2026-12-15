package netmc

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/codec"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

// stalledWriteConn records every write in order and blocks the first socket
// write until release is called. It models a stalled peer while still making
// the wire bytes inspectable after the stall clears.
type stalledWriteConn struct {
	mu           sync.Mutex
	buf          bytes.Buffer
	calls        atomic.Int32
	firstOnce    sync.Once
	firstStarted chan struct{}
	releaseFirst chan struct{}
	releaseOnce  sync.Once
}

func newStalledWriteConn() *stalledWriteConn {
	return &stalledWriteConn{
		firstStarted: make(chan struct{}),
		releaseFirst: make(chan struct{}),
	}
}

func (c *stalledWriteConn) release() {
	c.releaseOnce.Do(func() { close(c.releaseFirst) })
}

func (c *stalledWriteConn) Write(p []byte) (int, error) {
	n := c.calls.Add(1)
	if n == 1 {
		c.firstOnce.Do(func() { close(c.firstStarted) })
		<-c.releaseFirst
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Write(p)
}

func (c *stalledWriteConn) Bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.buf.Bytes()...)
}

func (c *stalledWriteConn) Read([]byte) (int, error)        { return 0, io.EOF }
func (c *stalledWriteConn) Close() error                    { c.release(); return nil }
func (c *stalledWriteConn) LocalAddr() net.Addr             { return &net.TCPAddr{} }
func (c *stalledWriteConn) RemoteAddr() net.Addr            { return &net.TCPAddr{} }
func (c *stalledWriteConn) SetDeadline(time.Time) error     { return nil }
func (c *stalledWriteConn) SetReadDeadline(time.Time) error { return nil }
func (c *stalledWriteConn) SetWriteDeadline(time.Time) error {
	return nil
}

func newStalledPlayConn(t *testing.T, conn *stalledWriteConn) MinecraftConn {
	t.Helper()
	mc, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		conn, proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	t.Cleanup(func() {
		conn.release()
		_ = mc.Close()
	})
	mc.SetProtocol(version.Minecraft_1_21_6.Protocol)
	mc.SetState(state.Play)
	return mc
}

func bufferPayloadWithin(t *testing.T, mc MinecraftConn, payload []byte) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- mc.BufferPayload(payload) }()
	select {
	case err := <-done:
		return err
	case <-time.After(time.Second):
		t.Fatal("BufferPayload blocked behind a stalled socket write")
		return nil
	}
}

func TestCompressionToggleDoesNotWaitForBlockedSocketWrite(t *testing.T) {
	conn := newStalledWriteConn()
	mc := newStalledPlayConn(t, conn)

	writeErr := make(chan error, 1)
	go func() { writeErr <- mc.WritePacket(&packet.KeepAlive{RandomID: 1}) }()
	select {
	case <-conn.firstStarted:
	case <-time.After(2 * time.Second):
		conn.release()
		t.Fatal("WritePacket never reached the stalled socket write")
	}

	toggleErr := make(chan error, 1)
	go func() { toggleErr <- mc.SetCompressionThreshold(32) }()
	select {
	case err := <-toggleErr:
		require.NoError(t, err)
	case <-time.After(time.Second):
		conn.release()
		t.Fatal("SetCompressionThreshold blocked behind a stalled socket write")
	}

	conn.release()
	select {
	case err := <-writeErr:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("blocked WritePacket did not finish after release")
	}
}

func TestEncryptionToggleDoesNotWaitForBlockedSocketWriteAndPreservesOrder(t *testing.T) {
	secret := []byte("0123456789abcdef")
	plainA := []byte{0x2a, 0x01}
	plainB := []byte{0x2a, 0x02}
	cipherC := []byte{0x2a, 0x03}

	conn := newStalledWriteConn()
	mc := newStalledPlayConn(t, conn)

	firstErr := make(chan error, 1)
	go func() { firstErr <- mc.Write(plainA) }()
	select {
	case <-conn.firstStarted:
	case <-time.After(2 * time.Second):
		conn.release()
		t.Fatal("first Write never reached the stalled socket write")
	}

	require.NoError(t, bufferPayloadWithin(t, mc, plainB))

	toggleErr := make(chan error, 1)
	go func() { toggleErr <- mc.EnableEncryption(secret) }()
	select {
	case err := <-toggleErr:
		require.NoError(t, err)
	case <-time.After(time.Second):
		conn.release()
		t.Fatal("EnableEncryption blocked behind a stalled socket write")
	}

	// Encode the next packet under the new cipher while the earlier plaintext
	// write is still stalled. Both must reach the socket in order.
	require.NoError(t, bufferPayloadWithin(t, mc, cipherC))

	conn.release()
	select {
	case err := <-firstErr:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("blocked Write did not finish after release")
	}
	require.NoError(t, mc.Flush())

	wire := conn.Bytes()
	expectedA := frameForPayload(t, plainA)
	expectedB := frameForPayload(t, plainB)
	require.True(t, bytes.HasPrefix(wire, expectedA), "first plaintext frame must be intact")
	remainder := wire[len(expectedA):]
	require.True(t, bytes.HasPrefix(remainder, expectedB), "buffered plaintext must be flushed before ciphertext")
	ciphertext := remainder[len(expectedB):]

	decryptor, err := codec.NewDecryptReader(bytes.NewReader(ciphertext), secret)
	require.NoError(t, err)
	decrypted, err := io.ReadAll(decryptor)
	require.NoError(t, err)
	require.Equal(t, frameForPayload(t, cipherC), decrypted)
}
