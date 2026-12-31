package nbtconv

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/Tnze/go-mc/nbt"
)

// BinaryTagToJSON converts a binary tag that holds a text component to JSON.
// tag must hold network-format NBT (no root tag name).
//
// The tag is read directly and not by way of its stringified form, which does not
// tell every value apart from another one: an empty text came out as null there.
func BinaryTagToJSON(tag *nbt.RawMessage) (json.RawMessage, error) {
	r := &tagReader{data: tag.Data}
	v, err := r.value(tag.Type, 0)
	if err != nil {
		return nil, fmt.Errorf("error reading binary tag: %w", err)
	}
	normalizeComponentStyleBooleans(v)
	j, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("error marshalling binary tag to json: %w", err)
	}
	return j, nil
}

var errTruncatedTag = errors.New("nbt: truncated tag")

// tagReader reads tags into the values that encoding/json writes as their JSON equivalent.
type tagReader struct {
	data []byte
}

func (r *tagReader) take(n int) ([]byte, error) {
	if n < 0 || n > len(r.data) {
		return nil, errTruncatedTag
	}
	b := r.data[:n]
	r.data = r.data[n:]
	return b, nil
}

// integer reads a signed big-endian integer of size bytes.
func (r *tagReader) integer(size int) (int64, error) {
	b, err := r.take(size)
	if err != nil {
		return 0, err
	}
	var buf [8]byte
	copy(buf[:], b)
	return int64(binary.BigEndian.Uint64(buf[:])) >> (64 - 8*size), nil
}

func (r *tagReader) string() (string, error) {
	n, err := r.integer(2)
	if err != nil {
		return "", err
	}
	b, err := r.take(int(uint16(n)))
	return decodeCESU8(string(b)), err
}

func (r *tagReader) value(tag byte, depth int) (any, error) {
	if depth > maxNBTDepth {
		return nil, fmt.Errorf("nbt: tag nesting deeper than %d", maxNBTDepth)
	}
	switch tag {
	case nbt.TagByte:
		return r.integer(1)
	case nbt.TagShort:
		return r.integer(2)
	case nbt.TagInt:
		return r.integer(4)
	case nbt.TagLong:
		return r.integer(8)
	case nbt.TagFloat:
		bits, err := r.integer(4)
		return jsonFloat(float64(math.Float32frombits(uint32(bits))), 32), err
	case nbt.TagDouble:
		bits, err := r.integer(8)
		return jsonFloat(math.Float64frombits(uint64(bits)), 64), err
	case nbt.TagString:
		return r.string()
	case nbt.TagByteArray:
		return r.list(nbt.TagByte, depth)
	case nbt.TagIntArray:
		return r.list(nbt.TagInt, depth)
	case nbt.TagLongArray:
		return r.list(nbt.TagLong, depth)
	case nbt.TagList:
		elem, err := r.take(1)
		if err != nil {
			return nil, err
		}
		return r.list(elem[0], depth)
	case nbt.TagCompound:
		return r.compound(depth)
	default:
		return nil, fmt.Errorf("nbt: unknown tag type %d", tag)
	}
}

func (r *tagReader) list(elem byte, depth int) (any, error) {
	n, err := r.integer(4)
	if err != nil {
		return nil, err
	}
	list := []any{}
	for ; n > 0; n-- {
		v, err := r.value(elem, depth+1)
		if err != nil {
			return nil, err
		}
		list = append(list, unwrapElement(v))
	}
	return list, nil
}

func (r *tagReader) compound(depth int) (any, error) {
	m := map[string]any{}
	for {
		tag, err := r.take(1)
		if err != nil {
			return nil, err
		}
		if tag[0] == nbt.TagEnd {
			break
		}
		key, err := r.string()
		if err != nil {
			return nil, err
		}
		if m[key], err = r.value(tag[0], depth+1); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// unwrapElement returns what Java wrote as an element of a list. The elements of a
// list have one type in NBT, so in a list of mixed types, such as texts and
// components, Java wraps each one that is not a compound into {"": element}. It does
// the same with a compound that looks like such a wrapper, so only one level is unwrapped.
func unwrapElement(v any) any {
	if m, ok := v.(map[string]any); ok && len(m) == 1 {
		if element, ok := m[""]; ok {
			return element
		}
	}
	return v
}

// jsonFloat returns f as a number without an exponent, which JsonToSNBT could not
// pass on. JSON has no number for NaN and the infinities.
func jsonFloat(f float64, bits int) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return strconv.FormatFloat(f, 'f', -1, bits)
	}
	if f == math.Trunc(f) {
		// All digits, as the shortest form can be another integer.
		return json.Number(strconv.FormatFloat(f, 'f', 0, 64))
	}
	return json.Number(strconv.FormatFloat(f, 'f', -1, bits))
}
