package nbtconv

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Tnze/go-mc/nbt"
	"github.com/stretchr/testify/require"
)

func TestBinaryTagToJSON(t *testing.T) {
	tests := map[string]struct{ snbt, want string }{
		"empty text":             {`{text:"",extra:[{text:"A"}]}`, `{"text":"","extra":[{"text":"A"}]}`},
		"wrapped texts":          {`{text:"",extra:[{"":"A"},{color:"gray",text:"B"}]}`, `{"text":"","extra":["A",{"color":"gray","text":"B"}]}`},
		"wrapped list":           {`{extra:[{"":["B","C"]},{text:"D"}]}`, `{"extra":[["B","C"],{"text":"D"}]}`},
		"empty key of data":      {`{a:{"":"x"},b:[{"":1,c:2}]}`, `{"a":{"":"x"},"b":[{"":1,"c":2}]}`},
		"data like a wrapper":    {`{a:[{"":{"":"x"}}]}`, `{"a":[{"":"x"}]}`},
		"line breaks":            {"{text:\"A\n\nB\n\"}", `{"text":"A\n\nB\n"}`},
		"special characters":     {`{text:"\"a\" \\ {b: 'c', d}"}`, `{"text":"\"a\" \\ {b: 'c', d}"}`},
		"texts like other types": {`{extra:["true","1b","null","~","1"]}`, `{"extra":["true","1b","null","~","1"]}`},
		"numbers":                {`{a:-1b,b:-300s,c:-70000,d:-5000000000L,e:0.1f,f:0.25d}`, `{"a":-1,"b":-300,"c":-70000,"d":-5000000000,"e":0.1,"f":0.25}`},
		"arrays":                 {`{a:[B;1b,-2b],b:[I;1,-2],c:[L;1L,-2L],d:[]}`, `{"a":[1,-2],"b":[1,-2],"c":[1,-2],"d":[]}`},
		"style booleans":         {`{bold:1b,extra:[{italic:0b,text:"A"}]}`, `{"bold":true,"extra":[{"italic":false,"text":"A"}]}`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tag, err := SnbtToBinaryTag(tt.snbt)
			require.NoError(t, err)
			got, err := BinaryTagToJSON(&tag)
			require.NoError(t, err)
			require.JSONEq(t, tt.want, string(got))
		})
	}
}

func TestBinaryTagToJSON_RootString(t *testing.T) {
	got, err := BinaryTagToJSON(&nbt.RawMessage{Type: nbt.TagString, Data: []byte("\x00\x0dServer closed")})
	require.NoError(t, err)
	require.Equal(t, `"Server closed"`, string(got))
}

func TestBinaryTagToJSON_RoundTrip(t *testing.T) {
	const want = `{"text":"C:\\dir\\ \"q\"\n\n😀 é","extra":[{"text":""},{"text":"\\"}]}`
	tag, err := JsonToBinaryTag(json.RawMessage(want))
	require.NoError(t, err)
	got, err := BinaryTagToJSON(&tag)
	require.NoError(t, err)
	require.JSONEq(t, want, string(got))
}

func TestBinaryTagToJSON_WritesNumbersWithoutExponent(t *testing.T) {
	tag, err := SnbtToBinaryTag(`{a:1000000f,b:0.0000001d}`)
	require.NoError(t, err)
	got, err := BinaryTagToJSON(&tag)
	require.NoError(t, err)
	require.Equal(t, `{"a":1000000,"b":0.0000001}`, string(got))
	_, err = JsonToBinaryTag(got)
	require.NoError(t, err)
}

func TestBinaryTagToJSON_Malformed(t *testing.T) {
	deep := strings.Repeat("\x09\x00\x00\x00\x01", maxNBTDepth+2) // lists in lists
	tests := map[string]nbt.RawMessage{
		"no data":               {Type: nbt.TagCompound},
		"unknown type":          {Type: 99},
		"text shorter than set": {Type: nbt.TagString, Data: []byte("\x00\x05ab")},
		"huge list":             {Type: nbt.TagList, Data: []byte("\x01\x7f\xff\xff\xff\x01")},
		"list of ends":          {Type: nbt.TagList, Data: []byte("\x00\x7f\xff\xff\xff")},
		"too deep":              {Type: nbt.TagList, Data: []byte(deep)},
	}
	for name, tag := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := BinaryTagToJSON(&tag)
			require.Error(t, err)
		})
	}
	// Java reads a negative length as an empty array.
	got, err := BinaryTagToJSON(&nbt.RawMessage{Type: nbt.TagIntArray, Data: []byte("\xff\xff\xff\xff")})
	require.NoError(t, err)
	require.Equal(t, `[]`, string(got))
}

// A component that Gate has read must be writable again, also with numbers and lists whose
// elements have different types in JSON, such as those of an item in a hover event.
func TestBinaryTagToJSON_WritesBack(t *testing.T) {
	tests := map[string]struct{ snbt, wantTag, wantJSON string }{
		"texts and components": {`{a:[{"":"A"},{text:"B"}]}`, `{a:[{"":"A"},{text:"B"}]}`, `{"a":["A",{"text":"B"}]}`},
		"number and text":      {`{a:[{"":1},{"":"s"}]}`, `{a:[{"":1},{"":"s"}]}`, `{"a":[1,"s"]}`},
		"list and text":        {`{a:[{"":["B","C"]},{"":"D"}]}`, `{a:[{"":["B","C"]},{"":"D"}]}`, `{"a":[["B","C"],"D"]}`},
		"data like a wrapper":  {`{a:[{"":{"":"x"}}]}`, `{a:[{"":{"":"x"}}]}`, `{"a":[{"":"x"}]}`},
		"floats":               {`{a:[1.0f,0.5f]}`, `{a:[1.0d,0.5d]}`, `{"a":[1,0.5]}`},
		"fraction":             {`{a:0.25d}`, `{a:0.25d}`, `{"a":0.25}`},
		"float":                {`{a:0.5f}`, `{a:0.5d}`, `{"a":0.5}`},
		"long":                 {`{a:5000000000L}`, `{a:5000000000L}`, `{"a":5000000000}`},
		"fractions":            {`{a:[0.5d,0.25d]}`, `{a:[0.5d,0.25d]}`, `{"a":[0.5,0.25]}`},
		"lists":                {`{a:[{"":["A"]},{"":["B"]}]}`, `{a:[{"":["A"]},{"":["B"]}]}`, `{"a":[["A"],["B"]]}`},
		"empty lists":          {`{a:[{"":[]},{"":[]}]}`, `{a:[{"":[]},{"":[]}]}`, `{"a":[[],[]]}`},
		"longs":                {`{a:[L;1L,5000000000L]}`, `{a:[1L,5000000000L]}`, `{"a":[1,5000000000]}`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tag, err := SnbtToBinaryTag(tt.snbt)
			require.NoError(t, err)
			j, err := BinaryTagToJSON(&tag)
			require.NoError(t, err)
			require.JSONEq(t, tt.wantJSON, string(j))

			want, err := SnbtToBinaryTag(tt.wantTag)
			require.NoError(t, err)
			got, err := JsonToBinaryTag(j)
			require.NoError(t, err)
			require.Equal(t, want, got)
			j, err = BinaryTagToJSON(&got)
			require.NoError(t, err)
			require.JSONEq(t, tt.wantJSON, string(j))
		})
	}
}

// A double does not hold every long, so a list with both keeps their types. The JSON is
// compared as text, since JSONEq reads its numbers as doubles.
func TestBinaryTagToJSON_KeepsLargeIntegersNextToFractions(t *testing.T) {
	const want = `{"a":[9007199254740993,0.5]}`
	tag, err := JsonToBinaryTag([]byte(want))
	require.NoError(t, err)
	got, err := BinaryTagToJSON(&tag)
	require.NoError(t, err)
	require.Equal(t, want, string(got))
}

// The shortest digits that identify a float can be those of another integer.
func TestBinaryTagToJSON_KeepsLargeWholeNumbers(t *testing.T) {
	for snbt, want := range map[string]string{
		`{a:123456792f}`:           `{"a":123456792}`,
		`{a:1000000000000000128d}`: `{"a":1000000000000000128}`,
		`{a:-0.0d}`:                `{"a":-0}`,
	} {
		tag, err := SnbtToBinaryTag(snbt)
		require.NoError(t, err)
		got, err := BinaryTagToJSON(&tag)
		require.NoError(t, err)
		require.Equal(t, want, string(got))
		_, err = JsonToBinaryTag(got)
		require.NoError(t, err)
	}
}
