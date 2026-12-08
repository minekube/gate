package brigadier

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"go.minekube.com/brigodier"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

// minecraft264ArgumentTypes is the vanilla 26.4 minecraft:command_argument_type
// registry in protocol id order. 26.4 renumbered the whole table (it is bootstrapped
// from BuiltInRegistries/SerializableArgumentTypes now), split brigadier:string
// into minecraft:word, minecraft:quoted_string and minecraft:greedy_string,
// added minecraft:pattern and removed the combined resource_or_tag_key /
// resource_key types (their ids are -1, i.e. never on the wire).
//
// Source: PaperMC/Velocity PR #1913, ArgumentPropertyRegistry.
var minecraft264ArgumentTypes = []string{
	"minecraft:angle",                  // 0
	"minecraft:block_pos",              // 1
	"minecraft:block_predicate",        // 2
	"minecraft:block_state",            // 3
	"brigadier:bool",                   // 4
	"minecraft:column_pos",             // 5
	"minecraft:component",              // 6
	"minecraft:context_float_provider", // 7
	"minecraft:context_int_provider",   // 8
	"minecraft:dialog",                 // 9
	"minecraft:dimension",              // 10
	"brigadier:double",                 // 11
	"minecraft:entity",                 // 12
	"minecraft:entity_anchor",          // 13
	"minecraft:feature",                // 14
	"brigadier:float",                  // 15
	"minecraft:float_range",            // 16
	"minecraft:function",               // 17
	"minecraft:game_profile",           // 18
	"minecraft:gamemode",               // 19
	"minecraft:greedy_string",          // 20
	"minecraft:heightmap",              // 21
	"minecraft:hex_color",              // 22
	"minecraft:int_range",              // 23
	"brigadier:integer",                // 24
	"minecraft:item_predicate",         // 25
	"minecraft:item_slot",              // 26
	"minecraft:item_slots",             // 27
	"minecraft:item_stack",             // 28
	"brigadier:long",                   // 29
	"minecraft:loot_modifier",          // 30
	"minecraft:loot_predicate",         // 31
	"minecraft:loot_table",             // 32
	"minecraft:message",                // 33
	"minecraft:nbt_compound_tag",       // 34
	"minecraft:nbt_path",               // 35
	"minecraft:nbt_tag",                // 36
	"minecraft:objective",              // 37
	"minecraft:objective_criteria",     // 38
	"minecraft:operation",              // 39
	"minecraft:particle",               // 40
	"minecraft:pattern",                // 41
	"minecraft:quoted_string",          // 42
	"minecraft:resource",               // 43
	"minecraft:resource_location",      // 44
	"minecraft:resource_or_tag",        // 45
	"minecraft:resource_selector",      // 46
	"minecraft:rotation",               // 47
	"minecraft:score_holder",           // 48
	"minecraft:scoreboard_slot",        // 49
	"minecraft:slot_source",            // 50
	"minecraft:style",                  // 51
	"minecraft:swing_animation",        // 52
	"minecraft:swizzle",                // 53
	"minecraft:team",                   // 54
	"minecraft:team_color",             // 55
	"minecraft:template_mirror",        // 56
	"minecraft:template_rotation",      // 57
	"minecraft:time",                   // 58
	"minecraft:uuid",                   // 59
	"minecraft:vec2",                   // 60
	"minecraft:vec3",                   // 61
	"minecraft:word",                   // 62
}

func TestMinecraft264ArgumentTypeIDs(t *testing.T) {
	// 63 entries, ids 0-62: a dropped tail entry would otherwise just skip its
	// subtest and the table would still pass.
	require.Len(t, minecraft264ArgumentTypes, 63)

	protocol := version.Minecraft_26_4.Protocol
	for id, name := range minecraft264ArgumentTypes {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			require.NoError(t, util.WriteVarInt(&buf, id))

			identifier, err := registry.readIdentifier(&buf, protocol)
			require.NoError(t, err)
			require.Equal(t, name, identifier.id)

			var out bytes.Buffer
			require.NoError(t, registry.writeIdentifier(&out, identifier, protocol))
			got, err := util.ReadVarInt(&out)
			require.NoError(t, err)
			require.Equal(t, id, got)
		})
	}
}

// TestStringArgumentSplits26_4 pins that the three string kinds became their own
// argument types without properties: the kind now lives in the identifier, so a
// brigadier:string written to a 26.4 client would be unreadable.
func TestStringArgumentSplits26_4(t *testing.T) {
	protocol := version.Minecraft_26_4.Protocol
	for _, tc := range []struct {
		kind brigodier.StringType
		id   int
		name string
	}{
		{brigodier.SingleWord, 62, "minecraft:word"},
		{brigodier.QuotablePhase, 42, "minecraft:quoted_string"},
		{brigodier.GreedyPhrase, 20, "minecraft:greedy_string"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			require.NoError(t, Encode(&buf, tc.kind, protocol))
			// identifier only, no property bytes
			require.Len(t, buf.Bytes(), 1)
			got, err := util.ReadVarInt(&buf)
			require.NoError(t, err)
			require.Equal(t, tc.id, got)
		})
	}

	// Before 26.4 the same kind still uses brigadier:string plus a property.
	var buf bytes.Buffer
	require.NoError(t, Encode(&buf, brigodier.SingleWord, version.Minecraft_26_3.Protocol))
	id, err := util.ReadVarInt(&buf)
	require.NoError(t, err)
	require.Equal(t, 5, id, "26.3 brigadier:string")
	kind, err := util.ReadVarInt(&buf)
	require.NoError(t, err)
	require.Equal(t, int(brigodier.SingleWord), kind)
}

// TestTimeArgumentBounds26_4 covers the optional min/max bounds the 26.4 time
// argument gained, and that older protocols still read a bare minimum.
func TestTimeArgumentBounds26_4(t *testing.T) {
	min, max := 0, 24000
	c := &proto.PacketContext{Protocol: version.Minecraft_26_4.Protocol}

	var buf bytes.Buffer
	require.NoError(t, TimeArgumentPropertyCodec26_4.Encode(&buf, &TimeBounds{Min: &min, Max: &max}, c.Protocol))
	require.Equal(t, []byte{timeBoundsFlagMin | timeBoundsFlagMax, 0, 0, 0, 0, 0, 0, 0x5d, 0xc0}, buf.Bytes())

	got, err := TimeArgumentPropertyCodec26_4.Decode(&buf, c.Protocol)
	require.NoError(t, err)
	bounds, ok := got.(*TimeBounds)
	require.True(t, ok)
	require.NotNil(t, bounds.Min)
	require.Equal(t, min, *bounds.Min)
	require.NotNil(t, bounds.Max)
	require.Equal(t, max, *bounds.Max)

	// 26.3 reads the bare minimum, as before.
	buf.Reset()
	require.NoError(t, util.WriteInt(&buf, 12))
	got, err = TimeArgumentPropertyCodec26_4.Decode(&buf, version.Minecraft_26_3.Protocol)
	require.NoError(t, err)
	require.Equal(t, 12, got)
}
