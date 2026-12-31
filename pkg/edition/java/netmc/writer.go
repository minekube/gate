package netmc

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"go.minekube.com/gate/pkg/edition/java/proto/codec"
	"go.minekube.com/gate/pkg/gate/proto"
)

// ErrWriteBufferFull is returned when a connection has staged more than
// maxPendingBytes in its write buffer without any of it reaching the socket.
var ErrWriteBufferFull = errors.New("write buffer full: peer is not draining")

// maxPendingBytes bounds the bytes a connection may stage in memory while its
// socket is not draining. Coalesced writes deliberately do not block the
// caller on socket I/O (a transform toggle must stay reachable while a write
// is stalled), so without a bound a backpressured peer makes the staged buffer
// grow for as long as the backend keeps sending. 16 MiB covers large chunk
// bursts while keeping one stalled session from exhausting a proxy machine.
const maxPendingBytes = 16 << 20

// maxRetainedBuffer is the largest buffer a connection keeps between flushes.
const maxRetainedBuffer = 16 << 10

// Writer is a packet writer.
type Writer interface {
	// WritePacket writes a packet to the connection's write buffer.
	WritePacket(packet proto.Packet) (n int, err error)
	// Write encodes payload and writes it to the underlying writer.
	// The payload must not already be compressed nor encrypted and must
	// start with the packet's id VarInt and then the packet's data.
	Write(payload []byte) (n int, err error)
	// Flush flushes the connection's write buffer.
	Flush() (err error)

	StateChanger
	Direction() proto.Direction
}

// NewWriter returns a new packet writer.
func NewWriter(conn net.Conn, direction proto.Direction, writeTimeout time.Duration, compressionLevel int, log logr.Logger) Writer {
	w := &writer{
		log:              log.WithName("writer"),
		writeTimeout:     writeTimeout,
		compressionLevel: compressionLevel,
		c:                conn,
	}
	// Encoded frames are staged in memory under w.mu and only written to the
	// socket by drainLocked while w.flushMu is held. Transform toggles and
	// packet encoding therefore never wait for a blocked socket write.
	w.writeBuf = bufio.NewWriter(&w.pending)
	w.Encoder = codec.NewEncoder(w.writeBuf, direction, log.V(2))
	return w
}

type writer struct {
	log              logr.Logger
	writeTimeout     time.Duration
	compressionLevel int
	c                net.Conn // underlying connection
	// mu guards the encoder, writeBuf, pending and compressionLevel. It is
	// never held across socket I/O.
	mu       sync.Mutex
	writeBuf *bufio.Writer // sinks into pending, never directly to c
	pending  bytes.Buffer
	// flushMu serializes socket writes, deadline arming and the sticky write
	// error. It is independent of mu so an encryption/compression toggle can
	// install a new stream transform while an earlier Flush is stalled in
	// c.Write; bytes staged by the toggle are drained in order by the active
	// flusher or the next Flush.
	flushMu  sync.Mutex
	writeErr error
	deadline lazyDeadline
	// draining is the buffer the active flush writes from. It trades places
	// with pending, so a flush neither allocates nor copies.
	draining bytes.Buffer
	*codec.Encoder
}

// armWriteDeadline starts the write budget for the next socket write. A
// non-positive write timeout disables it: arming a deadline of "now" would fail
// every write instead of lifting the limit.
func (w *writer) armWriteDeadline() error {
	if w.writeTimeout <= 0 {
		return nil
	}
	if at, arm := w.deadline.next(w.writeTimeout); arm {
		return w.c.SetWriteDeadline(at)
	}
	return nil
}

func (w *writer) Flush() (err error) {
	w.flushMu.Lock()
	defer w.flushMu.Unlock()
	return w.drainLocked()
}

// drainLocked writes all staged frames to the socket while holding flushMu.
// It loops until pending is empty, so plaintext staged by an encryption toggle
// while an earlier chunk was blocked is written after that chunk and before any
// ciphertext encoded later.
// Caller must hold w.flushMu.
func (w *writer) drainLocked() error {
	if w.writeErr != nil {
		return w.writeErr
	}
	for {
		w.mu.Lock()
		if err := w.writeBuf.Flush(); err != nil {
			w.mu.Unlock()
			w.writeErr = err
			return err
		}
		if w.pending.Len() == 0 {
			w.mu.Unlock()
			return nil
		}
		w.pending, w.draining = w.draining, w.pending
		w.mu.Unlock()

		if err := w.armWriteDeadline(); err != nil {
			w.writeErr = err
			return err
		}
		err := writeFull(w.c, w.draining.Bytes())
		if w.draining.Cap() > maxRetainedBuffer {
			// Do not keep the memory of a rare large burst for the session.
			w.draining = bytes.Buffer{}
		} else {
			w.draining.Reset()
		}
		if err != nil {
			w.writeErr = err
			return err
		}
	}
}

func writeFull(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

// checkPendingLocked rejects writes that would stage more than maxPendingBytes.
// Caller must hold w.mu.
func (w *writer) checkPendingLocked() error {
	if w.pending.Len()+w.writeBuf.Buffered() > maxPendingBytes {
		return ErrWriteBufferFull
	}
	return nil
}

func (w *writer) Write(payload []byte) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err = w.Encoder.Write(payload)
	if err != nil {
		return n, err
	}
	return n, w.checkPendingLocked()
}

// WriteCompressed is Write for a payload whose received zlib stream is known.
func (w *writer) WriteCompressed(payload, compressed []byte) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err = w.Encoder.WriteCompressed(payload, compressed)
	if err != nil {
		return n, err
	}
	return n, w.checkPendingLocked()
}

func (w *writer) WritePacket(packet proto.Packet) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err = w.Encoder.WritePacket(packet)
	if err != nil {
		return n, err
	}
	return n, w.checkPendingLocked()
}

func (w *writer) SetCompressionThreshold(threshold int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Encoder.SetCompression(threshold, w.compressionLevel)
}

// EnableDirectionalEncryption enables encryption with an explicit key and IV
// (26.4+ sessions).
func (w *writer) EnableDirectionalEncryption(key, iv []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Encoder.SwapWriter(func() (io.Writer, error) {
		// Flush pending plaintext into the in-memory staging buffer before the
		// cipher is installed. No socket I/O happens here: the staged
		// plaintext precedes every future ciphertext frame in pending.
		if err := w.writeBuf.Flush(); err != nil {
			return nil, err
		}
		return codec.NewEncryptWriterIV(w.writeBuf, key, iv)
	})
}

func (w *writer) EnableEncryption(secret []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Encoder.SwapWriter(func() (io.Writer, error) {
		if err := w.writeBuf.Flush(); err != nil {
			return nil, err
		}
		return codec.NewEncryptWriter(w.writeBuf, secret)
	})
}
