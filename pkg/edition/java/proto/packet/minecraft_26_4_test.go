package packet

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

func writeTestString(w *bytes.Buffer, s string) error { return util.WriteString(w, s) }
func writeTestVarInt(w *bytes.Buffer, v int) error    { return util.WriteVarInt(w, v) }

// encodeDecode encodes p for the given protocol and decodes it back into a zero
// value of the same type.
func encodeDecode[T proto.Packet](t *testing.T, p proto.Packet, decode func(*proto.PacketContext, *bytes.Buffer) (T, error), protocol proto.Protocol, dir proto.Direction) T {
	t.Helper()
	c := &proto.PacketContext{Protocol: protocol, Direction: dir}
	buf := new(bytes.Buffer)
	require.NoError(t, p.Encode(c, buf), "encode at %s", version.Protocol(protocol))
	got, err := decode(c, buf)
	require.NoError(t, err, "decode at %s", version.Protocol(protocol))
	return got
}

// TestTransferProperties26_4 pins that a backend's transfer properties reach the
// client on 26.4 and are not invented for older clients, which would shift every
// following byte of the packet.
func TestTransferProperties26_4(t *testing.T) {
	properties := map[string]string{"token": "abc", "empty": ""}

	got := encodeDecode(t, &Transfer{Host: "mc.example.com", Port: 25565, Properties: properties},
		func(c *proto.PacketContext, b *bytes.Buffer) (*Transfer, error) {
			p := new(Transfer)
			return p, p.Decode(c, b)
		}, version.Minecraft_26_4.Protocol, proto.ClientBound)
	require.Equal(t, "mc.example.com", got.Host)
	require.Equal(t, 25565, got.Port)
	require.Equal(t, properties, got.Properties)
	addr, err := got.Addr()
	require.NoError(t, err)
	require.Equal(t, "mc.example.com:25565", addr.String())

	// Before 26.4 the field does not exist on the wire.
	got = encodeDecode(t, &Transfer{Host: "mc.example.com", Port: 25565, Properties: properties},
		func(c *proto.PacketContext, b *bytes.Buffer) (*Transfer, error) {
			p := new(Transfer)
			return p, p.Decode(c, b)
		}, version.Minecraft_26_3.Protocol, proto.ClientBound)
	require.Nil(t, got.Properties)
}

// TestTransferPropertiesRejectsHugeCounts keeps a hostile property count from
// allocating an unbounded map.
func TestTransferPropertiesRejectsHugeCounts(t *testing.T) {
	c := &proto.PacketContext{Protocol: version.Minecraft_26_4.Protocol, Direction: proto.ClientBound}
	buf := new(bytes.Buffer)
	require.NoError(t, writeTestString(buf, "mc.example.com"))
	require.NoError(t, writeTestVarInt(buf, 25565))
	require.NoError(t, writeTestVarInt(buf, maxTransferProperties+1))
	p := new(Transfer)
	require.Error(t, p.Decode(c, buf))
}

// TestLoginSuccessOptions26_4 pins the options byte 26.4 appended to
// LoginSuccess (it announces whether compression is switched on) and that it is
// absent before 26.4.
func TestLoginSuccessOptions26_4(t *testing.T) {
	in := &ServerLoginSuccess{
		UUID:      testUUID,
		Username:  "Notch",
		SessionID: testUUID,
		Options:   ConnectionOptionsCompression,
	}
	decode := func(c *proto.PacketContext, b *bytes.Buffer) (*ServerLoginSuccess, error) {
		p := new(ServerLoginSuccess)
		return p, p.Decode(c, b)
	}

	got := encodeDecode(t, in, decode, version.Minecraft_26_4.Protocol, proto.ClientBound)
	require.Equal(t, ConnectionOptionsCompression, got.Options)
	require.True(t, IsCompressionOption(got.Options))
	require.False(t, IsEncryptionOption(got.Options))

	got = encodeDecode(t, in, decode, version.Minecraft_26_3.Protocol, proto.ClientBound)
	require.Zero(t, got.Options, "26.3 has no options byte")
}

// TestApplyOptionsAndOptionsApplied26_4 covers the new login packets: ApplyOptions
// is a single option byte, OptionsApplied is empty.
func TestApplyOptionsAndOptionsApplied26_4(t *testing.T) {
	c := &proto.PacketContext{Protocol: version.Minecraft_26_4.Protocol, Direction: proto.ClientBound}
	buf := new(bytes.Buffer)
	require.NoError(t, (&ApplyOptions{Options: ConnectionOptionsEncryption}).Encode(c, buf))
	require.Equal(t, []byte{ConnectionOptionsEncryption}, buf.Bytes())

	got := new(ApplyOptions)
	require.NoError(t, got.Decode(c, bytes.NewReader(buf.Bytes())))
	require.Equal(t, ConnectionOptionsEncryption, got.Options)
	require.True(t, IsEncryptionOption(got.Options))

	c.Direction = proto.ServerBound
	buf.Reset()
	require.NoError(t, (&OptionsApplied{}).Encode(c, buf))
	require.Empty(t, buf.Bytes())
	require.NoError(t, (&OptionsApplied{}).Decode(c, buf))
}

// TestEncryptionPackets26_4 covers the X25519 key exchange packets: an X.509
// encoded X25519 public key (44 bytes) instead of the RSA key, a salt instead of
// the verify token, and the client's fixed 32-byte signature instead of the RSA
// ciphertexts.
func TestEncryptionPackets26_4(t *testing.T) {
	c := &proto.PacketContext{Protocol: version.Minecraft_26_4.Protocol, Direction: proto.ClientBound}
	publicKey := bytes.Repeat([]byte{0x30}, 44)
	salt := int64(0x0123456789abcdef)

	req := &EncryptionRequest{ServerID: keyExchangeServerIDTest, PublicKey: publicKey, Salt: salt}
	buf := new(bytes.Buffer)
	require.NoError(t, req.Encode(c, buf))
	gotReq := new(EncryptionRequest)
	require.NoError(t, gotReq.Decode(c, buf))
	require.Equal(t, salt, gotReq.Salt)
	require.Equal(t, keyExchangeServerIDTest, gotReq.ServerID)
	require.Equal(t, publicKey, gotReq.PublicKey)
	require.Empty(t, gotReq.VerifyToken, "26.4 has no verify token")
	require.False(t, gotReq.DisableAuthenticate)

	c.Direction = proto.ServerBound
	signature := bytes.Repeat([]byte{0x11}, sessionSignatureLen)
	resp := &EncryptionResponse{PublicKey: publicKey, Signature: signature}
	buf.Reset()
	require.NoError(t, resp.Encode(c, buf))
	gotResp := new(EncryptionResponse)
	require.NoError(t, gotResp.Decode(c, buf))
	require.Equal(t, publicKey, gotResp.PublicKey)
	require.Equal(t, signature, gotResp.Signature)
	require.Empty(t, gotResp.SharedSecret)

	// A truncated signature must be rejected instead of being silently short.
	buf.Reset()
	require.NoError(t, resp.Encode(c, buf))
	truncated := buf.Bytes()[:buf.Len()-1]
	require.Error(t, new(EncryptionResponse).Decode(c, bytes.NewReader(truncated)))
}

// keyExchangeServerIDTest is the server id side A of the 26.4 key exchange uses.
const keyExchangeServerIDTest = "server"

// TestJoinGameRespawnDropSeedAndDebug26_4 pins that 26.4 removed the partial
// hashed seed (8 bytes) and the debug dimension flag (1 byte) from JoinGame and
// Respawn: the same value encodes nine bytes shorter than on 26.3.
func TestJoinGameRespawnDropSeedAndDebug26_4(t *testing.T) {
	levelName := "minecraft:overworld"
	dimension := &DimensionInfo{
		RegistryIdentifier: "minecraft:overworld",
		LevelName:          &levelName,
		DebugType:          true,
		Flat:               false,
	}

	encodeLen := func(p proto.Packet, protocol proto.Protocol) int {
		buf := new(bytes.Buffer)
		c := &proto.PacketContext{Protocol: protocol, Direction: proto.ClientBound}
		require.NoError(t, p.Encode(c, buf))
		return buf.Len()
	}

	join := &JoinGame{
		EntityID:           1,
		Gamemode:           1,
		PreviousGamemode:   -1,
		LevelNames:         []string{levelName},
		ViewDistance:       10,
		SimulationDistance: 10,
		MaxPlayers:         20,
		Dimension:          0,
		DimensionInfo:      dimension,
	}
	require.Equal(t, 9, encodeLen(join, version.Minecraft_26_3.Protocol)-encodeLen(join, version.Minecraft_26_4.Protocol),
		"JoinGame 26.4 must drop the 8-byte seed and the debug flag")

	respawn := &Respawn{
		Dimension:     0,
		Gamemode:      1,
		DimensionInfo: dimension,
	}
	require.Equal(t, 9, encodeLen(respawn, version.Minecraft_26_3.Protocol)-encodeLen(respawn, version.Minecraft_26_4.Protocol),
		"Respawn 26.4 must drop the 8-byte seed and the debug flag")
}
