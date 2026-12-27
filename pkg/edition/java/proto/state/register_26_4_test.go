package state

import (
	"testing"

	"github.com/stretchr/testify/require"

	p "go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/chat"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/cookie"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/plugin"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/tablist/playerinfo"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/title"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	proto "go.minekube.com/gate/pkg/gate/proto"
)

// TestPacketIDs_26_4 verifies the packet IDs Gate uses for Minecraft 26.4
// (protocol 778) against the vanilla client's own registration order.
//
// 26.4 inserted one clientbound play packet, AddEntityMotion at 0x02, which
// shifts every clientbound play id from 0x02 on by one (BundleDelimiter 0x00 and
// AddEntity 0x01 keep their ids); no serverbound play id moved. In the login
// state the clientbound ids changed names and gained ApplyOptions (0x06), and
// the serverbound side gained OptionsApplied (0x05). The configuration state is
// unchanged except for a new clientbound Commands packet at 0x15, which Gate
// deliberately leaves unregistered so it is forwarded byte-for-byte (the same
// decision Velocity made: it never decodes that tree in the configuration
// phase).
//
// Derivation: Mojang client.jar 26.4, classes
// net/minecraft/network/protocol/{login/LoginProtocols,configuration/ConfigurationProtocols,game/GameProtocols}
// (registration order of the packet-type fields is the id), cross-checked
// against PaperMC/Velocity PR #1913's StateRegistry changes.
func TestPacketIDs_26_4(t *testing.T) {
	tests := []struct {
		name   string
		reg    *Registry
		dir    proto.Direction
		packet proto.Packet
		id263  int
		id264  int
	}{
		// Login: the clientbound ids keep their numbers but changed meaning, the
		// serverbound side gained one packet at the end.
		{"login EncryptionRequest", Login, proto.ClientBound, &p.EncryptionRequest{}, 0x01, 0x01},
		{"login ServerLoginSuccess", Login, proto.ClientBound, &p.ServerLoginSuccess{}, 0x02, 0x02},
		{"login SetCompression", Login, proto.ClientBound, &p.SetCompression{}, 0x03, 0x03},
		{"login CookieRequest", Login, proto.ClientBound, &cookie.CookieRequest{}, 0x05, 0x05},
		{"login ApplyOptions", Login, proto.ClientBound, &p.ApplyOptions{}, -1, 0x06},
		{"login ServerLogin", Login, proto.ServerBound, &p.ServerLogin{}, 0x00, 0x00},
		{"login EncryptionResponse", Login, proto.ServerBound, &p.EncryptionResponse{}, 0x01, 0x01},
		{"login LoginAcknowledged", Login, proto.ServerBound, &p.LoginAcknowledged{}, 0x03, 0x03},
		{"login CookieResponse", Login, proto.ServerBound, &cookie.CookieResponse{}, 0x04, 0x04},
		{"login OptionsApplied", Login, proto.ServerBound, &p.OptionsApplied{}, -1, 0x05},

		// Configuration is unchanged for the packets Gate decodes.
		{"config Transfer", Config, proto.ClientBound, &p.Transfer{}, 0x0C, 0x0C},
		{"config FinishedUpdate", Config, proto.ClientBound, &config.FinishedUpdate{}, 0x03, 0x03},
		{"config KnownPacks", Config, proto.ClientBound, &config.KnownPacks{}, 0x0F, 0x0F},
		{"config CodeOfConduct", Config, proto.ClientBound, &config.CodeOfConductPacket{}, 0x14, 0x14},
		{"config FinishedUpdate (serverbound)", Config, proto.ServerBound, &config.FinishedUpdate{}, 0x03, 0x03},

		// Play, clientbound: AddEntityMotion at 0x02 shifts everything after it.
		{"play BundleDelimiter", Play, proto.ClientBound, &p.BundleDelimiter{}, 0x00, 0x00},
		{"play KeepAlive", Play, proto.ClientBound, &p.KeepAlive{}, 0x2D, 0x2E},
		{"play JoinGame", Play, proto.ClientBound, &p.JoinGame{}, 0x32, 0x33},
		{"play Respawn", Play, proto.ClientBound, &p.Respawn{}, 0x54, 0x55},
		{"play Disconnect", Play, proto.ClientBound, &p.Disconnect{}, 0x20, 0x21},
		{"play AvailableCommands", Play, proto.ClientBound, &p.AvailableCommands{}, 0x10, 0x11},
		{"play TabCompleteResponse", Play, proto.ClientBound, &p.TabCompleteResponse{}, 0x0F, 0x10},
		{"play PlayerInfoRemove", Play, proto.ClientBound, &playerinfo.Remove{}, 0x46, 0x47},
		{"play PlayerInfoUpdate", Play, proto.ClientBound, &playerinfo.Upsert{}, 0x47, 0x48},
		{"play RemoveResourcePack", Play, proto.ClientBound, &p.RemoveResourcePack{}, 0x51, 0x52},
		{"play ResourcePackRequest", Play, proto.ClientBound, &p.ResourcePackRequest{}, 0x52, 0x53},
		{"play ServerData", Play, proto.ClientBound, &p.ServerData{}, 0x58, 0x59},
		{"play Actionbar", Play, proto.ClientBound, &title.Actionbar{}, 0x59, 0x5A},
		{"play Subtitle", Play, proto.ClientBound, &title.Subtitle{}, 0x72, 0x73},
		{"play TitleText", Play, proto.ClientBound, &title.Text{}, 0x74, 0x75},
		{"play TitleTimes", Play, proto.ClientBound, &title.Times{}, 0x75, 0x76},
		{"play SoundEntity", Play, proto.ClientBound, &p.SoundEntityPacket{}, 0x76, 0x77},
		{"play StartUpdate", Play, proto.ClientBound, &config.StartUpdate{}, 0x78, 0x79},
		{"play StopSound", Play, proto.ClientBound, &p.StopSoundPacket{}, 0x79, 0x7A},
		{"play CookieStore", Play, proto.ClientBound, &cookie.CookieStore{}, 0x7A, 0x7B},
		{"play HeaderAndFooter", Play, proto.ClientBound, &p.HeaderAndFooter{}, 0x7D, 0x7E},
		{"play SystemChat", Play, proto.ClientBound, &chat.SystemChat{}, 0x7C, 0x7D},
		{"play Transfer", Play, proto.ClientBound, &p.Transfer{}, 0x84, 0x85},

		// Play, serverbound: nothing moved.
		{"play KeepAlive (serverbound)", Play, proto.ServerBound, &p.KeepAlive{}, 0x1C, 0x1C},
		{"play CustomPayload (serverbound)", Play, proto.ServerBound, &plugin.Message{}, 0x16, 0x16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := tt.reg
			if tt.dir == proto.ServerBound {
				registry = tt.reg
			}
			var (
				id proto.PacketID
				ok bool
			)
			if tt.dir == proto.ServerBound {
				id, ok = registry.ServerBound.ProtocolRegistry(version.Minecraft_26_4.Protocol).PacketID(tt.packet)
			} else {
				id, ok = registry.ClientBound.ProtocolRegistry(version.Minecraft_26_4.Protocol).PacketID(tt.packet)
			}
			if tt.id264 < 0 {
				require.False(t, ok, "%s must not be registered for 26.4", tt.name)
				return
			}
			require.True(t, ok, "%s is not registered for 26.4", tt.name)
			require.Equal(t, proto.PacketID(tt.id264), id, "%s 26.4 id", tt.name)
		})
	}
}

// TestConfigurationCommandsIsForwardedUntouched_26_4 pins the deliberate gap:
// 26.4 added a clientbound configuration Commands packet at 0x15 and Gate does
// not register it, so it is forwarded as an unknown packet instead of being
// decoded and re-encoded.
func TestConfigurationCommandsIsForwardedUntouched_26_4(t *testing.T) {
	require.Nil(t, Config.ClientBound.ProtocolRegistry(version.Minecraft_26_4.Protocol).CreatePacket(0x15),
		"config 0x15 (Commands) must stay unregistered so it is forwarded verbatim")
}

// TestMaximumVersionIs26_4_1 pins that a 26.4.1 client (protocol 779) is a known,
// supported version and inherits the 26.4 packet mappings unchanged: Mojang's
// 26.4.1 client jar registers the same protocol classes in the same order (no
// packet id moved) and Velocity's 97e42f5b split 26.4.1 out as its own protocol
// number with no codec or registry changes.
func TestMaximumVersionIs26_4_1(t *testing.T) {
	require.Equal(t, "26.4.1", version.MaximumVersion.String())
	require.Equal(t, proto.Protocol(779), version.MaximumVersion.Protocol)
	require.True(t, version.Protocol(779).Supported())
	require.True(t, version.Protocol(778).Supported())

	for _, tc := range []struct {
		name string
		reg  *PacketRegistry
		pkt  proto.Packet
	}{
		{"login ApplyOptions", Login.ClientBound, &p.ApplyOptions{}},
		{"login OptionsApplied", Login.ServerBound, &p.OptionsApplied{}},
		{"config CodeOfConduct", Config.ClientBound, &config.CodeOfConductPacket{}},
		{"play JoinGame", Play.ClientBound, &p.JoinGame{}},
		{"play Transfer", Play.ClientBound, &p.Transfer{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id264, ok264 := tc.reg.ProtocolRegistry(version.Minecraft_26_4.Protocol).PacketID(tc.pkt)
			id2641, ok2641 := tc.reg.ProtocolRegistry(proto.Protocol(779)).PacketID(tc.pkt)
			require.True(t, ok264)
			require.True(t, ok2641)
			require.Equal(t, id264, id2641)
		})
	}
}
