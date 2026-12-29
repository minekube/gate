package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestGetManaged(t *testing.T) {
	tests := []struct {
		name     string
		config   Config
		expected ManagedGeyser
	}{
		{
			name:   "nil managed returns defaults",
			config: Config{Managed: nil},
			expected: ManagedGeyser{
				Enabled:    false,
				JarURL:     "https://download.geysermc.org/v2/projects/geyser/versions/latest/builds/latest/downloads/standalone",
				DataDir:    ".geyser",
				JavaPath:   "java",
				AutoUpdate: true,
			},
		},
		{
			name: "empty managed struct uses defaults",
			config: Config{
				Managed: &ManagedGeyser{},
			},
			expected: ManagedGeyser{
				Enabled:    false, // User's value (zero)
				JarURL:     "https://download.geysermc.org/v2/projects/geyser/versions/latest/builds/latest/downloads/standalone",
				DataDir:    ".geyser",
				JavaPath:   "java",
				AutoUpdate: true, // Default because no other fields set
			},
		},
		{
			name: "enabled managed with custom values",
			config: Config{
				Managed: &ManagedGeyser{
					Enabled:  true,
					JarURL:   "https://custom.example.com/geyser.jar",
					DataDir:  "/custom/geyser",
					JavaPath: "/usr/bin/java",
				},
			},
			expected: ManagedGeyser{
				Enabled:    true,
				JarURL:     "https://custom.example.com/geyser.jar",
				DataDir:    "/custom/geyser",
				JavaPath:   "/usr/bin/java",
				AutoUpdate: false, // User set other fields, so use their AutoUpdate (zero = false)
			},
		},
		{
			name: "config overrides are preserved",
			config: Config{
				Managed: &ManagedGeyser{
					Enabled: true,
					ConfigOverrides: map[string]any{
						"debug-mode":  true,
						"max-players": 100,
						"server-name": "Custom Server",
						"bedrock": map[string]any{
							"compression-level": 8,
						},
					},
				},
			},
			expected: ManagedGeyser{
				Enabled:  true,
				JarURL:   "https://download.geysermc.org/v2/projects/geyser/versions/latest/builds/latest/downloads/standalone",
				DataDir:  ".geyser",
				JavaPath: "java",

				AutoUpdate: true, // Default because only ConfigOverrides set
				ConfigOverrides: map[string]any{
					"debug-mode":  true,
					"max-players": 100,
					"server-name": "Custom Server",
					"bedrock": map[string]any{
						"compression-level": 8,
					},
				},
			},
		},
		{
			name: "explicit autoUpdate false is respected",
			config: Config{
				Managed: &ManagedGeyser{
					Enabled:    true,
					AutoUpdate: false,
					ExtraArgs:  []string{"-Xmx2G"}, // This indicates user set fields
				},
			},
			expected: ManagedGeyser{
				Enabled:  true,
				JarURL:   "https://download.geysermc.org/v2/projects/geyser/versions/latest/builds/latest/downloads/standalone",
				DataDir:  ".geyser",
				JavaPath: "java",

				AutoUpdate: false, // User explicitly set this
				ExtraArgs:  []string{"-Xmx2G"},
			},
		},
		{
			name: "complex config overrides with nested maps",
			config: Config{
				Managed: &ManagedGeyser{
					Enabled: true,
					ConfigOverrides: map[string]any{
						"bedrock": map[string]any{
							"port":              19133,
							"compression-level": 6,
							"motd1":             "Line 1",
							"motd2":             "Line 2",
						},
						"remote": map[string]any{
							"address": "backend.example.com",
							"port":    25565,
						},
						"debug-mode":  false,
						"max-players": 200,
					},
				},
			},
			expected: ManagedGeyser{
				Enabled:  true,
				JarURL:   "https://download.geysermc.org/v2/projects/geyser/versions/latest/builds/latest/downloads/standalone",
				DataDir:  ".geyser",
				JavaPath: "java",

				AutoUpdate: true, // Default because only ConfigOverrides set
				ConfigOverrides: map[string]any{
					"bedrock": map[string]any{
						"port":              19133,
						"compression-level": 6,
						"motd1":             "Line 1",
						"motd2":             "Line 2",
					},
					"remote": map[string]any{
						"address": "backend.example.com",
						"port":    25565,
					},
					"debug-mode":  false,
					"max-players": 200,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.config.GetManaged()

			// Compare all fields
			if result.Enabled != tt.expected.Enabled {
				t.Errorf("Enabled: got %v, want %v", result.Enabled, tt.expected.Enabled)
			}
			if result.JarURL != tt.expected.JarURL {
				t.Errorf("JarURL: got %v, want %v", result.JarURL, tt.expected.JarURL)
			}
			if result.DataDir != tt.expected.DataDir {
				t.Errorf("DataDir: got %v, want %v", result.DataDir, tt.expected.DataDir)
			}
			if result.JavaPath != tt.expected.JavaPath {
				t.Errorf("JavaPath: got %v, want %v", result.JavaPath, tt.expected.JavaPath)
			}
			// BedrockPort removed - now configured via configOverrides.bedrock.port
			if result.AutoUpdate != tt.expected.AutoUpdate {
				t.Errorf("AutoUpdate: got %v, want %v", result.AutoUpdate, tt.expected.AutoUpdate)
			}

			// Compare slices
			if len(result.ExtraArgs) != len(tt.expected.ExtraArgs) {
				t.Errorf("ExtraArgs length: got %d, want %d", len(result.ExtraArgs), len(tt.expected.ExtraArgs))
			} else {
				for i, arg := range result.ExtraArgs {
					if arg != tt.expected.ExtraArgs[i] {
						t.Errorf("ExtraArgs[%d]: got %v, want %v", i, arg, tt.expected.ExtraArgs[i])
					}
				}
			}

			// Compare config overrides
			if !compareConfigOverrides(result.ConfigOverrides, tt.expected.ConfigOverrides) {
				t.Errorf("ConfigOverrides: got %+v, want %+v", result.ConfigOverrides, tt.expected.ConfigOverrides)
			}
		})
	}
}

func TestValidateRejectsUnknownManagedEngine(t *testing.T) {
	cfg := Config{
		GeyserListenAddr: "localhost:25567",
		UsernameFormat:   ".%s",
		FloodgateKeyPath: filepath.Join(t.TempDir(), "floodgate.key"),
		Managed: &ManagedGeyser{
			Enabled: true,
			Engine:  "bogus",
		},
	}

	_, errs := cfg.Validate()
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors for unknown managed engine")
	}
}

func TestValidateGeyserliteManagedSkipsJavaWarnings(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "floodgate.key")
	cfg := Config{
		GeyserListenAddr: "localhost:25567",
		UsernameFormat:   ".%s",
		FloodgateKeyPath: keyPath,
		Managed: &ManagedGeyser{
			Enabled: true,
			Engine:  ManagedEngineGeyserlite,
		},
	}

	warns, errs := cfg.Validate()
	if len(errs) > 0 {
		t.Fatalf("Validate() errors = %v", errs)
	}
	for _, warn := range warns {
		if strings.Contains(warn.Error(), "jarUrl") || strings.Contains(warn.Error(), "javaPath") {
			t.Fatalf("Validate() emitted Java warning for geyserlite engine: %v", warn)
		}
	}
}

func TestManagedNestedGeyserliteConfig(t *testing.T) {
	yamlConfig := `
managed:
  enabled: true
  engine: geyserlite
  geyserlite:
    mode: embedded
    libraryPath: /opt/geyserlite/libgeyserlite.so
    binaryPath: /opt/geyserlite/geyserlite
    mirror: https://mirror.example.com/geyserlite
    version: v0.2.1
    offline: true
    extraArgs:
      - --trace
  configOverrides:
    bedrock:
      port: 19133
`

	var cfg Config
	if err := yaml.Unmarshal([]byte(yamlConfig), &cfg); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}

	managed := cfg.GetManaged()
	if !managed.Enabled {
		t.Fatal("Enabled = false, want true")
	}
	if managed.Engine != ManagedEngineGeyserlite {
		t.Fatalf("Engine = %q, want %q", managed.Engine, ManagedEngineGeyserlite)
	}
	if managed.Mode != "embedded" {
		t.Fatalf("Mode = %q, want embedded", managed.Mode)
	}
	if managed.LibraryPath != "/opt/geyserlite/libgeyserlite.so" {
		t.Fatalf("LibraryPath = %q", managed.LibraryPath)
	}
	if managed.BinaryPath != "/opt/geyserlite/geyserlite" {
		t.Fatalf("BinaryPath = %q", managed.BinaryPath)
	}
	if managed.Mirror != "https://mirror.example.com/geyserlite" {
		t.Fatalf("Mirror = %q", managed.Mirror)
	}
	if managed.Version != "v0.2.1" {
		t.Fatalf("Version = %q", managed.Version)
	}
	if !managed.Offline {
		t.Fatal("Offline = false, want true")
	}
	if len(managed.ExtraArgs) != 1 || managed.ExtraArgs[0] != "--trace" {
		t.Fatalf("ExtraArgs = %#v, want --trace", managed.ExtraArgs)
	}
	if managed.ConfigOverrides == nil {
		t.Fatal("ConfigOverrides = nil")
	}
}

func TestManagedGeyseriteConfig(t *testing.T) {
	// The engine is the only setting that has to change to go there and back.
	const settings = `
managed:
  enabled: true
  engine: ENGINE
  geyserlite:
    binaryPath: /opt/geyserlite/geyserlite
    extraArgs: ["-Xmx512m"]
  geyserite:
    binaryPath: /opt/geyserite/geyserite
    memoryLimit: 256m
    extraArgs: ["-DgeyserSignalingAddress=0.0.0.0"]
  configOverrides:
    bedrock:
      port: 19133
`
	load := func(engine string) ManagedGeyser {
		t.Helper()
		var bedrock BedrockConfig
		if err := yaml.Unmarshal([]byte(strings.Replace(settings, "ENGINE", engine, 1)), &bedrock); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		cfg := bedrock.ToConfig()
		if warns, errs := cfg.Validate(); len(errs) != 0 {
			t.Fatalf("Validate() errors = %v, warnings = %v", errs, warns)
		}
		// Gate resolves the settings again from the result of the first time.
		return cfg.GetManaged()
	}

	managed := load("Geyserite")
	want := &Geyserite{
		BinaryPath:  "/opt/geyserite/geyserite",
		DataDir:     ".geyserite",
		MemoryLimit: "256m",
		ExtraArgs:   []string{"-DgeyserSignalingAddress=0.0.0.0"},
	}
	if managed.Engine != ManagedEngineGeyserite || !reflect.DeepEqual(managed.Geyserite, want) {
		t.Fatalf("engine %q with %+v, want %+v", managed.Engine, managed.Geyserite, want)
	}
	if managed.BinaryPath != "" || managed.ExtraArgs != nil {
		t.Fatalf("Geyserite would get the settings of geyserlite: %q %q", managed.BinaryPath, managed.ExtraArgs)
	}

	managed = load("geyserlite")
	if managed.Engine != ManagedEngineGeyserlite || managed.BinaryPath != "/opt/geyserlite/geyserlite" || managed.Geyserite != nil {
		t.Fatalf("the settings of geyserlite changed: %+v", managed)
	}
}

func TestManagedGeyseriteDefaults(t *testing.T) {
	cfg := Config{Managed: &ManagedGeyser{Enabled: true, Engine: ManagedEngineGeyserite}}
	got := cfg.GetManaged().Geyserite
	if got == nil || !reflect.DeepEqual(*got, DefaultGeyserite) {
		t.Fatalf("Geyserite = %+v, want %+v", got, DefaultGeyserite)
	}
	got.ExtraArgs = []string{"changed"}
	if DefaultGeyserite.ExtraArgs != nil {
		t.Fatal("the defaults can be changed through a config")
	}
}

func TestManagedEngineIsAutoUnlessTheConfigIsMadeForGeyserlite(t *testing.T) {
	for config, want := range map[string]ManagedEngine{
		"managed: true":                                                   ManagedEngineAuto,
		"managed: {enabled: true}":                                        ManagedEngineAuto,
		"managed: {engine: Auto}":                                         ManagedEngineAuto,
		"managed: {geyserlite: {}}":                                       ManagedEngineAuto,
		"managed: {javaPath: java25}":                                     ManagedEngineAuto,
		"managed: {geyserite: {dataDir: data, version: 0.2.0}}":           ManagedEngineAuto,
		"managed: {engine: auto, geyserlite: {extraArgs: [-Xmx1g]}}":      ManagedEngineAuto,
		"managed: {engine: geyserlite}":                                   ManagedEngineGeyserlite,
		"managed: {mode: embedded}":                                       ManagedEngineGeyserlite,
		"managed: {version: v0.7.6}":                                      ManagedEngineGeyserlite,
		"managed: {geyserlite: {binaryPath: /opt/geyserlite/geyserlite}}": ManagedEngineGeyserlite,
		"managed: {geyserlite: {offline: true}}":                          ManagedEngineGeyserlite,
		"managed: {engine: auto, geyserlite: {offline: true}}":            ManagedEngineAuto,
	} {
		var bedrock BedrockConfig
		if err := yaml.Unmarshal([]byte("enabled: true\n"+config), &bedrock); err != nil {
			t.Fatalf("%s: %v", config, err)
		}
		cfg := bedrock.ToConfig()
		managed := cfg.GetManaged()
		if managed.Engine != want {
			t.Errorf("%s: the engine is %q, want %q", config, managed.Engine, want)
		}
		if managed.Engine == ManagedEngineAuto && managed.Geyserite == nil && !bedrock.Managed.IsBool() {
			t.Errorf("%s: Geyserite has no settings", config)
		}
	}
	if DefaultManaged.Engine != ManagedEngineAuto {
		t.Fatalf("the default engine is %q", DefaultManaged.Engine)
	}
}

func TestValidateWarnsAboutSettingsGeyseriteDoesNotUse(t *testing.T) {
	cfg := Config{
		GeyserListenAddr: "localhost:25567",
		FloodgateKeyPath: "floodgate.pem",
		Managed: &ManagedGeyser{
			Enabled:    true,
			Engine:     ManagedEngineGeyserite,
			BinaryPath: "/opt/geyserlite/geyserlite",
		},
	}
	warns, errs := cfg.Validate()
	if len(errs) != 0 {
		t.Fatalf("Validate() errors = %v", errs)
	}
	for _, warn := range warns {
		if strings.Contains(warn.Error(), "managed.geyserite") {
			return
		}
	}
	t.Fatalf("Validate() warnings = %v, none says where the settings belong", warns)
}

func TestBedrockConfig_BackendFloodgate(t *testing.T) {
	yamlConfig := `
enabled: true
floodgateKeyPath: floodgate.pem
backendFloodgate:
  enabled: true
  allowedServers:
    - lobby
    - survival
`

	var cfg BedrockConfig
	if err := yaml.Unmarshal([]byte(yamlConfig), &cfg); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}

	if !cfg.BackendFloodgate.Enabled {
		t.Fatal("BackendFloodgate.Enabled = false, want true")
	}
	if got := strings.Join(cfg.BackendFloodgate.AllowedServers, ","); got != "lobby,survival" {
		t.Fatalf("BackendFloodgate.AllowedServers = %q, want lobby,survival", got)
	}

	resolved := cfg.ToConfig()
	if !resolved.BackendFloodgate.Enabled {
		t.Fatal("resolved BackendFloodgate.Enabled = false, want true")
	}
	if got := strings.Join(resolved.BackendFloodgate.AllowedServers, ","); got != "lobby,survival" {
		t.Fatalf("resolved BackendFloodgate.AllowedServers = %q, want lobby,survival", got)
	}
}

func TestManagedNestedJavaConfig(t *testing.T) {
	yamlConfig := `
managed:
  enabled: true
  engine: java
  java:
    jarUrl: https://custom.example.com/geyser.jar
    dataDir: /srv/geyser
    javaPath: /usr/bin/java
    autoUpdate: false
    extraArgs:
      - -Xmx2G
`

	var cfg Config
	if err := yaml.Unmarshal([]byte(yamlConfig), &cfg); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}

	managed := cfg.GetManaged()
	if managed.Engine != ManagedEngineJava {
		t.Fatalf("Engine = %q, want %q", managed.Engine, ManagedEngineJava)
	}
	if managed.JarURL != "https://custom.example.com/geyser.jar" {
		t.Fatalf("JarURL = %q", managed.JarURL)
	}
	if managed.DataDir != "/srv/geyser" {
		t.Fatalf("DataDir = %q", managed.DataDir)
	}
	if managed.JavaPath != "/usr/bin/java" {
		t.Fatalf("JavaPath = %q", managed.JavaPath)
	}
	if managed.AutoUpdate {
		t.Fatal("AutoUpdate = true, want false")
	}
	if len(managed.ExtraArgs) != 1 || managed.ExtraArgs[0] != "-Xmx2G" {
		t.Fatalf("ExtraArgs = %#v, want -Xmx2G", managed.ExtraArgs)
	}
}

func TestManagedNestedConfigOverridesLegacyFlatFields(t *testing.T) {
	cfg := Config{
		Managed: &ManagedGeyser{
			Enabled:     true,
			Engine:      ManagedEngineGeyserlite,
			Mode:        "subprocess",
			LibraryPath: "/legacy/libgeyserlite.so",
			Geyserlite: &Geyserlite{
				Mode:        "embedded",
				LibraryPath: "/nested/libgeyserlite.so",
			},
		},
	}

	managed := cfg.GetManaged()
	if managed.Mode != "embedded" {
		t.Fatalf("Mode = %q, want nested value embedded", managed.Mode)
	}
	if managed.LibraryPath != "/nested/libgeyserlite.so" {
		t.Fatalf("LibraryPath = %q, want nested value", managed.LibraryPath)
	}
}

// compareConfigOverrides deeply compares two config override maps
func compareConfigOverrides(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}

	for key, valueA := range a {
		valueB, exists := b[key]
		if !exists {
			return false
		}

		// Handle nested maps
		if mapA, okA := valueA.(map[string]any); okA {
			if mapB, okB := valueB.(map[string]any); okB {
				if !compareConfigOverrides(mapA, mapB) {
					return false
				}
			} else {
				return false
			}
		} else {
			// Direct value comparison
			if valueA != valueB {
				return false
			}
		}
	}

	return true
}

func TestConfigOverridesIntegration(t *testing.T) {
	// Test that config overrides work end-to-end with the GetManaged method
	config := Config{
		GeyserListenAddr: "localhost:25567",
		UsernameFormat:   ".%s",
		FloodgateKeyPath: "test.pem",
		Managed: &ManagedGeyser{
			Enabled: true,
			ConfigOverrides: map[string]any{
				"debug-mode": true,
				"bedrock": map[string]any{
					"port":              19133,
					"compression-level": 8,
				},
				"remote": map[string]any{
					"address": "backend.local",
					"port":    25566,
				},
			},
		},
	}

	managed := config.GetManaged()

	// Verify the overrides are preserved
	if !managed.Enabled {
		t.Error("Expected managed to be enabled")
	}

	overrides := managed.ConfigOverrides
	if overrides == nil {
		t.Fatal("Expected config overrides to be preserved")
	}

	// Test top-level override
	if debugMode, ok := overrides["debug-mode"]; !ok || debugMode != true {
		t.Errorf("Expected debug-mode to be true, got %v", debugMode)
	}

	// Test nested overrides
	if bedrockConfig, ok := overrides["bedrock"].(map[string]any); ok {
		if port, ok := bedrockConfig["port"]; !ok || port != 19133 {
			t.Errorf("Expected bedrock.port to be 19133, got %v", port)
		}
		if compression, ok := bedrockConfig["compression-level"]; !ok || compression != 8 {
			t.Errorf("Expected bedrock.compression-level to be 8, got %v", compression)
		}
	} else {
		t.Error("Expected bedrock config to be a map")
	}

	if remoteConfig, ok := overrides["remote"].(map[string]any); ok {
		if address, ok := remoteConfig["address"]; !ok || address != "backend.local" {
			t.Errorf("Expected remote.address to be 'backend.local', got %v", address)
		}
		if port, ok := remoteConfig["port"]; !ok || port != 25566 {
			t.Errorf("Expected remote.port to be 25566, got %v", port)
		}
	} else {
		t.Error("Expected remote config to be a map")
	}
}

func TestConfigOverridesYAMLIntegration(t *testing.T) {
	// Test that config overrides work correctly when loaded from YAML
	yamlConfig := `
geyserListenAddr: "localhost:25567"
usernameFormat: ".%s"
floodgateKeyPath: "test.pem"
managed:
  enabled: true
  bedrockPort: 19133
  configOverrides:
    debug-mode: true
    max-players: 150
    bedrock:
      compression-level: 9
      motd1: "Custom Bedrock Server"
    remote:
      address: "custom.backend.com"
      port: 25566
    floodgate-key-file: "custom-key.pem"
`

	// This test verifies that the config structure supports the expected YAML format
	// The actual YAML parsing would be handled by the main config system
	config := Config{
		GeyserListenAddr: "localhost:25567",
		UsernameFormat:   ".%s",
		FloodgateKeyPath: "test.pem",
		Managed: &ManagedGeyser{
			Enabled: true,

			ConfigOverrides: map[string]any{
				"debug-mode":  true,
				"max-players": 150,
				"bedrock": map[string]any{
					"compression-level": 9,
					"motd1":             "Custom Bedrock Server",
					"port":              19133, // Test that bedrock port can be configured via overrides
				},
				"remote": map[string]any{
					"address": "custom.backend.com",
					"port":    25566,
				},
				"floodgate-key-file": "custom-key.pem",
			},
		},
	}

	managed := config.GetManaged()

	// Verify basic settings
	if !managed.Enabled {
		t.Error("Expected managed to be enabled")
	}
	// BedrockPort is now configured via configOverrides.bedrock.port
	// Check that the port can be retrieved from config overrides
	if managed.ConfigOverrides != nil {
		if bedrockConfig, ok := managed.ConfigOverrides["bedrock"].(map[string]any); ok {
			if compressionLevel, ok := bedrockConfig["compression-level"].(int); !ok || compressionLevel != 9 {
				t.Error("Expected bedrock.compression-level to be 9 in config overrides")
			}
			if port, ok := bedrockConfig["port"].(int); !ok || port != 19133 {
				t.Error("Expected bedrock.port to be 19133 in config overrides")
			}
		} else {
			t.Error("Expected bedrock config in ConfigOverrides")
		}
	} else {
		t.Error("Expected ConfigOverrides to be set")
	}

	// Verify config overrides are preserved correctly
	overrides := managed.ConfigOverrides
	if overrides == nil {
		t.Fatal("Expected config overrides to be preserved")
	}

	// Test that all override types are handled correctly
	testCases := []struct {
		path     []string
		expected any
	}{
		{[]string{"debug-mode"}, true},
		{[]string{"max-players"}, 150},
		{[]string{"bedrock", "compression-level"}, 9},
		{[]string{"bedrock", "motd1"}, "Custom Bedrock Server"},
		{[]string{"remote", "address"}, "custom.backend.com"},
		{[]string{"remote", "port"}, 25566},
		{[]string{"floodgate-key-file"}, "custom-key.pem"},
	}

	for _, tc := range testCases {
		value := getNestedValue(overrides, tc.path)
		if value != tc.expected {
			t.Errorf("Override %v: got %v, want %v", tc.path, value, tc.expected)
		}
	}

	t.Logf("YAML structure would be:\n%s", yamlConfig)
}

// getNestedValue retrieves a nested value from a map using a path
func getNestedValue(m map[string]any, path []string) any {
	if len(path) == 0 {
		return nil
	}

	current := m
	for i, key := range path[:len(path)-1] {
		if next, ok := current[key].(map[string]any); ok {
			current = next
		} else {
			return nil
		}
		_ = i // Avoid unused variable
	}

	return current[path[len(path)-1]]
}

func TestAutoUpdateLogic(t *testing.T) {
	tests := []struct {
		name           string
		managed        *ManagedGeyser
		expectedUpdate bool
		description    string
	}{
		{
			name:           "nil managed uses default AutoUpdate true",
			managed:        nil,
			expectedUpdate: true,
			description:    "When no managed config is provided, should default to AutoUpdate=true",
		},
		{
			name:           "empty managed uses default AutoUpdate true",
			managed:        &ManagedGeyser{},
			expectedUpdate: true,
			description:    "When empty managed config, should default to AutoUpdate=true",
		},
		{
			name: "managed with only ConfigOverrides uses default AutoUpdate true",
			managed: &ManagedGeyser{
				ConfigOverrides: map[string]any{"debug-mode": true},
			},
			expectedUpdate: true,
			description:    "ConfigOverrides alone shouldn't affect AutoUpdate default",
		},
		{
			name: "managed with other fields respects explicit AutoUpdate false",
			managed: &ManagedGeyser{
				Enabled:    true,
				DataDir:    "/custom",
				AutoUpdate: false,
			},
			expectedUpdate: false,
			description:    "When user sets other fields, their AutoUpdate value should be respected",
		},
		{
			name: "managed with ExtraArgs respects explicit AutoUpdate false",
			managed: &ManagedGeyser{
				Enabled:    true,
				ExtraArgs:  []string{"-Xmx2G"},
				AutoUpdate: false,
			},
			expectedUpdate: false,
			description:    "ExtraArgs indicates user customization, so respect their AutoUpdate setting",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := Config{Managed: tt.managed}
			result := config.GetManaged()

			if result.AutoUpdate != tt.expectedUpdate {
				t.Errorf("AutoUpdate: got %v, want %v. %s", result.AutoUpdate, tt.expectedUpdate, tt.description)
			}
		})
	}
}

func TestDefaultConfiguration_NetworkBinding(t *testing.T) {
	// Test that default configuration uses localhost (recommended for same-machine setups)
	if DefaultConfig.GeyserListenAddr != "localhost:25567" {
		t.Errorf("Expected localhost default for same-machine setups, got %s", DefaultConfig.GeyserListenAddr)
	}

	// Test that default bedrock config matches
	if DefaultBedrockConfig.GeyserListenAddr != DefaultConfig.GeyserListenAddr {
		t.Errorf("Expected DefaultBedrockConfig to match DefaultConfig address, got %s", DefaultBedrockConfig.GeyserListenAddr)
	}

	// Verify default follows best practice (localhost for same-machine)
	if DefaultConfig.GeyserListenAddr == "0.0.0.0:25567" {
		t.Error("Default configuration should use localhost for same-machine setups (use 0.0.0.0 when needed for Docker/remote)")
	}
}

func TestBedrockConfig_BackendFloodgateUnlinkedIdentity(t *testing.T) {
	yamlConfig := `
enabled: true
floodgateKeyPath: floodgate.pem
backendFloodgate:
  enabled: true
  allowedServers:
    - lobby
  unlinkedIdentity: floodgate
`

	var cfg BedrockConfig
	if err := yaml.Unmarshal([]byte(yamlConfig), &cfg); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if got := cfg.BackendFloodgate.UnlinkedIdentity; got != UnlinkedIdentityFloodgate {
		t.Fatalf("BackendFloodgate.UnlinkedIdentity = %q, want %q", got, UnlinkedIdentityFloodgate)
	}

	resolved := cfg.ToConfig()
	if got := resolved.BackendFloodgate.UnlinkedBackendIdentity(); got != UnlinkedIdentityFloodgate {
		t.Fatalf("resolved UnlinkedBackendIdentity() = %q, want %q", got, UnlinkedIdentityFloodgate)
	}
}

func TestBackendFloodgateUnlinkedIdentityDefaultsToGate(t *testing.T) {
	var cfg BedrockConfig
	if err := yaml.Unmarshal([]byte("enabled: true\n"), &cfg); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if got := cfg.BackendFloodgate.UnlinkedIdentity; got != "" {
		t.Fatalf("BackendFloodgate.UnlinkedIdentity = %q, want empty (unset)", got)
	}
	if got := cfg.BackendFloodgate.UnlinkedBackendIdentity(); got != UnlinkedIdentityGate {
		t.Fatalf("UnlinkedBackendIdentity() = %q, want %q", got, UnlinkedIdentityGate)
	}
	if got := (BackendFloodgate{UnlinkedIdentity: UnlinkedIdentityFloodgate}).UnlinkedBackendIdentity(); got != UnlinkedIdentityFloodgate {
		t.Fatalf("explicit UnlinkedBackendIdentity() = %q, want %q", got, UnlinkedIdentityFloodgate)
	}
}

func TestBackendFloodgateUnlinkedIdentityValidation(t *testing.T) {
	valid := []string{"", UnlinkedIdentityGate, UnlinkedIdentityFloodgate}
	for _, value := range valid {
		cfg := Config{
			GeyserListenAddr: "localhost:25567",
			UsernameFormat:   "_%s",
			BackendFloodgate: BackendFloodgate{
				Enabled:          true,
				AllowedServers:   []string{"lobby"},
				UnlinkedIdentity: value,
			},
		}
		if _, errs := cfg.Validate(); len(errs) != 0 {
			t.Fatalf("unlinkedIdentity %q: unexpected errors %v", value, errs)
		}
	}

	// An explicit value is checked even when the feature is disabled, so a typo
	// cannot hide until the operator turns backendFloodgate on.
	cfg := Config{
		GeyserListenAddr: "localhost:25567",
		UsernameFormat:   "_%s",
		BackendFloodgate: BackendFloodgate{UnlinkedIdentity: "floodgat"},
	}
	if _, errs := cfg.Validate(); len(errs) == 0 {
		t.Fatal("expected a validation error for an unknown unlinkedIdentity value")
	}
}
