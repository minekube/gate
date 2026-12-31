package codec

import (
	"bytes"
	"compress/zlib"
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
	z := zlib.NewWriter(&out)
	_, err := z.Write(b)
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
	for name, wire := range map[string][]byte{
		"longer than claimed": frame(t, len(payload)-1, stream),
		"bytes behind stream": frame(t, len(payload), append(bytes.Clone(stream), 1, 2, 3)),
	} {
		t.Run(name, func(t *testing.T) { require.Nil(t, decodeOne(t, wire, 256).Compressed) })
	}
}
