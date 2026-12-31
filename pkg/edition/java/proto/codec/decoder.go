package codec

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"

	"github.com/go-logr/logr"

	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/errs"
)

// Decoder is a synchronized packet decoder
// for the Minecraft Java edition.
type Decoder struct {
	log       logr.Logger
	hexDump   bool // for debugging
	direction proto.Direction

	mu                   sync.Mutex // Protects following fields and locked while reading a packet.
	rd                   io.Reader  // The underlying reader.
	compression          bool
	compressionThreshold int
	zrd                  io.ReadCloser

	// registry and state use atomic pointers so SetState/SetProtocol can be
	// called without holding mu. This allows changing the decoder state while
	// another goroutine is blocked in Decode (waiting for network I/O).
	registry atomic.Pointer[state.ProtocolRegistry]
	state    atomic.Pointer[state.Registry]
	// registryMu serializes state/protocol registry updates so SetState and
	// SetProtocol cannot interleave and lose one another's change. Decode only
	// reads the atomic pointers and never takes registryMu.
	registryMu sync.Mutex
}

var _ proto.PacketDecoder = (*Decoder)(nil)

// PacketDecodeError reports that a frame carried a packet this protocol's
// registry knows, but whose payload could not be decoded into it. Unlike a frame
// that is not a packet at all, the failing packet is identified here, which is
// what lets a caller name it (reader.logCloseErr does, for backend connections).
//
// The decoder still returns it wrapped in an errs.SilentError: the default log
// must stay quiet for untrusted peers, and naming the packet is the caller's
// decision, not the decoder's. Unwrap keeps the underlying cause (and the
// io.EOF/io.ErrUnexpectedEOF classification) reachable with errors.Is/errors.As.
type PacketDecodeError struct {
	// Packet is the zero-valued packet instance the decoder tried to fill.
	Packet    proto.Packet
	PacketID  proto.PacketID
	Protocol  proto.Protocol
	Direction proto.Direction
	// Read and Unread are the payload byte counts the decoder consumed and left
	// unread, mirroring the message below.
	Read   int
	Unread int
	Err    error
}

func (e *PacketDecodeError) Error() string {
	return fmt.Sprintf("error decoding packet (type: %T, id: %s, protocol: %s, direction: %s, read: %d, unread: %d): %v",
		e.Packet, e.PacketID, e.Protocol, e.Direction, e.Read, e.Unread, e.Err)
}

func (e *PacketDecodeError) Unwrap() error { return e.Err }

func NewDecoder(r io.Reader, direction proto.Direction, log logr.Logger) *Decoder {
	d := &Decoder{
		rd:        &fullReader{r}, // using the fullReader is essential here!
		direction: direction,
		log:       log.WithName("decoder"),
		hexDump:   os.Getenv("HEXDUMP") == "true",
	}
	d.state.Store(state.Handshake)
	d.registry.Store(state.FromDirection(direction, state.Handshake, version.MinimumVersion.Protocol))
	return d
}

type fullReader struct{ io.Reader }

func (fr *fullReader) Read(p []byte) (int, error) { return io.ReadFull(fr.Reader, p) }

// SetState changes the decoder's protocol state (e.g., Login → Play).
// This is safe to call while Decode is blocked on network I/O in another
// goroutine — the new state takes effect on the next packet decode.
func (d *Decoder) SetState(newState *state.Registry) {
	d.registryMu.Lock()
	d.state.Store(newState)
	protocol := d.registry.Load().Protocol
	d.registry.Store(state.FromDirection(d.direction, newState, protocol))
	d.registryMu.Unlock()
}

// SetProtocol changes the decoder's protocol version.
// Safe to call concurrently with Decode.
func (d *Decoder) SetProtocol(protocol proto.Protocol) {
	d.registryMu.Lock()
	currentState := d.state.Load()
	d.registry.Store(state.FromDirection(d.direction, currentState, protocol))
	d.registryMu.Unlock()
}

func (d *Decoder) SetReader(rd io.Reader) {
	d.mu.Lock()
	d.rd = &fullReader{rd} // Wrap with fullReader to ensure complete reads
	d.mu.Unlock()
}

func (d *Decoder) SetCompressionThreshold(threshold int) {
	d.mu.Lock()
	d.compressionThreshold = threshold
	d.compression = threshold >= 0
	d.mu.Unlock()
}

// Decode reads the next packet from the underlying reader.
// It blocks other calls to Decode until return.
func (d *Decoder) Decode() (ctx *proto.PacketContext, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.readPacket()
}

func (d *Decoder) readPacket() (ctx *proto.PacketContext, err error) {
	if d.log.Enabled() { // check enabled for performance reason
		defer func() {
			if ctx != nil && ctx.KnownPacket() {
				d.log.Info("decoded packet", "context", ctx.String())
				if d.hexDump {
					fmt.Println(hex.Dump(ctx.Payload))
				}
			}
		}()
	}

	var retries int
retry:
	payload, compressed, n, err := d.readPayload()
	if err != nil {
		return nil, &errs.SilentError{Err: err}
	}
	if len(payload) == 0 {
		if retries > 10 {
			return nil, errors.New("got too many empty packets")
		}
		retries++
		// Got an empty packet, skipping it
		goto retry
	}
	ctx, err = d.decodePayload(payload)
	if err != nil {
		// Special case: ErrDecoderLeftBytes should still return the ctx
		// This allows callers to decide whether to ignore this error
		if errors.Is(err, proto.ErrDecoderLeftBytes) {
			ctx.BytesRead = n
			return ctx, err
		}
		return nil, err
	}
	ctx.BytesRead = n
	ctx.Compressed = compressed
	return ctx, nil
}

// can eventually receive an empty payload which packet should be skipped
func (d *Decoder) readPayload() (payload, compressed []byte, n int, err error) {
	payload, n, err = readVarIntFrame(d.rd)
	if err != nil {
		return nil, nil, n, fmt.Errorf("error reading packet frame: %w", err)
	}
	if len(payload) == 0 {
		return
	}
	if d.compression { // Decoder expects compressed payload
		// buf contains: claimedUncompressedSize + (compressed packet id & data)
		buf := bytes.NewBuffer(payload)
		// n stays the size of the whole frame, which is what was read from the connection.
		claimedUncompressedSize, _, err := util.ReadVarIntReturnN(buf)
		if err != nil {
			return nil, nil, n, fmt.Errorf("error reading claimed uncompressed size varint: %w", err)
		}
		if claimedUncompressedSize <= 0 {
			if actualUncompressedSize := buf.Len(); actualUncompressedSize > d.compressionThreshold {
				return nil, nil, n, fmt.Errorf("actual uncompressed size %d is greater than threshold %d",
					actualUncompressedSize, d.compressionThreshold)
			}
			// This message is not compressed
			return buf.Bytes(), nil, n, nil
		}
		stream := buf.Bytes()
		decompressed, intact, err := d.decompress(claimedUncompressedSize, buf)
		if err == nil && intact {
			compressed = stream
		}
		return decompressed, compressed, n, err
	}
	return payload, nil, n, nil
}

// FrameTooLargeError is returned when a peer announces a packet frame longer
// than MaximumFrameLength. It carries the announced length so callers can decide
// how loudly to report it: an oversized frame from an untrusted client is noise,
// while one from a backend server is operator-actionable.
type FrameTooLargeError struct {
	Length int // the frame length the peer announced
	Max    int // the maximum length Gate accepts
}

func (e *FrameTooLargeError) Error() string {
	return fmt.Sprintf("received invalid packet length %d (maximum is %d)", e.Length, e.Max)
}

func readVarIntFrame(rd io.Reader) (payload []byte, n int, err error) {
	length, n, err := util.ReadVarIntReturnN(rd)
	if err != nil {
		return nil, n, fmt.Errorf("error reading varint: %w", err)
	}
	if length == 0 {
		return // function caller should skip over empty packet
	}
	if length < 0 || length > MaximumFrameLength {
		return nil, n, &FrameTooLargeError{Length: length, Max: MaximumFrameLength}
	}

	payload = make([]byte, length)
	m, err := io.ReadFull(rd, payload)
	if err != nil {
		// io.ReadFull may return useful bytes together with EOF. Preserve them
		// for packet-limit and raw-byte accounting just as we do on success.
		return nil, n + m, fmt.Errorf("error reading payload: %w", err)
	}
	return payload, n + m, nil
}

// intact reports whether the zlib stream ends right after the claimed size, with
// a valid checksum and no bytes behind it.
func (d *Decoder) decompress(claimedUncompressedSize int, rd *bytes.Buffer) (decompressed []byte, intact bool, err error) {
	if claimedUncompressedSize < d.compressionThreshold {
		return nil, false, errs.NewSilentErr("uncompressed size %d is less than set threshold %d",
			claimedUncompressedSize, d.compressionThreshold)
	}
	// Serverbound (client->proxy) data is untrusted, so cap it tighter than
	// clientbound (backend->proxy) data.
	maxSize := UncompressedCap
	if d.direction == proto.ServerBound {
		maxSize = ServerboundUncompressedCap
	}
	if claimedUncompressedSize > maxSize {
		return nil, false, errs.NewSilentErr("uncompressed size %d exceeds hard threshold of %d",
			claimedUncompressedSize, maxSize)
	}

	if d.zrd == nil {
		d.zrd, err = zlib.NewReader(rd)
		if err != nil {
			return nil, false, err
		}
	} else {
		// Reuse already allocated zlib reader
		if err = d.zrd.(zlib.Resetter).Reset(rd, nil); err != nil {
			return nil, false, fmt.Errorf("error reseting zlib reader: %w", err)
		}
	}

	// decompress payload
	decompressed = make([]byte, claimedUncompressedSize)
	var read, n int
	for read < len(decompressed) && err == nil {
		n, err = d.zrd.Read(decompressed[read:])
		read += n
	}
	if read < len(decompressed) {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, false, fmt.Errorf("error decompressing payload: %w", err)
	}
	ended := err == io.EOF
	if err = d.zrd.Close(); err != nil {
		return decompressed, false, err
	}

	// The end of the stream may still have to be read. If anything is wrong with
	// it, the packet stays valid and only its stream is not reused.
	if !ended {
		var extra [1]byte
		n, err = d.zrd.Read(extra[:])
		ended = n == 0 && err == io.EOF
	}
	intact = ended && rd.Len() == 0
	return decompressed, intact, nil
}

// DecodePayload takes p as the packet's payload that contains the packet id + data
// and returns a PacketContext that is the result of the decoding or returns an error.
//
// As a special case, decide whether you want to ignore the error ErrDecoderLeftBytes,
// that is returned when the payload's data had more bytes than the decoder has read,
// or drop the packet.
func (d *Decoder) decodePayload(p []byte) (ctx *proto.PacketContext, err error) {
	registry := d.registry.Load()
	ctx = &proto.PacketContext{
		Direction: d.direction,
		Protocol:  registry.Protocol,
		Payload:   p,
	}
	payload := bytes.NewReader(p)

	// Read packet id.
	packetID, err := util.ReadVarInt(payload)
	if err != nil {
		return nil, err
	}
	ctx.PacketID = proto.PacketID(packetID)
	// Now the payload reader should only have left the packet's actual data.

	// Try find and create packet from the id.
	ctx.Packet = registry.CreatePacket(ctx.PacketID)
	if ctx.Packet == nil {
		// Packet id is unknown in this registry,
		// the payload is probably being forwarded as is.
		return
	}

	// Packet is known, decode data into it.
	err = util.RecoverFunc(func() error {
		return ctx.Packet.Decode(ctx, payload)
	})
	if err != nil {
		if errors.Is(err, io.EOF) {
			// payload was too short or packet decoder has a bug
			err = errors.Join(err, io.ErrUnexpectedEOF)
		}
		return ctx, errs.WrapSilent(&PacketDecodeError{
			Packet:    ctx.Packet,
			PacketID:  ctx.PacketID,
			Protocol:  ctx.Protocol,
			Direction: ctx.Direction,
			Read:      len(ctx.Payload) - payload.Len(),
			Unread:    payload.Len(),
			Err:       err,
		})
	}

	// Payload buffer should now be empty.
	if payload.Len() != 0 {
		// packet decoder did not read all the packet's data!
		d.log.Info("packet decoder did not read all of packet's data",
			"ctx", ctx,
			"decodedBytes", len(ctx.Payload),
			"unreadBytes", payload.Len())
		return ctx, proto.ErrDecoderLeftBytes
	}

	// Packet decoder has read exactly all data from the payload.
	return
}
