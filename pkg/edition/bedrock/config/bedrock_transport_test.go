package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// These tests pin the transport rules where both managed engines read them: the
// geyserlite engine (pkg/edition/bedrock/geyser) and the java engine
// (pkg/edition/bedrock/geyser/managed) each render their own config format, so
// the decision itself has to be pinned once, here.

func bedrockSectionOf(t *testing.T, configMap map[string]any) map[string]any {
	t.Helper()
	bedrock, ok := configMap["bedrock"].(map[string]any)
	if !ok {
		t.Fatalf("effective config has no bedrock mapping: %#v", configMap["bedrock"])
	}
	return bedrock
}

func TestEffectiveBedrockTransportRendersBothByDefault(t *testing.T) {
	effective, err := EffectiveBedrockTransport(map[string]any{
		"bedrock": map[string]any{"port": 19132},
	})
	if err != nil {
		t.Fatalf("EffectiveBedrockTransport() error = %v", err)
	}

	bedrock := bedrockSectionOf(t, effective)
	if got := bedrock["transport"]; got != BedrockTransportBoth {
		t.Errorf("bedrock.transport = %v, want %q (Geyser's default is NetherNet-only)", got, BedrockTransportBoth)
	}
	if got := bedrock["webrtc-port"]; got != 19133 {
		t.Errorf("bedrock.webrtc-port = %v, want 19133 (bedrock.port + 1)", got)
	}
	if got := bedrock["port"]; got != 19132 {
		t.Errorf("bedrock.port = %v, want the untouched 19132", got)
	}
}

func TestEffectiveBedrockTransportDerivesWebRTCPortFromConfiguredPort(t *testing.T) {
	effective, err := EffectiveBedrockTransport(map[string]any{
		"bedrock": map[string]any{"port": 20000},
	})
	if err != nil {
		t.Fatalf("EffectiveBedrockTransport() error = %v", err)
	}
	if got := bedrockSectionOf(t, effective)["webrtc-port"]; got != 20001 {
		t.Errorf("bedrock.webrtc-port = %v, want 20001 (the configured port + 1)", got)
	}
}

func TestEffectiveBedrockTransportKeepsExplicitValues(t *testing.T) {
	tests := []struct {
		name      string
		bedrock   map[string]any
		wantKeys  map[string]any
		wantNoKey []string
	}{
		{
			name:     "explicit webrtc port",
			bedrock:  map[string]any{"port": 19132, "webrtc-port": 19500},
			wantKeys: map[string]any{"transport": "both", "webrtc-port": 19500},
		},
		{
			name:      "nethernet only",
			bedrock:   map[string]any{"transport": "nethernet"},
			wantKeys:  map[string]any{"transport": "nethernet"},
			wantNoKey: []string{"webrtc-port"},
		},
		{
			name:      "raknet only is kept as the operator wrote it",
			bedrock:   map[string]any{"transport": "raknet"},
			wantKeys:  map[string]any{"transport": "raknet"},
			wantNoKey: []string{"webrtc-port"},
		},
		{
			name:     "transport is normalized",
			bedrock:  map[string]any{"transport": "  BOTH "},
			wantKeys: map[string]any{"transport": "both"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			effective, err := EffectiveBedrockTransport(map[string]any{"bedrock": tt.bedrock})
			if err != nil {
				t.Fatalf("EffectiveBedrockTransport() error = %v", err)
			}
			bedrock := bedrockSectionOf(t, effective)
			for key, want := range tt.wantKeys {
				if got := bedrock[key]; got != want {
					t.Errorf("bedrock.%s = %v, want %v", key, got, want)
				}
			}
			for _, key := range tt.wantNoKey {
				if got, present := bedrock[key]; present {
					t.Errorf("bedrock.%s = %v, want it unset", key, got)
				}
			}
		})
	}
}

func TestEffectiveBedrockTransportFailsClosed(t *testing.T) {
	tests := []struct {
		name      string
		configMap map[string]any
		wantInErr string
	}{
		{
			name:      "unknown transport",
			configMap: map[string]any{"bedrock": map[string]any{"transport": "nether_net"}},
			wantInErr: "bedrock.transport",
		},
		{
			name:      "webrtc port collides with raknet",
			configMap: map[string]any{"bedrock": map[string]any{"transport": "both", "webrtc-port": 19132}},
			wantInErr: "bedrock.webrtc-port",
		},
		{
			name:      "no room for a derived webrtc port",
			configMap: map[string]any{"bedrock": map[string]any{"port": 65535}},
			wantInErr: "bedrock.webrtc-port",
		},
		{
			name:      "bedrock node is not a mapping",
			configMap: map[string]any{"bedrock": "both"},
			wantInErr: "must be a mapping",
		},
		{
			name:      "unparseable port",
			configMap: map[string]any{"bedrock": map[string]any{"port": "soon"}},
			wantInErr: "cannot read",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := EffectiveBedrockTransport(tt.configMap); err == nil {
				t.Fatalf("EffectiveBedrockTransport() error = nil, want an error naming %q", tt.wantInErr)
			} else if !strings.Contains(err.Error(), tt.wantInErr) {
				t.Errorf("EffectiveBedrockTransport() error = %v, want it to name %q", err, tt.wantInErr)
			}
		})
	}
}

// TestEffectiveBedrockTransportDoesNotMutateInput guards the copy: Gate compares
// the configured override map across a config reload, so rendering the contract
// must not rewrite the operator's map in place.
func TestEffectiveBedrockTransportDoesNotMutateInput(t *testing.T) {
	operator := map[string]any{
		"bedrock": map[string]any{"port": 19200},
	}
	if _, err := EffectiveBedrockTransport(operator); err != nil {
		t.Fatalf("EffectiveBedrockTransport() error = %v", err)
	}

	bedrock := operator["bedrock"].(map[string]any)
	if _, present := bedrock["transport"]; present {
		t.Error("input map gained bedrock.transport; the operator's overrides must not be rewritten")
	}
	if _, present := bedrock["webrtc-port"]; present {
		t.Error("input map gained bedrock.webrtc-port; the operator's overrides must not be rewritten")
	}
}

func TestReadBedrockTransportSettingsDefaults(t *testing.T) {
	settings, ok := ReadBedrockTransportSettings(map[string]any{})
	if !ok {
		t.Fatal("ReadBedrockTransportSettings() ok = false for an empty config")
	}
	if settings.Address != DefaultBedrockAddress || settings.Port != DefaultBedrockPort {
		t.Errorf("defaults = %s:%d, want %s:%d",
			settings.Address, settings.Port, DefaultBedrockAddress, DefaultBedrockPort)
	}
	if settings.Transport != "" {
		t.Errorf("Transport = %q, want empty (unset in the input)", settings.Transport)
	}
}

func TestReadBedrockTransportSettingsReadsSignaling(t *testing.T) {
	settings, ok := ReadBedrockTransportSettings(map[string]any{
		"bedrock": map[string]any{
			"address":     "127.0.0.1",
			"port":        "19200",
			"webrtc-port": 19201,
			"signaling": map[string]any{
				"mode": "nxs",
				"port": 19202,
			},
		},
	})
	if !ok {
		t.Fatal("ReadBedrockTransportSettings() ok = false")
	}
	if settings.Address != "127.0.0.1" || settings.Port != 19200 {
		t.Errorf("address/port = %s:%d, want 127.0.0.1:19200", settings.Address, settings.Port)
	}
	if settings.WebRTCPort != 19201 {
		t.Errorf("WebRTCPort = %d, want 19201", settings.WebRTCPort)
	}
	if settings.SignalingMode != "nxs" || settings.SignalingPort != 19202 {
		t.Errorf("signaling = %s:%d, want nxs:19202", settings.SignalingMode, settings.SignalingPort)
	}
}

// TestParseBedrockPortAcceptsJSONNumbers guards the encoding/json path: Gate's
// HTTP config API decodes with UseNumber, so a merge patch delivers ports as
// json.Number and a decoder that only knew int/float64 would report the
// operator's own port as unreadable and fail the render.
func TestParseBedrockPortAcceptsJSONNumbers(t *testing.T) {
	tests := []struct {
		raw   any
		want  int
		valid bool
	}{
		{raw: json.Number("19200"), want: 19200, valid: true},
		{raw: json.Number("0"), valid: false},
		{raw: json.Number("70000"), valid: false},
		{raw: json.Number("soon"), valid: false},
	}
	for _, tt := range tests {
		got, ok := ParseBedrockPort(tt.raw)
		if ok != tt.valid {
			t.Errorf("ParseBedrockPort(%#v) ok = %v, want %v", tt.raw, ok, tt.valid)
			continue
		}
		if ok && got != tt.want {
			t.Errorf("ParseBedrockPort(%#v) = %d, want %d", tt.raw, got, tt.want)
		}
	}
}
