package config

import (
	"strings"

	"gopkg.in/yaml.v3"

	"go.minekube.com/gate/pkg/util/configutil"
)

// DefaultConfig provides default settings for Bedrock Edition support.
// Bedrock support enables cross-play between Java and Bedrock players via:
// - Geyser: Protocol translator (Bedrock ↔ Java Edition)
// - Floodgate: Authentication system for offline Bedrock players
var DefaultConfig = Config{
	GeyserListenAddr: "localhost:25567", // TCP address where Gate listens for Geyser connections (localhost recommended)
	UsernameFormat:   "_%s",             // Prefix Bedrock usernames with a Java-compatible underscore
	FloodgateKeyPath: "floodgate.pem",   // Shared encryption key for Floodgate authentication
	Managed:          nil,               // Will use DefaultManaged when any managed field is specified
}

// DefaultBedrockConfig provides default settings for the flattened BedrockConfig structure.
var DefaultBedrockConfig = BedrockConfig{
	Enabled:          false,
	GeyserListenAddr: DefaultConfig.GeyserListenAddr,
	UsernameFormat:   DefaultConfig.UsernameFormat,
	FloodgateKeyPath: DefaultConfig.FloodgateKeyPath,
	Managed:          BoolOrManagedGeyser{},
}

// DefaultManaged provides default settings for managed Geyser.
var DefaultManaged = ManagedGeyser{
	Enabled:    false,
	Engine:     ManagedEngineAuto,
	JarURL:     "https://download.geysermc.org/v2/projects/geyser/versions/latest/builds/latest/downloads/standalone",
	DataDir:    ".geyser",
	JavaPath:   "java",
	AutoUpdate: true, // Always download if missing or update available
}

// DefaultGeyserite provides default settings for the Geyserite engine.
var DefaultGeyserite = Geyserite{
	DataDir: ".geyserite",
}

// ManagedEngine selects which managed Geyser implementation Gate starts.
type ManagedEngine string

const (
	// ManagedEngineAuto starts Geyserite, and geyserlite only while its newest
	// release already supports a newer Bedrock than the one of Geyserite.
	ManagedEngineAuto ManagedEngine = "auto"
	// ManagedEngineGeyserlite starts the native geyserlite integration.
	ManagedEngineGeyserlite ManagedEngine = "geyserlite"
	// ManagedEngineJava starts the current Java Geyser Standalone JAR runner.
	ManagedEngineJava ManagedEngine = "java"
	// ManagedEngineGeyserite starts Geyserite, a port of Geyser to Rust.
	ManagedEngineGeyserite ManagedEngine = "geyserite"
)

// Config configures Bedrock Edition support via Geyser protocol translation and Floodgate authentication.
// This enables cross-play between Java Edition and Bedrock Edition (mobile, console, Windows) players.
//
// Bedrock support requires a Geyser instance to translate between protocols. You can either:
// 1. Use managed mode (recommended): Gate automatically handles Geyser for you
// 2. Run external Geyser: You manage your own Geyser instance
type Config struct {
	// Gate ↔ Geyser connection settings
	GeyserListenAddr string `yaml:"geyserListenAddr,omitempty" json:"geyserListenAddr,omitempty"` // TCP address where Gate listens for Geyser connections

	// Bedrock player settings
	UsernameFormat string `yaml:"usernameFormat,omitempty" json:"usernameFormat,omitempty"` // Format for Bedrock player usernames to avoid conflicts with Java players (e.g., "_%s")
	// PreserveDotPrefix retains a leading dot for backends that accept it (e.g. Paper).
	// Other characters and the 16-character limit still follow Java username rules.
	PreserveDotPrefix bool `yaml:"preserveDotPrefix,omitempty" json:"preserveDotPrefix,omitempty"`

	// Floodgate authentication (enables offline Bedrock players)
	FloodgateKeyPath string `yaml:"floodgateKeyPath,omitempty" json:"floodgateKeyPath,omitempty"` // Path to Floodgate AES encryption key shared with backend servers

	// Managed Geyser (recommended): Gate automatically handles Geyser process
	Managed *ManagedGeyser `yaml:"managed,omitempty" json:"managed,omitempty"` // Automatic Geyser management and process control

	// Backend Floodgate compatibility re-emits verified Bedrock identity data to explicitly allowed Java backends.
	BackendFloodgate BackendFloodgate `yaml:"backendFloodgate,omitempty" json:"backendFloodgate,omitempty"`
}

// BackendFloodgate controls whether verified Bedrock identity data is forwarded
// to backend servers that run Floodgate-aware plugins.
type BackendFloodgate struct {
	Enabled        bool     `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	AllowedServers []string `yaml:"allowedServers,omitempty" json:"allowedServers,omitempty"`

	// UnlinkedIdentity selects the backend profile UUID Gate sends for a
	// Bedrock player with no linked Java account, while backendFloodgate is
	// enabled and forwarding.mode is velocity.
	//
	// "gate" (default, and what an empty value means) keeps Gate's
	// XUID-derived UUIDv5 - the identity Connect derives for the same XUID.
	// A backend Floodgate never derives it, so FloodgateApi#getPlayer(uuid)
	// and isFloodgatePlayer(uuid) miss for every unlinked player.
	//
	// "floodgate" uses Floodgate's own new UUID(0, xuid), so a backend
	// Floodgate resolves unlinked players and third-party plugins work
	// unchanged. The cost is identity parity: the same player then has a
	// different backend UUID than on any "gate"-identity deployment, and
	// different from the UUID Connect derives.
	UnlinkedIdentity string `yaml:"unlinkedIdentity,omitempty" json:"unlinkedIdentity,omitempty"`
}

const (
	// UnlinkedIdentityGate keeps Gate's XUID-derived UUIDv5 for unlinked
	// Bedrock players. This is the default and the identity Connect derives.
	UnlinkedIdentityGate = "gate"
	// UnlinkedIdentityFloodgate uses Floodgate's own new UUID(0, xuid) for
	// unlinked Bedrock players, so a backend Floodgate resolves them.
	UnlinkedIdentityFloodgate = "floodgate"
)

// UnlinkedBackendIdentity returns the configured identity for unlinked
// Bedrock players, normalizing the empty value to UnlinkedIdentityGate.
func (b BackendFloodgate) UnlinkedBackendIdentity() string {
	if b.UnlinkedIdentity == "" {
		return UnlinkedIdentityGate
	}
	return b.UnlinkedIdentity
}

// ManagedGeyser configures automatic Geyser management.
// When enabled, Gate automatically configures and starts the selected Geyser engine.
// This is the recommended approach for most users.
//
// Note: The Bedrock port (default 19132) should be configured via ConfigOverrides:
//
//	configOverrides:
//	  bedrock:
//	    port: 19133  # Custom Bedrock port
type ManagedGeyser struct {
	Enabled         bool           `yaml:"enabled,omitempty" json:"enabled,omitempty"`                 // Enable managed Geyser mode (Gate handles Geyser process)
	Engine          ManagedEngine  `yaml:"engine,omitempty" json:"engine,omitempty"`                   // Managed engine: "auto" (default), "geyserite", "geyserlite" or "java"
	Geyserlite      *Geyserlite    `yaml:"geyserlite,omitempty" json:"geyserlite,omitempty"`           // Geyserlite-specific managed settings
	Geyserite       *Geyserite     `yaml:"geyserite,omitempty" json:"geyserite,omitempty"`             // Geyserite-specific managed settings
	Java            *JavaGeyser    `yaml:"java,omitempty" json:"java,omitempty"`                       // Java Geyser Standalone-specific managed settings
	Mode            string         `yaml:"mode,omitempty" json:"mode,omitempty"`                       // Geyserlite mode: "subprocess" (default) or "embedded"
	JarURL          string         `yaml:"jarUrl,omitempty" json:"jarUrl,omitempty"`                   // Download URL for Geyser Standalone JAR
	DataDir         string         `yaml:"dataDir,omitempty" json:"dataDir,omitempty"`                 // Directory for JAR and runtime data
	JavaPath        string         `yaml:"javaPath,omitempty" json:"javaPath,omitempty"`               // Path to Java executable
	LibraryPath     string         `yaml:"libraryPath,omitempty" json:"libraryPath,omitempty"`         // Geyserlite shared library path for embedded mode
	BinaryPath      string         `yaml:"binaryPath,omitempty" json:"binaryPath,omitempty"`           // Geyserlite binary path for subprocess mode
	Mirror          string         `yaml:"mirror,omitempty" json:"mirror,omitempty"`                   // Geyserlite release mirror base URL
	Version         string         `yaml:"version,omitempty" json:"version,omitempty"`                 // Geyserlite release version for auto-download
	Offline         bool           `yaml:"offline,omitempty" json:"offline,omitempty"`                 // Disable geyserlite auto-download lookup
	AutoUpdate      bool           `yaml:"autoUpdate,omitempty" json:"autoUpdate,omitempty"`           // Download latest JAR on startup
	ExtraArgs       []string       `yaml:"extraArgs,omitempty" json:"extraArgs,omitempty"`             // Legacy additional process/JVM arguments
	ConfigOverrides map[string]any `yaml:"configOverrides,omitempty" json:"configOverrides,omitempty"` // Custom overrides for auto-generated Geyser config
}

// Geyserlite configures the native geyserlite managed engine.
type Geyserlite struct {
	Mode        string   `yaml:"mode,omitempty" json:"mode,omitempty"`               // "subprocess" (default) or "embedded"
	LibraryPath string   `yaml:"libraryPath,omitempty" json:"libraryPath,omitempty"` // Shared library path for embedded mode
	BinaryPath  string   `yaml:"binaryPath,omitempty" json:"binaryPath,omitempty"`   // Binary path for subprocess mode
	Mirror      string   `yaml:"mirror,omitempty" json:"mirror,omitempty"`           // Release mirror base URL
	Version     string   `yaml:"version,omitempty" json:"version,omitempty"`         // Release version for auto-download
	Offline     bool     `yaml:"offline,omitempty" json:"offline,omitempty"`         // Disable auto-download lookup
	ExtraArgs   []string `yaml:"extraArgs,omitempty" json:"extraArgs,omitempty"`     // Additional subprocess arguments
}

// Geyserite configures the Geyserite managed engine. It has no settings directly
// under managed: those belong to the older engines, whose binaries and JVM
// arguments mean nothing to Geyserite.
type Geyserite struct {
	BinaryPath  string   `yaml:"binaryPath,omitempty" json:"binaryPath,omitempty"`   // Program to start, a path or a name on PATH. Without it Gate downloads one
	Version     string   `yaml:"version,omitempty" json:"version,omitempty"`         // Release to download instead of the newest one
	DataDir     string   `yaml:"dataDir,omitempty" json:"dataDir,omitempty"`         // Directory for its config, cache, logs and the key NetherNet players trust
	MemoryLimit string   `yaml:"memoryLimit,omitempty" json:"memoryLimit,omitempty"` // How much memory it may plan with, such as "256m"
	ExtraArgs   []string `yaml:"extraArgs,omitempty" json:"extraArgs,omitempty"`     // Additional arguments
}

// JavaGeyser configures the Java Geyser Standalone managed engine.
type JavaGeyser struct {
	JarURL     string   `yaml:"jarUrl,omitempty" json:"jarUrl,omitempty"`         // Download URL for Geyser Standalone JAR
	DataDir    string   `yaml:"dataDir,omitempty" json:"dataDir,omitempty"`       // Directory for JAR and runtime data
	JavaPath   string   `yaml:"javaPath,omitempty" json:"javaPath,omitempty"`     // Path to Java executable
	AutoUpdate *bool    `yaml:"autoUpdate,omitempty" json:"autoUpdate,omitempty"` // Download latest JAR on startup
	ExtraArgs  []string `yaml:"extraArgs,omitempty" json:"extraArgs,omitempty"`   // Additional JVM arguments
}

// GetManaged returns the managed config with defaults applied.
// If managed is not configured (nil), returns DefaultManaged.
// If managed is configured, merges user values with defaults.
func (c *Config) GetManaged() ManagedGeyser {
	if c.Managed == nil {
		return DefaultManaged
	}

	managed := DefaultManaged // Start with defaults

	// Override with user-specified values (only non-zero values override defaults)
	managed.Enabled = c.Managed.Enabled // Always take user's enabled value
	applyManagedOverrides(&managed, c.Managed)

	return managed
}

// BedrockConfig is the main Bedrock configuration that can be embedded in other configs.
// It supports a flattened structure (no nested "config" key) and flexible managed configuration.
type BedrockConfig struct {
	Enabled bool `json:"enabled,omitempty" yaml:"enabled,omitempty"`

	// Flattened Bedrock configuration (removed nested config key)
	// Gate ↔ Geyser connection settings
	GeyserListenAddr string `yaml:"geyserListenAddr,omitempty" json:"geyserListenAddr,omitempty"`

	// Bedrock player settings
	UsernameFormat    string `yaml:"usernameFormat,omitempty" json:"usernameFormat,omitempty"`
	PreserveDotPrefix bool   `yaml:"preserveDotPrefix,omitempty" json:"preserveDotPrefix,omitempty"`

	// Floodgate authentication (enables offline Bedrock players)
	FloodgateKeyPath string `yaml:"floodgateKeyPath,omitempty" json:"floodgateKeyPath,omitempty"`

	// Managed Geyser (recommended): Gate automatically handles Geyser process
	// Can be either bool (true) or ManagedGeyser struct for advanced config
	Managed BoolOrManagedGeyser `yaml:"managed,omitempty" json:"managed,omitempty"`

	// Backend Floodgate compatibility re-emits verified Bedrock identity data to explicitly allowed Java backends.
	BackendFloodgate BackendFloodgate `yaml:"backendFloodgate,omitempty" json:"backendFloodgate,omitempty"`
}

// BoolOrManagedGeyser represents a field that can be either:
// - bool: true/false for simple enable/disable
// - ManagedGeyser: advanced managed configuration struct
type BoolOrManagedGeyser = configutil.BoolOrStruct[ManagedGeyser]

// Ensure BedrockConfig implements marshaling interfaces at compile time.
var (
	_ yaml.Unmarshaler = (*BedrockConfig)(nil)
)

// ToConfig converts the flattened BedrockConfig to the original Config structure
func (bc *BedrockConfig) ToConfig() Config {
	cfg := Config{
		GeyserListenAddr:  bc.GeyserListenAddr,
		UsernameFormat:    bc.UsernameFormat,
		PreserveDotPrefix: bc.PreserveDotPrefix,
		FloodgateKeyPath:  bc.FloodgateKeyPath,
		BackendFloodgate:  bc.BackendFloodgate,
	}

	// Apply defaults if empty
	if cfg.GeyserListenAddr == "" {
		cfg.GeyserListenAddr = DefaultConfig.GeyserListenAddr
	}
	if cfg.UsernameFormat == "" {
		cfg.UsernameFormat = DefaultConfig.UsernameFormat
	}
	if cfg.FloodgateKeyPath == "" {
		cfg.FloodgateKeyPath = DefaultConfig.FloodgateKeyPath
	}

	// Handle managed config
	if !bc.Managed.IsNil() {
		managed := bc.GetManagedConfig()
		cfg.Managed = &managed
	}

	return cfg
}

// GetManagedConfig returns the managed configuration, handling both bool and struct forms
func (bc *BedrockConfig) GetManagedConfig() ManagedGeyser {
	if bc.Managed.IsNil() {
		return DefaultManaged
	}

	// Handle managed: true (shorthand)
	if bc.Managed.IsBool() {
		if bc.Managed.BoolValue() {
			managed := DefaultManaged
			managed.Enabled = true
			return managed
		}
		return DefaultManaged
	}

	// Handle managed as actual ManagedGeyser struct
	managedStruct := bc.Managed.StructValue()

	// Start with defaults and apply user values using the original logic
	managed := DefaultManaged
	managed.Enabled = managedStruct.Enabled // Always take user's enabled value
	applyManagedOverrides(&managed, &managedStruct)

	return managed
}

func applyManagedOverrides(managed *ManagedGeyser, user *ManagedGeyser) {
	switch {
	case user.Engine != "":
		managed.Engine = normalizeManagedEngine(user.Engine)
	case user.setsUpGeyserlite():
		managed.Engine = ManagedEngineGeyserlite
	}
	if user.Mode != "" {
		managed.Mode = user.Mode
	}
	if user.JarURL != "" {
		managed.JarURL = user.JarURL
	}
	if user.DataDir != "" {
		managed.DataDir = user.DataDir
	}
	if user.JavaPath != "" {
		managed.JavaPath = user.JavaPath
	}
	if user.LibraryPath != "" {
		managed.LibraryPath = user.LibraryPath
	}
	if user.BinaryPath != "" {
		managed.BinaryPath = user.BinaryPath
	}
	if user.Mirror != "" {
		managed.Mirror = user.Mirror
	}
	if user.Version != "" {
		managed.Version = user.Version
	}
	managed.Offline = user.Offline
	// AutoUpdate: only override if user has non-zero ExtraArgs (indicating they set other fields)
	// This is a heuristic since we can't distinguish unset bool from explicit false
	if len(user.ExtraArgs) > 0 || user.JarURL != "" || user.DataDir != "" || user.JavaPath != "" {
		// User specified other fields, so they might have intentionally set AutoUpdate
		managed.AutoUpdate = user.AutoUpdate
	}
	// Otherwise keep default AutoUpdate = true

	if user.ExtraArgs != nil {
		managed.ExtraArgs = user.ExtraArgs
	}
	switch managed.Engine {
	case ManagedEngineJava:
		if user.Java != nil {
			applyJavaOverrides(managed, user.Java)
		}
	case ManagedEngineGeyserite:
		managed.Geyserite = geyseriteWithDefaults(user.Geyserite)
	case ManagedEngineAuto:
		managed.Geyserite = geyseriteWithDefaults(user.Geyserite)
		if user.Geyserlite != nil {
			applyGeyserliteOverrides(managed, user.Geyserlite)
		}
	default:
		if user.Geyserlite != nil {
			applyGeyserliteOverrides(managed, user.Geyserlite)
		}
	}
	if user.ConfigOverrides != nil {
		managed.ConfigOverrides = user.ConfigOverrides
	}
}

// setsUpGeyserlite tells whether the config says which geyserlite to run, or how.
// Such a config was made for it, from when it was the default, and keeps it.
func (m *ManagedGeyser) setsUpGeyserlite() bool {
	own := Geyserlite{
		Mode: m.Mode, LibraryPath: m.LibraryPath, BinaryPath: m.BinaryPath,
		Mirror: m.Mirror, Version: m.Version, Offline: m.Offline,
	}
	return own.isSetUp() || (m.Geyserlite != nil && m.Geyserlite.isSetUp())
}

func (g *Geyserlite) isSetUp() bool {
	return g.Mode != "" || g.LibraryPath != "" || g.BinaryPath != "" || g.Mirror != "" || g.Version != "" || g.Offline
}

func applyGeyserliteOverrides(managed *ManagedGeyser, user *Geyserlite) {
	if user.Mode != "" {
		managed.Mode = user.Mode
	}
	if user.LibraryPath != "" {
		managed.LibraryPath = user.LibraryPath
	}
	if user.BinaryPath != "" {
		managed.BinaryPath = user.BinaryPath
	}
	if user.Mirror != "" {
		managed.Mirror = user.Mirror
	}
	if user.Version != "" {
		managed.Version = user.Version
	}
	managed.Offline = user.Offline
	if user.ExtraArgs != nil {
		managed.ExtraArgs = user.ExtraArgs
	}
}

func geyseriteWithDefaults(user *Geyserite) *Geyserite {
	geyserite := DefaultGeyserite
	if user == nil {
		return &geyserite
	}
	if user.BinaryPath != "" {
		geyserite.BinaryPath = user.BinaryPath
	}
	geyserite.Version = user.Version
	if user.DataDir != "" {
		geyserite.DataDir = user.DataDir
	}
	geyserite.MemoryLimit = user.MemoryLimit
	geyserite.ExtraArgs = user.ExtraArgs
	return &geyserite
}

func applyJavaOverrides(managed *ManagedGeyser, user *JavaGeyser) {
	if user.JarURL != "" {
		managed.JarURL = user.JarURL
	}
	if user.DataDir != "" {
		managed.DataDir = user.DataDir
	}
	if user.JavaPath != "" {
		managed.JavaPath = user.JavaPath
	}
	if user.AutoUpdate != nil {
		managed.AutoUpdate = *user.AutoUpdate
	}
	if user.ExtraArgs != nil {
		managed.ExtraArgs = user.ExtraArgs
	}
}

// UnmarshalYAML implements custom YAML unmarshaling to handle managed: true shorthand
func (bc *BedrockConfig) UnmarshalYAML(node *yaml.Node) error {
	var enabled bool
	if err := node.Decode(&enabled); err == nil {
		*bc = DefaultBedrockConfig
		bc.Enabled = enabled
		if enabled {
			bc.Managed = configutil.NewBoolOrStructBool[ManagedGeyser](true)
		}
		return nil
	}

	// First unmarshal into a temporary structure
	type tempBedrockConfig BedrockConfig
	temp := &tempBedrockConfig{}

	if err := configutil.DecodeYAMLStrict(node, temp); err != nil {
		return err
	}

	*bc = BedrockConfig(*temp)

	// Handle managed: true shorthand - if managed is true, also set enabled to true
	if bc.Managed.IsBool() && bc.Managed.BoolValue() {
		bc.Enabled = true
	}

	return nil
}

func normalizeManagedEngine(engine ManagedEngine) ManagedEngine {
	switch ManagedEngine(strings.ToLower(string(engine))) {
	case "", ManagedEngineAuto:
		return ManagedEngineAuto
	case ManagedEngineGeyserlite:
		return ManagedEngineGeyserlite
	case ManagedEngineJava:
		return ManagedEngineJava
	case ManagedEngineGeyserite:
		return ManagedEngineGeyserite
	default:
		return engine
	}
}
