package packet

import (
	"bytes"
	crypto2 "crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	_ "embed"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/Tnze/go-mc/nbt"
	"go.minekube.com/common/minecraft/key"
	"go.minekube.com/gate/pkg/edition/java/proto/nbtconv"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/cookie"
	"go.minekube.com/gate/pkg/edition/java/proto/util"

	"github.com/go-faker/faker/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.minekube.com/brigodier"
	"go.minekube.com/common/minecraft/color"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/bossbar"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/chat"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/plugin"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/tablist/legacytablist"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/tablist/playerinfo"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/title"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/crypto"
	"go.minekube.com/gate/pkg/edition/java/proxy/crypto/keyrevision"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

// TODO write utility that while running the proxy records all known packets into .bin (per protocol version) for use in testing.
var (
	//go:embed testdata/PlayerChat-1.19.gob
	playerChatPacketGob []byte
	playerChatPacket    = new(chat.KeyedPlayerChat)

	//go:embed testdata/1-dimension_codec.snbt
	dimensionCodecSnbt string
	dimensionBinaryTag util.CompoundBinaryTag
)

func init() {
	err := gob.NewDecoder(bytes.NewReader(playerChatPacketGob)).Decode(&playerChatPacket)
	if err != nil {
		panic(err)
	}

	dimensionBinaryTag, err = nbtconv.SnbtToBinaryTag(dimensionCodecSnbt)
	if err != nil {
		panic(err)
	}
}

// All packets to test.
// Empty packets are being initialized with random fake data at runtime.
// Those types that contain interface fields/slices/maps or have constraints like max. length string
// can't be filled by fake data and must be initialized at compile time.
var packets = []proto.Packet{
	&plugin.Message{},
	&TabCompleteRequest{},
	&TabCompleteResponse{
		Offers: []TabCompleteOffer{
			{Text: mustFakeStr(), Tooltip: chat.FromComponent(&component.Text{Content: "MyTooltip"})},
			{Text: mustFakeStr(), Tooltip: chat.FromComponent(&component.Text{Content: "MyTooltip2"})},
			{Text: mustFakeStr(), Tooltip: chat.FromComponent(&component.Text{Content: "MyTooltip3"})},
		},
	},
	&AvailableCommands{RootNode: func() *brigodier.RootCommandNode {
		n := &brigodier.RootCommandNode{}
		cmd := brigodier.CommandFunc(func(*brigodier.CommandContext) error { return nil })
		n.AddChild(brigodier.Literal("l1").
			Executes(cmd).
			Then(brigodier.Argument("a1", brigodier.String).Executes(cmd).Then(
				brigodier.Argument("a2", brigodier.Bool).Executes(cmd),
			)).Build())
		l2 := brigodier.Literal("l2").
			Executes(cmd).
			Build()
		n.AddChild(l2)
		n.AddChild(brigodier.Literal("l3").Redirect(l2).Build())
		return n
	}()},
	&ClientSettings{},
	&Disconnect{
		Reason: chat.FromComponent(&component.Text{Content: "Disconnect"}),
	},
	&Handshake{},
	&KeepAlive{},
	&ServerLogin{
		Username:  "Foo",
		PlayerKey: generatePlayerKey(),
	},
	&EncryptionResponse{
		SharedSecret: []byte("shared-secret"),
		VerifyToken:  []byte("verify-token"),
		PublicKey:    []byte("client-x25519-public-key"),
		Signature:    bytes.Repeat([]byte{7}, sessionSignatureLen),
	},
	&ApplyOptions{Options: ConnectionOptionsEncryption},
	&OptionsApplied{},
	&LoginPluginResponse{},
	&ServerLoginSuccess{},
	&SetCompression{},
	&LoginPluginMessage{},
	//&ResourcePackRequest{ TODO fix: currently hard to test due to changes in 1.20.3
	//	URL:    "https://example.com/",
	//	Prompt: &component.Text{Content: "Prompt"},
	//},
	&ResourcePackResponse{},
	&StatusRequest{},
	&StatusResponse{},
	&StatusPing{},
	&HeaderAndFooter{
		Header: *chat.FromComponent(&component.Text{Content: "Header"}),
		Footer: *chat.FromComponent(&component.Text{Content: "Footer"}),
	},
	&EncryptionRequest{
		ServerID:    "984hgf8097c4gh8734hr",
		PublicKey:   []byte("9wh90fh23dh203d2b23b3"),
		VerifyToken: []byte("32f8d89dh3di"),
		Salt:        0x0123456789abcdef,
	},
	&title.Text{Component: *chat.FromComponent(&component.Text{Content: "title"})},
	&title.Subtitle{Component: *chat.FromComponent(&component.Text{Content: "sub title"})},
	&title.Actionbar{Component: *chat.FromComponent(&component.Text{Content: "action bar"})},
	&title.Clear{Action: title.Reset},
	&title.Times{
		FadeIn:  1,
		Stay:    2,
		FadeOut: 3,
	},
	&legacytablist.PlayerListItem{
		Action: legacytablist.UpdateLatencyPlayerListItemAction,
		Items: []legacytablist.PlayerListItemEntry{
			{
				ID:   testUUID,
				Name: "testName",
				Properties: []profile.Property{
					*mustFake(&profile.Property{}),
					*mustFake(&profile.Property{}),
					*mustFake(&profile.Property{}),
				},
				GameMode:    2,
				Latency:     4325,
				PlayerKey:   generatePlayerKey(),
				DisplayName: &component.Text{Content: "Bob", S: component.Style{Color: color.Red}},
			},
			{
				ID:   testUUID,
				Name: "testName2",
				Properties: []profile.Property{
					*mustFake(&profile.Property{}),
					*mustFake(&profile.Property{}),
					*mustFake(&profile.Property{}),
				},
				GameMode:    1,
				Latency:     42,
				PlayerKey:   generatePlayerKey(),
				DisplayName: &component.Text{Content: "Alice", S: component.Style{Color: color.Green}},
			},
		},
	},
	//&JoinGame{
	// TODO fix test  Error:          Received unexpected error:
	//                                error reading registry: error decoding binary tag: nbt: fail to decode tag "": unexpected TAG_End
	//                Test:           TestPackets
	//                Messages:       Type: packet.JoinGame, Direction: ServerBound, Version: 1.16, Note: a decode from bufA1
	//	EntityID:             1,
	//	Gamemode:             2,
	//	Dimension:            3,
	//	PartialHashedSeed:    4,
	//	Difficulty:           5,
	//	Hardcore:             true,
	//	MaxPlayers:           6,
	//	LevelType:            ptr("myLevelType"),
	//	ViewDistance:         7,
	//	ReducedDebugInfo:     true,
	//	ShowRespawnScreen:    true,
	//	DoLimitedCrafting:    true,
	//	LevelNames:           []string{"level1", "level2"},
	//	Registry:             dimensionBinaryTag, // still use dimension codec for now
	//	DimensionInfo:        mustFake(&DimensionInfo{}),
	//	CurrentDimensionData: dimensionBinaryTag,
	//	PreviousGamemode:     8,
	//	SimulationDistance:   9,
	//	LastDeathPosition:    mustFake(&DeathPosition{}),
	//	PortalCooldown:       10,
	//},
	//&Respawn{
	//	Dimension:            1,
	//	PartialHashedSeed:    3,
	//	Difficulty:           4,
	//	Gamemode:             2,
	//	LevelType:            "test",
	//	DataToKeep:           0,
	//	DimensionInfo:        mustFake(&DimensionInfo{}),
	//	PreviousGamemode:     0,
	//	CurrentDimensionData: dimensionBinaryTag,
	//	LastDeathPosition:    mustFake(&DeathPosition{}),
	//},
	chat.NewKeyedPlayerCommand("command", []string{"a", "b", "c"}, time.Now()),
	playerChatPacket,
	&chat.SystemChat{
		Component: chat.FromComponent(&component.Text{Content: "Preview", S: component.Style{Color: color.Red}}),
		Type:      chat.SystemMessageType,
	},
	&chat.LegacyChat{},
	&chat.KeyedPlayerCommand{
		Arguments: map[string][]byte{
			"arg1": {},
			"arg2": {},
		},
	},
	&chat.KeyedPlayerChat{
		Salt:      []byte{1, 2, 3, 4, 5, 6, 7, 8},
		Signature: bytes.Repeat([]byte{1}, 256),
	},
	&chat.SessionPlayerChat{
		Signature: bytes.Repeat([]byte{1}, 256),
	},
	&chat.SessionPlayerCommand{
		ArgumentSignatures: chat.ArgumentSignatures{
			Entries: []chat.ArgumentSignature{
				{
					Name:      "arg1",
					Signature: bytes.Repeat([]byte{1}, 256),
				},
				{
					Name:      "arg2",
					Signature: bytes.Repeat([]byte{1}, 256),
				},
			},
		},
	},
	&PlayerChatCompletion{},
	&ServerData{
		Description:        chat.FromComponent(&component.Text{Content: "Description", S: component.Style{Color: color.Red}}),
		Favicon:            "Favicon",
		SecureChatEnforced: true,
	},
	&bossbar.BossBar{
		ID:      uuid.New(),
		Action:  bossbar.UpdateStyleAction,
		Name:    chat.FromComponent(&component.Text{Content: "BossBar", S: component.Style{Color: color.Red}}),
		Percent: 0.5,
		Color:   bossbar.PurpleColor,
		Overlay: bossbar.Notched10Overlay,
		Flags:   bossbar.ConvertFlags(bossbar.DarkenScreenFlag, bossbar.PlayBossMusicFlag),
	},
	&playerinfo.Upsert{
		ActionSet: []playerinfo.UpsertAction{
			playerinfo.AddPlayerAction,
			playerinfo.InitializeChatAction,
		},
	},
	&playerinfo.Remove{},
	&chat.RemoteChatSession{ // not a packet but we can test it anyway
		Key: generatePlayerKey(),
	},
	&chat.LastSeenMessages{}, // not a packet but we can test it anyway
	&config.ActiveFeatures{
		ActiveFeatures: []key.Key{key.New("minecraft", "test")},
	},
	&config.FinishedUpdate{},
	&config.RegistrySync{},
	&config.StartUpdate{},
	&config.TagsUpdate{},
	&RemoveResourcePack{},
	&LoginAcknowledged{},
	&cookie.CookieRequest{Key: key.New("minecraft", "test")},
	&cookie.CookieResponse{Key: key.New("minecraft", "test"), Payload: []byte("payload")},
	&cookie.CookieStore{Key: key.New("minecraft", "test"), Payload: []byte("payload")},
	&DialogClear{},
	&DialogShow{
		BinaryTag: nbt.RawMessage{
			Type: nbt.TagCompound,
			Data: []byte{nbt.TagEnd},
		},
	},
}

func generatePlayerKey() crypto.IdentifiedKey {
	pk, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		panic(err)
	}
	public, err := x509.MarshalPKIXPublicKey(&pk.PublicKey)
	if err != nil {
		panic(err)
	}
	hashed := crypto2.SHA1.New()
	hashed.Write([]byte("message"))
	signature, err := rsa.SignPSS(rand.Reader, pk, crypto2.SHA1, hashed.Sum(nil), &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthAuto})
	if err != nil {
		panic(err)
	}
	k, err := crypto.NewIdentifiedKey(keyrevision.LinkedV2, public, time.Now().UnixMilli(), signature)
	if err != nil {
		panic(err)
	}
	return k
}

// fill packets with fake data
func init() {
	for _, p := range packets {
		// Skip already filled packet
		if !reflect.ValueOf(p).Elem().IsZero() {
			continue
		}
		// Fill fake data
		if err := faker.FakeData(p); err != nil {
			panic(fmt.Sprintf("error fake %T: %v", p, err))
		}
	}
}

func TestPackets(t *testing.T) {
	PacketCodings(t,
		[]proto.Direction{proto.ServerBound, proto.ClientBound},
		vRange(version.MinimumVersion, version.MaximumVersion),
		packets...)
}

// Helper - Compares encoding vs. decoding for various versions and packet types
func PacketCodings(t *testing.T,
	directions []proto.Direction,
	versions []*proto.Version,
	samples ...proto.Packet,
) {
	t.Helper()

	message := func(direction proto.Direction, v *proto.Version, packet reflect.Type) string {
		return fmt.Sprintf("Type: %s, Direction: %s, Version: %s, Note: %s", packet.String(), direction, v, "%s")
	}

	bufA1, bufA2 := new(bytes.Buffer), new(bytes.Buffer)
	bufB1, bufB2 := new(bytes.Buffer), new(bytes.Buffer)
	for _, direction := range directions {
		for _, v := range versions {
			c := &proto.PacketContext{Direction: direction, Protocol: v.Protocol}
			for _, sample := range samples {
				packetType := reflect.TypeOf(sample).Elem()
				msg := message(direction, v, packetType)

				// Encode sample at protocol version to drop unnecessary data for that version
				require.NoError(t, sample.Encode(c, io.MultiWriter(bufA1, bufA2)), msg, "sample encode")
				// Decode bytes to get versioned packet
				a := reflect.New(packetType).Interface().(proto.Packet)
				require.NoError(t, a.Decode(c, bufA1), msg, "a decode from bufA1")

				// Now encode it again
				require.NoError(t, a.Encode(c, io.MultiWriter(bufB1, bufB2)), msg, "a encode")
				b := reflect.New(packetType).Interface().(proto.Packet)
				// And decode it again.
				require.NoError(t, b.Decode(c, bufB1), msg, "b decode from bufB1")

				// Both encode buffs should be equal
				if !bytes.Equal(bufA2.Bytes(), bufB2.Bytes()) {
					// Bytes might be in different order due to unsorted map
					// Fallback to test json difference since std json package sorts maps by key
					jsonA, err := json.MarshalIndent(a, "", "  ")
					require.NoError(t, err)
					jsonB, err := json.MarshalIndent(b, "", "  ")
					require.NoError(t, err)
					assert.Equal(t, string(jsonA), string(jsonB), msg, "jsons not equal")
				}

				// Both decode buffs should be emptied by packets decode method
				assert.Equal(t, 0, bufA1.Len(), msg, fmt.Sprintf(
					"bufA1 not empty: %d bytes left by decoder", bufA1.Len()))
				assert.Equal(t, 0, bufB1.Len(), msg, fmt.Sprintf(
					"bufB1 not empty: %d bytes left by decoder", bufB1.Len()))

				bufA1.Reset()
				bufA2.Reset()
				bufB1.Reset()
				bufB2.Reset()
			}
		}
	}
}

func TestLegacyTitle(t *testing.T) {
	PacketCodings(t,
		[]proto.Direction{proto.ServerBound, proto.ClientBound},
		vRange(version.Minecraft_1_11, version.MaximumVersion),
		[]proto.Packet{
			&title.Legacy{
				Action:    title.SetActionBar,
				Component: chat.FromComponent(&component.Text{Content: "legacy action bar"}),
			},
		}...)
	PacketCodings(t,
		[]proto.Direction{proto.ServerBound, proto.ClientBound},
		vRange(version.MinimumVersion, version.MaximumVersion),
		[]proto.Packet{
			&title.Legacy{
				Action:    title.SetSubtitle,
				Component: chat.FromComponent(&component.Text{Content: "legacy sub title"}),
			},
			&title.Legacy{
				Action:  title.SetTimes,
				FadeIn:  1,
				Stay:    2,
				FadeOut: 3,
			},
			&title.Legacy{
				Action:    title.SetTitle,
				Component: chat.FromComponent(&component.Text{Content: "legacy title"}),
			},
		}...)
}

var testUUID, _ = uuid.Parse(`123e4567-e89b-12d3-a456-426614174000`)

func vRange(start, endInclusive *proto.Version) (vers []*proto.Version) {
	for _, v := range version.Versions { // assumes Versions is sorted
		if v.GreaterEqual(start) && v.LowerEqual(endInclusive) {
			vers = append(vers, v)
		}
	}
	return
}
func mustFake[T any](a T) T {
	if err := faker.FakeData(a); err != nil {
		panic(fmt.Sprintf("error faking %T: %v", a, err))
	}
	return a
}
func mustFakeStr() string { return *mustFake(ptr("")) }
func ptr[T any](a T) *T   { return &a }
