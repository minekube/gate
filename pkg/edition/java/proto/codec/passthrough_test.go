package codec

import (
	"bytes"
	"compress/zlib"
	"io"
	"math/rand"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/gate/proto"
)

func frame(t *testing.T, claimed int, body []byte) []byte {
	t.Helper()
	var inner, out bytes.Buffer
	require.NoError(t, util.WriteVarInt(&inner, claimed))
	inner.Write(body)
	require.NoError(t, util.WriteVarInt(&out, inner.Len()))
	out.Write(inner.Bytes())
	return out.Bytes()
}

func deflate(t *testing.T, b []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	// Not the level of Gate, so that compressing again gives other bytes.
	z, err := zlib.NewWriterLevel(&out, zlib.BestSpeed)
	require.NoError(t, err)
	_, err = z.Write(b)
	require.NoError(t, err)
	require.NoError(t, z.Close())
	return out.Bytes()
}

func decodeOne(t *testing.T, wire []byte, threshold int) *proto.PacketContext {
	t.Helper()
	d := NewDecoder(bytes.NewReader(wire), proto.ClientBound, logr.Discard())
	d.SetCompressionThreshold(threshold)
	pc, err := d.Decode()
	require.NoError(t, err)
	return pc
}

// An unchanged compressed packet leaves byte for byte as it came, and a peer
// decodes the same payload from it.
func TestForwardedCompressedPacketIsNotDeflatedAgain(t *testing.T) {
	payload := append([]byte{0x7e}, bytes.Repeat([]byte("chunk"), 4000)...)
	rand.New(rand.NewSource(1)).Read(payload[1:5000])
	wire := frame(t, len(payload), deflate(t, payload))
	pc := decodeOne(t, wire, 256)
	require.Equal(t, payload, pc.Payload)
	require.NotNil(t, pc.Compressed)

	var out bytes.Buffer
	e := NewEncoder(&out, proto.ClientBound, logr.Discard())
	require.NoError(t, e.SetCompression(256, -1))
	n, err := e.WriteCompressed(pc.Payload, pc.Compressed)
	require.NoError(t, err)
	require.Equal(t, out.Len(), n)
	require.Equal(t, wire, out.Bytes())
	var again bytes.Buffer
	e.SetWriter(&again)
	_, err = e.Write(pc.Payload)
	require.NoError(t, err)
	require.NotEqual(t, wire, again.Bytes(), "the fixture cannot tell forwarding from compressing again")
	require.Equal(t, payload, decodeOne(t, out.Bytes(), 256).Payload)
}

// A stream is only reused if the receiver may get it: not below its threshold,
// not without compression, not with a chosen level, and not when the stream itself is odd.
func TestForwardedCompressedPacketFallsBack(t *testing.T) {
	payload := append([]byte{0x7e}, bytes.Repeat([]byte{7}, 400)...)
	good := decodeOne(t, frame(t, len(payload), deflate(t, payload)), 256)
	for name, set := range map[string]struct{ threshold, level int }{
		"higher threshold": {1024, -1}, "no compression": {-1, -1}, "chosen level": {256, 1},
	} {
		t.Run(name, func(t *testing.T) {
			var a, b bytes.Buffer
			ea, eb := NewEncoder(&a, proto.ClientBound, logr.Discard()), NewEncoder(&b, proto.ClientBound, logr.Discard())
			require.NoError(t, ea.SetCompression(set.threshold, set.level))
			require.NoError(t, eb.SetCompression(set.threshold, set.level))
			_, err := ea.WriteCompressed(good.Payload, good.Compressed)
			require.NoError(t, err)
			_, err = eb.Write(good.Payload)
			require.NoError(t, err)
			require.Equal(t, b.Bytes(), a.Bytes())
		})
	}

	stream := deflate(t, payload)
	var unfinished bytes.Buffer // complete payload, but no last block and checksum
	z := zlib.NewWriter(&unfinished)
	_, err := z.Write(payload)
	require.NoError(t, err)
	require.NoError(t, z.Flush())
	for name, wire := range map[string][]byte{
		"longer than claimed": frame(t, len(payload)-1, stream),
		"unfinished stream":   frame(t, len(payload), unfinished.Bytes()),
		"bytes behind stream": frame(t, len(payload), append(bytes.Clone(stream), 1, 2, 3)),
	} {
		t.Run(name, func(t *testing.T) {
			pc := decodeOne(t, wire, 256)
			require.Equal(t, payload[:len(pc.Payload)], pc.Payload)
			require.Nil(t, pc.Compressed)
		})
	}
}

// Looking for the end of the stream must not change which packets are accepted:
// it is the same as with one full read and Close.
func TestLookingForTheStreamEndAcceptsTheSamePackets(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	accepted, rejected, reused := 0, 0, 0
	for range 600 {
		payload := make([]byte, 1+rng.Intn(6_000))
		rng.Read(payload[:rng.Intn(len(payload))])
		var out bytes.Buffer
		z := zlib.NewWriter(&out)
		_, err := z.Write(payload)
		require.NoError(t, err)
		if rng.Intn(4) == 0 {
			require.NoError(t, z.Flush())
		} else {
			require.NoError(t, z.Close())
		}
		stream := out.Bytes()
		switch rng.Intn(4) {
		case 0: // damaged, often in the checksum
			stream[len(stream)-1-rng.Intn(min(len(stream), 1+rng.Intn(200)))] ^= 1 << rng.Intn(8)
		case 1:
			stream = stream[:len(stream)-rng.Intn(min(len(stream), 8))]
		}
		claimed := max(0, len(payload)+rng.Intn(5)/4-rng.Intn(5)/4)

		var want []byte
		rd, wantErr := zlib.NewReader(bytes.NewReader(stream))
		if wantErr == nil {
			want = make([]byte, claimed)
			if _, wantErr = io.ReadFull(rd, want); wantErr == nil {
				wantErr = rd.Close()
			}
		}

		d := NewDecoder(nil, proto.ClientBound, logr.Discard())
		got, intact, err := d.decompress(claimed, bytes.NewBuffer(stream))
		require.Equal(t, wantErr == nil, err == nil, "want %v, got %v", wantErr, err)
		if err != nil {
			rejected++
			continue
		}
		accepted++
		require.True(t, bytes.Equal(want, got))
		if intact {
			reused++
			require.Equal(t, payload, got)
		}
	}
	require.Greater(t, rejected, 30)
	require.Greater(t, reused, 30)
	require.Greater(t, accepted, reused+30)
}
