package brigadier

import (
	"fmt"
	"io"

	"go.minekube.com/gate/pkg/edition/java/proto/packet/chat"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	. "go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

// sinceVersionCodec is a property encoding that only exists from a version on.
// Older protocols read and write nothing, as before (Velocity's
// SinceVersionArgumentPropertySerializer).
func sinceVersionCodec(since *proto.Version, codec ArgumentPropertyCodec) ArgumentPropertyCodec {
	return &ArgumentPropertyCodecFuncs{
		EncodeFn: func(wr io.Writer, v any, protocol proto.Protocol) error {
			if v == nil || protocol.Lower(since) {
				return nil
			}
			return codec.Encode(wr, v, protocol)
		},
		DecodeFn: func(rd io.Reader, protocol proto.Protocol) (any, error) {
			if protocol.Lower(since) {
				return nil, nil
			}
			return codec.Decode(rd, protocol)
		},
	}
}

// RegistryIDArgumentPropertyCodec encodes a registry id as a VarInt. It backs
// the context key set that loot_*, context_*_provider and slot_source gained in
// 26.4.
var RegistryIDArgumentPropertyCodec ArgumentPropertyCodec = &ArgumentPropertyCodecFuncs{
	EncodeFn: func(wr io.Writer, v any, protocol proto.Protocol) error {
		id, ok := v.(int)
		if !ok {
			return fmt.Errorf("expected int registry id but got %T", v)
		}
		return util.WriteVarInt(wr, id)
	},
	DecodeFn: func(rd io.Reader, protocol proto.Protocol) (any, error) {
		return util.ReadVarInt(rd)
	},
}

// TimeBounds is the property of the 26.4 time argument: an optional minimum and
// maximum tick count. Before 26.4 only the minimum was sent, as a bare int.
type TimeBounds struct {
	Min *int
	Max *int
}

const (
	timeBoundsFlagMin = 0x01
	timeBoundsFlagMax = 0x02
)

// TimeArgumentPropertyCodec26_4 encodes the 26.4 time argument bounds; before
// 26.4 it is the plain minimum tick count.
var TimeArgumentPropertyCodec26_4 ArgumentPropertyCodec = &ArgumentPropertyCodecFuncs{
	EncodeFn: func(wr io.Writer, v any, protocol proto.Protocol) error {
		if protocol.GreaterEqual(Minecraft_26_4) {
			bounds, ok := v.(*TimeBounds)
			if !ok {
				return fmt.Errorf("expected *TimeBounds but got %T", v)
			}
			var flags byte
			if bounds.Min != nil {
				flags |= timeBoundsFlagMin
			}
			if bounds.Max != nil {
				flags |= timeBoundsFlagMax
			}
			if err := util.WriteByte(wr, flags); err != nil {
				return err
			}
			if bounds.Min != nil {
				if err := util.WriteInt(wr, *bounds.Min); err != nil {
					return err
				}
			}
			if bounds.Max != nil {
				return util.WriteInt(wr, *bounds.Max)
			}
			return nil
		}
		min, _ := v.(int)
		if protocol.GreaterEqual(Minecraft_1_19_4) {
			return util.WriteInt(wr, min)
		}
		return nil
	},
	DecodeFn: func(rd io.Reader, protocol proto.Protocol) (any, error) {
		if protocol.GreaterEqual(Minecraft_26_4) {
			flags, err := util.ReadByte(rd)
			if err != nil {
				return nil, err
			}
			bounds := &TimeBounds{}
			if flags&timeBoundsFlagMin != 0 {
				min, err := util.ReadInt(rd)
				if err != nil {
					return nil, err
				}
				bounds.Min = &min
			}
			if flags&timeBoundsFlagMax != 0 {
				max, err := util.ReadInt(rd)
				if err != nil {
					return nil, err
				}
				bounds.Max = &max
			}
			return bounds, nil
		}
		if protocol.GreaterEqual(Minecraft_1_19_4) {
			return util.ReadInt(rd)
		}
		return 0, nil
	},
}

// PatternArgument is the property of the 26.4 pattern argument: the regular
// expression and an optional error message shown when the input does not match.
type PatternArgument struct {
	Pattern      string
	ErrorMessage *chat.ComponentHolder
}

// PatternArgumentPropertyCodec encodes the 26.4 pattern argument properties.
var PatternArgumentPropertyCodec ArgumentPropertyCodec = &ArgumentPropertyCodecFuncs{
	EncodeFn: func(wr io.Writer, v any, protocol proto.Protocol) error {
		pattern, ok := v.(*PatternArgument)
		if !ok {
			return fmt.Errorf("expected *PatternArgument but got %T", v)
		}
		if err := util.WriteString(wr, pattern.Pattern); err != nil {
			return err
		}
		if err := util.WriteBool(wr, pattern.ErrorMessage != nil); err != nil {
			return err
		}
		if pattern.ErrorMessage == nil {
			return nil
		}
		return pattern.ErrorMessage.Write(wr, protocol)
	},
	DecodeFn: func(rd io.Reader, protocol proto.Protocol) (any, error) {
		pattern, err := util.ReadString(rd)
		if err != nil {
			return nil, err
		}
		hasError, err := util.ReadBool(rd)
		if err != nil {
			return nil, err
		}
		arg := &PatternArgument{Pattern: pattern}
		if hasError {
			arg.ErrorMessage, err = chat.ReadComponentHolder(rd, protocol)
			if err != nil {
				return nil, err
			}
		}
		return arg, nil
	},
}
