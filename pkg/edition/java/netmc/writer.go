package netmc

import (
	"bufio"
	"io"
	"net"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"go.minekube.com/gate/pkg/edition/java/proto/codec"
	"go.minekube.com/gate/pkg/gate/proto"
)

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
	writeBuf := bufio.NewWriter(conn)
	return &writer{
		log:              log.WithName("writer"),
		writeTimeout:     writeTimeout,
		compressionLevel: compressionLevel,
		c:                conn,
		writeBuf:         writeBuf,
		Encoder:          codec.NewEncoder(writeBuf, direction, log.V(2)),
	}
}

type writer struct {
	log              logr.Logger
	writeTimeout     time.Duration
	compressionLevel int
	c                net.Conn // underlying connection
	writeBuf         *bufio.Writer
	// mu serializes deadline arming with the encoder operation it budgets.
	// Arming before taking this lock lets a second writer overwrite or inherit
	// an expired deadline while the first is stalled inside the encoder.
	mu sync.Mutex
	*codec.Encoder
}

// armWriteDeadline starts the write budget for the next socket write. A
// non-positive write timeout disables it: arming a deadline of "now" would fail
// every write instead of lifting the limit.
func (w *writer) armWriteDeadline() error {
	if w.writeTimeout <= 0 {
		return nil
	}
	return w.c.SetWriteDeadline(time.Now().Add(w.writeTimeout))
}

func (w *writer) Flush() (err error) {
	// Serialize deadline arming with the encoder operation it budgets: a
	// second writer must not arm a deadline while the first still holds the
	// encoder lock, or it enters the lock with an already-expired budget.
	w.mu.Lock()
	defer w.mu.Unlock()
	// Handle err in case the connection is
	// already closed and can't write to.
	if err = w.armWriteDeadline(); err != nil {
		return err
	}
	// Must flush in sync with encoder, or we may get an
	// io.ErrShortWrite when flushing while encoder is already writing.
	return w.Encoder.Sync(w.writeBuf.Flush)
}

// Write and WritePacket arm the write budget themselves, not only Flush: a
// payload that does not fit the write buffer is encoded straight to the socket,
// so without this the budget armed by the last flush (possibly long ago) would
// already be in the past and a healthy peer would be closed on it.
func (w *writer) Write(payload []byte) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err = w.armWriteDeadline(); err != nil {
		return 0, err
	}
	return w.Encoder.Write(payload)
}

func (w *writer) WritePacket(packet proto.Packet) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err = w.armWriteDeadline(); err != nil {
		return 0, err
	}
	return w.Encoder.WritePacket(packet)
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
		// Flush pending plaintext before the cipher is installed so those
		// bytes are not passed through the cipher (or left as a plaintext
		// prefix on a stream the peer decrypts from byte 0).
		if err := w.armWriteDeadline(); err != nil {
			return nil, err
		}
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
		if err := w.armWriteDeadline(); err != nil {
			return nil, err
		}
		if err := w.writeBuf.Flush(); err != nil {
			return nil, err
		}
		return codec.NewEncryptWriter(w.writeBuf, secret)
	})
}
