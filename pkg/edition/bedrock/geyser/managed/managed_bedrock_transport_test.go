package managed

import (
	"os"
	"path/filepath"
	"testing"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
	"gopkg.in/yaml.v3"
)

// renderGeyserConfig renders the java engine's config.yml into a temp data dir
// and returns the parsed bedrock section plus the raw text.
func renderGeyserConfig(t *testing.T, overrides map[string]any) (map[string]any, string, error) {
	t.Helper()
	dataDir := t.TempDir()
	keyPath := filepath.Join(dataDir, "floodgate.pem")
	if err := os.WriteFile(keyPath, []byte("test-key"), 0o600); err != nil {
		t.Fatalf("failed to write key: %v", err)
	}

	r := &Runner{cfg: &bconfig.Config{
		GeyserListenAddr: "127.0.0.1:25567",
		FloodgateKeyPath: keyPath,
	}}
	configPath, err := r.writeGeyserConfig(bconfig.ManagedGeyser{
		DataDir:         dataDir,
		ConfigOverrides: overrides,
	})
	if err != nil {
		return nil, "", err
	}
	configBytes, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("failed to read config: %v", err)
	}
	var result map[string]any
	if err := yaml.Unmarshal(configBytes, &result); err != nil {
		t.Fatalf("failed to parse generated config:\n%s\n%v", configBytes, err)
	}
	bedrock, ok := result["bedrock"].(map[string]any)
	if !ok {
		t.Fatalf("generated config has no bedrock section:\n%s", configBytes)
	}
	return bedrock, string(configBytes), nil
}

// TestWriteGeyserConfigRendersBedrockTransport pins the transport contract for
// the java engine. Geyser's newest builds default to NetherNet-only, so a
// rendered config that leaves `transport` out serves no RakNet client at all -
// while the configured Bedrock UDP port still looks bound (NetherNet's WebRTC
// side takes it). The generated file must therefore be explicit.
func TestWriteGeyserConfigRendersBedrockTransport(t *testing.T) {
	bedrock, rendered, err := renderGeyserConfig(t, nil)
	if err != nil {
		t.Fatalf("writeGeyserConfig failed: %v", err)
	}

	if got := bedrock["transport"]; got != "both" {
		t.Errorf("bedrock.transport = %v, want \"both\" (Geyser's 26.70 default is NetherNet-only):\n%s",
			got, rendered)
	}
	if got := bedrock["port"]; got != 19132 {
		t.Errorf("bedrock.port = %v, want 19132:\n%s", got, rendered)
	}
	// `both` needs a WebRTC UDP port distinct from the RakNet one; Geyser
	// refuses to start NetherNet when they collide.
	if got := bedrock["webrtc-port"]; got != 19133 {
		t.Errorf("bedrock.webrtc-port = %v, want 19133 (bedrock.port + 1):\n%s", got, rendered)
	}
}

// TestWriteGeyserConfigDerivesWebRTCPortFromMergedBedrockPort guards the
// derivation input: the template hard-codes port 19132, but an operator can
// move it through configOverrides, and a WebRTC port derived from the template
// constant would then collide with RakNet on the operator's real port.
func TestWriteGeyserConfigDerivesWebRTCPortFromMergedBedrockPort(t *testing.T) {
	bedrock, rendered, err := renderGeyserConfig(t, map[string]any{
		"bedrock": map[string]any{"port": 19200},
	})
	if err != nil {
		t.Fatalf("writeGeyserConfig failed: %v", err)
	}

	if got := bedrock["port"]; got != 19200 {
		t.Fatalf("bedrock.port = %v, want the override 19200:\n%s", got, rendered)
	}
	if got := bedrock["transport"]; got != "both" {
		t.Errorf("bedrock.transport = %v, want \"both\":\n%s", got, rendered)
	}
	if got := bedrock["webrtc-port"]; got != 19201 {
		t.Errorf("bedrock.webrtc-port = %v, want 19201 (the overridden port + 1, not the template's 19132):\n%s",
			got, rendered)
	}
}

// TestWriteGeyserConfigKeepsOperatorTransportChoices keeps Gate's values
// subordinate to the operator's explicit ones, and never invents a WebRTC port
// for a transport that has no WebRTC side.
func TestWriteGeyserConfigKeepsOperatorTransportChoices(t *testing.T) {
	t.Run("explicit webrtc-port", func(t *testing.T) {
		bedrock, rendered, err := renderGeyserConfig(t, map[string]any{
			"bedrock": map[string]any{"webrtc-port": 19234},
		})
		if err != nil {
			t.Fatalf("writeGeyserConfig failed: %v", err)
		}
		if got := bedrock["webrtc-port"]; got != 19234 {
			t.Errorf("bedrock.webrtc-port = %v, want the override 19234:\n%s", got, rendered)
		}
	})

	t.Run("nethernet only", func(t *testing.T) {
		bedrock, rendered, err := renderGeyserConfig(t, map[string]any{
			"bedrock": map[string]any{"transport": "nethernet"},
		})
		if err != nil {
			t.Fatalf("writeGeyserConfig failed: %v", err)
		}
		if got := bedrock["transport"]; got != "nethernet" {
			t.Errorf("bedrock.transport = %v, want the override \"nethernet\":\n%s", got, rendered)
		}
		if got, ok := bedrock["webrtc-port"]; ok && got != 0 {
			t.Errorf("bedrock.webrtc-port = %v, want unset for NetherNet-only (Geyser falls back to port):\n%s",
				got, rendered)
		}
	})
}

// TestWriteGeyserConfigFailsClosedOnUnusableTransport is the other half of the
// contract: a value Gate can see is unusable must stop startup with an error,
// not render a runtime that comes up healthy and serves no current client.
func TestWriteGeyserConfigFailsClosedOnUnusableTransport(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]any
	}{
		{
			name:      "unknown transport",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "quic"}},
		},
		{
			name:      "webrtc collides with raknet",
			overrides: map[string]any{"bedrock": map[string]any{"webrtc-port": 19132}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := renderGeyserConfig(t, tt.overrides); err == nil {
				t.Fatal("writeGeyserConfig succeeded, want an error naming the unusable transport value")
			}
		})
	}
}
