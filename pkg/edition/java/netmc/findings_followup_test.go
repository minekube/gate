package netmc

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"

	"go.minekube.com/common/minecraft/component"

	"go.minekube.com/gate/pkg/edition/java/proto/codec"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

// captureConn is a minimal net.Conn that records every byte written to it.
type captureConn struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (c *captureConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Write(p)
}

func (c *captureConn) Bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.buf.Bytes()...)
}

func (c *captureConn) Read([]byte) (int, error)    { return 0, io.EOF }
func (c *captureConn) Close() error                { return nil }
func (c *captureConn) LocalAddr() net.Addr         { return &net.TCPAddr{} }
func (c *captureConn) RemoteAddr() net.Addr        { return &net.TCPAddr{} }
func (c *captureConn) SetDeadline(time.Time) error { return nil }
func (c *captureConn) SetReadDeadline(time.Time) error {
	return nil
}
func (c *captureConn) SetWriteDeadline(time.Time) error { return nil }

func TestEnableEncryptionFlushesBufferedPlaintext(t *testing.T) {
	secret := []byte("0123456789abcdef")
	plain := []byte{0x2a, 0x01, 0x02, 0x03}
	post := []byte{0x2b, 0x04, 0x05, 0x06, 0x07}

	expectedPlain := frameForPayload(t, plain)
	expectedPost := frameForPayload(t, post)

	conn := &captureConn{}
	w := NewWriter(conn, proto.ServerBound, 0, -1, logr.Discard())

	_, err := w.Write(plain)
	require.NoError(t, err)
	require.Empty(t, conn.Bytes(), "small payload must still be buffered before encryption")

	require.NoError(t, w.EnableEncryption(secret))
	require.Equal(t, expectedPlain, conn.Bytes(),
		"bytes buffered before encryption must be flushed as plaintext before the cipher is installed")

	_, err = w.Write(post)
	require.NoError(t, err)
	require.NoError(t, w.Flush())

	wire := conn.Bytes()
	require.True(t, bytes.HasPrefix(wire, expectedPlain), "plaintext prefix must be intact")
	ciphertext := wire[len(expectedPlain):]

	decryptor, err := codec.NewDecryptReader(bytes.NewReader(ciphertext), secret)
	require.NoError(t, err)
	decrypted, err := io.ReadAll(decryptor)
	require.NoError(t, err)
	require.Equal(t, expectedPost, decrypted, "bytes written after encryption must decrypt cleanly")
}

func frameForPayload(t *testing.T, payload []byte) []byte {
	t.Helper()
	c := &captureConn{}
	w := NewWriter(c, proto.ServerBound, 0, -1, logr.Discard())
	_, err := w.Write(payload)
	require.NoError(t, err)
	require.NoError(t, w.Flush())
	return c.Bytes()
}

type bytesReadConn struct {
	r *bytes.Reader
}

func (c *bytesReadConn) Read(p []byte) (int, error)       { return c.r.Read(p) }
func (c *bytesReadConn) Write(p []byte) (int, error)      { return len(p), nil }
func (c *bytesReadConn) Close() error                     { return nil }
func (c *bytesReadConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *bytesReadConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *bytesReadConn) SetDeadline(time.Time) error      { return nil }
func (c *bytesReadConn) SetReadDeadline(time.Time) error  { return nil }
func (c *bytesReadConn) SetWriteDeadline(time.Time) error { return nil }

func TestEnableEncryptionRejectsBufferedReadPlaintext(t *testing.T) {
	secret := []byte("0123456789abcdef")
	cases := []struct {
		name string
		fn   func(*reader) error
	}{
		{
			name: "shared secret",
			fn:   func(r *reader) error { return r.EnableEncryption(secret) },
		},
		{
			name: "directional",
			fn:   func(r *reader) error { return r.EnableDirectionalEncryption(secret, secret) },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conn := &bytesReadConn{r: bytes.NewReader([]byte("plaintext-pending"))}
			rd := NewReader(conn, proto.ServerBound, time.Second, logr.Discard()).(*reader)
			_, err := rd.readBuf.Peek(4)
			require.NoError(t, err)
			require.Positive(t, rd.readBuf.Buffered())

			err = tc.fn(rd)
			require.Error(t, err)
			require.Contains(t, err.Error(), "buffered plaintext")
		})
	}
}

func TestCompressedFrameUsesCurrentWriterAfterEncryption(t *testing.T) {
	secret := []byte("0123456789abcdef")
	conn := &captureConn{}
	w := NewWriter(conn, proto.ServerBound, 0, -1, logr.Discard())

	require.NoError(t, w.SetCompressionThreshold(0))
	require.NoError(t, w.EnableEncryption(secret))

	payload := bytes.Repeat([]byte{'A'}, 128)
	_, err := w.Write(payload)
	require.NoError(t, err)
	require.NoError(t, w.Flush())

	decryptor, err := codec.NewDecryptReader(bytes.NewReader(conn.Bytes()), secret)
	require.NoError(t, err)
	frame, err := io.ReadAll(decryptor)
	require.NoError(t, err)

	br := bytes.NewReader(frame)
	frameLen, err := util.ReadVarInt(br)
	require.NoError(t, err)
	require.Positive(t, frameLen)
	body := make([]byte, frameLen)
	_, err = io.ReadFull(br, body)
	require.NoError(t, err)
	require.Zero(t, br.Len())

	brBody := bytes.NewReader(body)
	uncompressedLen, err := util.ReadVarInt(brBody)
	require.NoError(t, err)
	zr, err := zlib.NewReader(brBody)
	require.NoError(t, err)
	decompressed, err := io.ReadAll(zr)
	require.NoError(t, err)
	require.NoError(t, zr.Close())
	require.Equal(t, uncompressedLen, len(decompressed))
	require.Equal(t, payload, decompressed)
}

func TestInvalidCompressionLevelLeavesEncoderUncompressed(t *testing.T) {
	conn := &captureConn{}
	// A level zlib rejects: SetCompressionThreshold must fail without
	// enabling compression or leaving a nil/pinned zlib writer behind.
	w := NewWriter(conn, proto.ServerBound, 0, 999, logr.Discard())

	err := w.SetCompressionThreshold(0)
	require.Error(t, err)

	payload := []byte{0x11, 0x22, 0x33}
	_, err = w.Write(payload)
	require.NoError(t, err)
	require.NoError(t, w.Flush())

	br := bytes.NewReader(conn.Bytes())
	frameLen, err := util.ReadVarInt(br)
	require.NoError(t, err)
	require.Equal(t, len(payload), frameLen, "failed compression toggle must leave frames uncompressed")
	got := make([]byte, frameLen)
	_, err = io.ReadFull(br, got)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

// deadlineRaceConn blocks the first socket write, records deadlines, and
// enforces the recorded deadline from the third write onward. A 64KiB payload
// through a fresh bufio.Writer produces exactly two writes: the first fills the
// buffer, the second writes the remainder directly.
type deadlineRaceConn struct {
	mu           sync.Mutex
	deadline     time.Time
	calls        atomic.Int32
	setDeadlines atomic.Int32
	firstOnce    sync.Once
	firstStarted chan struct{}
	releaseFirst chan struct{}
}

func newDeadlineRaceConn() *deadlineRaceConn {
	return &deadlineRaceConn{
		firstStarted: make(chan struct{}),
		releaseFirst: make(chan struct{}),
	}
}

func (c *deadlineRaceConn) Write(p []byte) (int, error) {
	n := c.calls.Add(1)
	if n == 1 {
		c.firstOnce.Do(func() { close(c.firstStarted) })
		<-c.releaseFirst
		return len(p), nil
	}
	if n == 2 {
		return len(p), nil
	}
	c.mu.Lock()
	deadline := c.deadline
	c.mu.Unlock()
	if !deadline.IsZero() && time.Now().After(deadline) {
		return 0, os.ErrDeadlineExceeded
	}
	return len(p), nil
}

func (c *deadlineRaceConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.deadline = t
	c.mu.Unlock()
	c.setDeadlines.Add(1)
	return nil
}

func (c *deadlineRaceConn) Read([]byte) (int, error)        { return 0, io.EOF }
func (c *deadlineRaceConn) Close() error                    { return nil }
func (c *deadlineRaceConn) LocalAddr() net.Addr             { return &net.TCPAddr{} }
func (c *deadlineRaceConn) RemoteAddr() net.Addr            { return &net.TCPAddr{} }
func (c *deadlineRaceConn) SetDeadline(time.Time) error     { return nil }
func (c *deadlineRaceConn) SetReadDeadline(time.Time) error { return nil }

func TestConcurrentWriteDoesNotInheritExpiredDeadline(t *testing.T) {
	const writeTimeout = 50 * time.Millisecond
	conn := newDeadlineRaceConn()
	w := NewWriter(conn, proto.ServerBound, writeTimeout, -1, logr.Discard())
	payload := bytes.Repeat([]byte{'x'}, 64*1024)

	aErr := make(chan error, 1)
	go func() {
		_, err := w.Write(payload)
		aErr <- err
	}()
	select {
	case <-conn.firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first writer never reached the socket")
	}

	bErr := make(chan error, 1)
	go func() {
		_, err := w.Write(payload)
		bErr <- err
	}()

	// In the unfixed writer, B arms its deadline before waiting on the encoder
	// lock; wait past that budget while A is still stalled in the socket write.
	deadline := time.Now().Add(200 * time.Millisecond)
	for conn.setDeadlines.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)

	close(conn.releaseFirst)

	select {
	case err := <-aErr:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("first writer did not complete")
	}
	select {
	case err := <-bErr:
		require.NoError(t, err, "second writer inherited an expired deadline armed before it acquired the write lock")
	case <-time.After(5 * time.Second):
		t.Fatal("second writer did not complete")
	}
	require.GreaterOrEqual(t, conn.calls.Load(), int32(3))
}

var errFarewellWrite = errors.New("farewell write failed")

type failingWriteConn struct {
	captureConn
}

func (c *failingWriteConn) Write([]byte) (int, error) { return 0, errFarewellWrite }

func TestCloseWithBudgetSurfacesFarewellWriteError(t *testing.T) {
	conn := &failingWriteConn{}
	mc, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		conn, proto.ServerBound, time.Second, 0, -1, nil,
	)
	t.Cleanup(func() { _ = mc.Close() })
	mc.SetProtocol(version.Minecraft_1_21_9.Protocol)
	mc.Writer().SetState(state.Login)

	err := CloseWithBudget(mc, packet.NewDisconnect(
		&component.Text{Content: "kicked"}, version.Minecraft_1_21_9.Protocol, state.Login.State), time.Second)
	require.ErrorIs(t, err, errFarewellWrite)
	require.False(t, errors.Is(err, ErrClosedConn), "the close error must not mask the farewell write error")
	require.True(t, Closed(mc))
}

type blockingSetStateWriter struct {
	Writer
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *blockingSetStateWriter) SetState(s *state.Registry) {
	w.once.Do(func() { close(w.entered) })
	<-w.release
	w.Writer.SetState(s)
}

func testSetStateDoesNotHoldConnLock(t *testing.T, setState func(MinecraftConn)) {
	t.Helper()
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetProtocol(version.Minecraft_1_21_6.Protocol)

	mc := conn.(*minecraftConn)
	blocker := &blockingSetStateWriter{
		Writer:  mc.wr,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	mc.wr = blocker
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(blocker.release) }) }
	t.Cleanup(release)

	done := make(chan struct{})
	go func() {
		setState(conn)
		close(done)
	}()
	select {
	case <-blocker.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("state transition never reached the writer")
	}

	stateRead := make(chan *state.Registry, 1)
	go func() { stateRead <- conn.State() }()
	select {
	case <-stateRead:
	case <-time.After(200 * time.Millisecond):
		release()
		t.Fatal("conn.State() blocked while the writer's state update was in progress: c.mu is held across the encoder lock")
	}
	release()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("state transition did not complete")
	}
}

func TestSetStateDoesNotHoldConnLockAcrossEncoder(t *testing.T) {
	t.Run("SetState", func(t *testing.T) {
		testSetStateDoesNotHoldConnLock(t, func(c MinecraftConn) { c.SetState(state.Play) })
	})
	t.Run("SetOutboundState", func(t *testing.T) {
		testSetStateDoesNotHoldConnLock(t, func(c MinecraftConn) { c.SetOutboundState(state.Play) })
	})
}

func TestBufferPacketAfterCloseReturnsErrClosedConn(t *testing.T) {
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	conn.SetProtocol(version.Minecraft_1_21_6.Protocol)
	conn.SetState(state.Play)
	require.NoError(t, conn.Close())

	err := conn.BufferPacket(&packet.KeepAlive{RandomID: 1})
	require.ErrorIs(t, err, ErrClosedConn)
}

type blockingWritePacketWriter struct {
	Writer
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *blockingWritePacketWriter) WritePacket(p proto.Packet) (int, error) {
	w.once.Do(func() { close(w.entered) })
	<-w.release
	return w.Writer.WritePacket(p)
}

func TestBufferPacketDoesNotSucceedAfterTeardownStarts(t *testing.T) {
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	conn.SetProtocol(version.Minecraft_1_21_6.Protocol)
	conn.SetState(state.Play)
	mc := conn.(*minecraftConn)

	blocker := &blockingWritePacketWriter{
		Writer:  mc.wr,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	mc.wr = blocker
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(blocker.release) }) }
	t.Cleanup(func() {
		release()
		_ = conn.Close()
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- conn.BufferPacket(&packet.KeepAlive{RandomID: 2})
	}()
	select {
	case <-blocker.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("BufferPacket never reached the writer")
	}

	require.NoError(t, conn.Close())
	release()

	select {
	case err := <-errCh:
		require.ErrorIs(t, err, ErrClosedConn, "BufferPacket must not report success after teardown started")
	case <-time.After(2 * time.Second):
		t.Fatal("BufferPacket did not complete")
	}
}

type blockingWriteWriter struct {
	Writer
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *blockingWriteWriter) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.entered) })
	<-w.release
	return w.Writer.Write(p)
}

func newPlayConnForTeardownTest(t *testing.T) (*minecraftConn, MinecraftConn) {
	t.Helper()
	conn, _ := NewMinecraftConn(
		logr.NewContext(context.Background(), logr.Discard()),
		newRaceTestConn(), proto.ServerBound, time.Second, time.Second, -1, nil,
	)
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetProtocol(version.Minecraft_1_21_6.Protocol)
	conn.SetState(state.Play)
	return conn.(*minecraftConn), conn
}

func TestWritePacketDoesNotSucceedAfterTeardownStarts(t *testing.T) {
	mc, conn := newPlayConnForTeardownTest(t)
	blocker := &blockingWritePacketWriter{
		Writer:  mc.wr,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	mc.wr = blocker
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(blocker.release) }) }
	t.Cleanup(release)

	errCh := make(chan error, 1)
	go func() { errCh <- conn.WritePacket(&packet.KeepAlive{RandomID: 3}) }()
	select {
	case <-blocker.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePacket never reached the writer")
	}
	require.NoError(t, conn.Close())
	release()
	select {
	case err := <-errCh:
		require.ErrorIs(t, err, ErrClosedConn)
	case <-time.After(2 * time.Second):
		t.Fatal("WritePacket did not complete")
	}
}

func TestBufferPayloadDoesNotSucceedAfterTeardownStarts(t *testing.T) {
	mc, conn := newPlayConnForTeardownTest(t)
	blocker := &blockingWriteWriter{
		Writer:  mc.wr,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	mc.wr = blocker
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(blocker.release) }) }
	t.Cleanup(release)

	errCh := make(chan error, 1)
	go func() { errCh <- conn.BufferPayload([]byte{0x01, 0x02}) }()
	select {
	case <-blocker.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("BufferPayload never reached the writer")
	}
	require.NoError(t, conn.Close())
	release()
	select {
	case err := <-errCh:
		require.ErrorIs(t, err, ErrClosedConn)
	case <-time.After(2 * time.Second):
		t.Fatal("BufferPayload did not complete")
	}
}

func TestFlushAfterCloseReturnsErrClosedConn(t *testing.T) {
	_, conn := newPlayConnForTeardownTest(t)
	require.NoError(t, conn.Close())
	require.ErrorIs(t, conn.Flush(), ErrClosedConn)
}
