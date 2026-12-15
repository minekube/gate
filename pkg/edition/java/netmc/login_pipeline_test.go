package netmc

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

func encodeLoginFrames(t *testing.T, protocol proto.Protocol, first, second proto.Packet) []byte {
	t.Helper()
	c := &captureConn{}
	w := NewWriter(c, proto.ServerBound, 0, -1, logr.Discard())
	w.SetProtocol(protocol)
	w.SetState(state.Login)
	_, err := w.WritePacket(first)
	require.NoError(t, err)
	_, err = w.WritePacket(second)
	require.NoError(t, err)
	require.NoError(t, w.Flush())
	return c.Bytes()
}

// TestPipelinedPlaintextAfterEncryptionIsRejected pins the fail-closed reader
// behavior when a peer sends another plaintext packet in the same TCP segment
// as its last pre-encryption login packet. The bytes after the first frame are
// already in bufio.Reader when the toggle runs, so the reader rejects the
// toggle instead of decrypting those plaintext bytes from byte 0; the writer is
// not encrypted either, and no bytes are consumed or mis-decoded.
func TestPipelinedPlaintextAfterEncryptionIsRejected(t *testing.T) {
	secret := []byte("0123456789abcdef")
	cases := []struct {
		name     string
		protocol proto.Protocol
		first    proto.Packet
		second   proto.Packet
		toggle   func(*minecraftConn) error
	}{
		{
			name:     "encryption response then plaintext login plugin response",
			protocol: version.Minecraft_1_21_6.Protocol,
			first: &packet.EncryptionResponse{
				SharedSecret: []byte("0123456789abcdef"),
				VerifyToken:  []byte("0123456789abcdef"),
			},
			second: &packet.LoginPluginResponse{ID: 7, Success: true},
			toggle: func(c *minecraftConn) error { return c.EnableEncryption(secret) },
		},
		{
			name:     "26.4 options applied then plaintext login plugin response",
			protocol: version.Minecraft_26_4.Protocol,
			first:    &packet.OptionsApplied{},
			second:   &packet.LoginPluginResponse{ID: 9, Success: true},
			toggle: func(c *minecraftConn) error {
				return c.EnableDirectionalEncryption(secret, secret, secret, secret)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frames := encodeLoginFrames(t, tc.protocol, tc.first, tc.second)
			conn := &bytesReadConn{r: bytes.NewReader(frames)}
			mc, _ := NewMinecraftConn(
				logr.NewContext(context.Background(), logr.Discard()),
				conn, proto.ServerBound, time.Second, time.Second, -1, nil,
			)
			t.Cleanup(func() { _ = mc.Close() })
			mc.SetProtocol(tc.protocol)
			mc.SetState(state.Login)

			got, err := mc.Reader().ReadPacket()
			require.NoError(t, err)
			require.IsType(t, tc.first, got.Packet)

			rr := mc.(*minecraftConn).rd.(*reader)
			require.Positive(t, rr.readBuf.Buffered(), "second plaintext frame must still be buffered in the reader")

			err = tc.toggle(mc.(*minecraftConn))
			require.Error(t, err)
			require.Contains(t, err.Error(), "buffered plaintext")

			// The rejected toggle must leave the reader on plaintext so the
			// buffered frame remains intact for the caller to close on.
			next, err := mc.Reader().ReadPacket()
			require.NoError(t, err)
			lp, ok := next.Packet.(*packet.LoginPluginResponse)
			require.True(t, ok, "buffered plaintext must not be mis-decoded as ciphertext")
			require.Equal(t, tc.second.(*packet.LoginPluginResponse).ID, lp.ID)
		})
	}
}
