package gate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	bedrockconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
	jconfig "go.minekube.com/gate/pkg/edition/java/config"
	liteconfig "go.minekube.com/gate/pkg/edition/java/lite/config"
	"go.minekube.com/gate/pkg/gate/config"
	"go.minekube.com/gate/pkg/util/configutil"
	"gopkg.in/yaml.v3"
)

func TestGateApplyLiveConfigPublishesOnlyValidatedLiteRouteSnapshot(t *testing.T) {
	initial := liveReloadConfig()
	g, err := New(Options{Config: initial})
	require.NoError(t, err)

	candidate := *initial
	candidate.Config.Lite.Routes = append([]liteconfig.Route(nil), initial.Config.Lite.Routes...)
	candidate.Config.Lite.Routes[0].CachePingTTL = configutil.Duration(time.Minute)

	result := g.ApplyLiveConfig(&candidate)
	require.True(t, result.Applied)
	require.True(t, result.CacheInvalidated)
	require.Equal(t, configutil.Duration(time.Minute), g.Java().Config().Lite.Routes[0].CachePingTTL)
}

func TestGateApplyLiveConfigOwnsPublishedRouteSnapshot(t *testing.T) {
	initial := liveReloadConfig()
	g, err := New(Options{Config: initial})
	require.NoError(t, err)

	candidate := *initial
	candidate.Config.Lite.Routes = append([]liteconfig.Route(nil), initial.Config.Lite.Routes...)
	candidate.Config.Lite.Routes[0].Host = append([]string(nil), initial.Config.Lite.Routes[0].Host...)
	candidate.Config.Lite.Routes[0].Backend = append([]string(nil), initial.Config.Lite.Routes[0].Backend...)
	candidate.Config.Lite.Routes[0].CachePingTTL = configutil.Duration(time.Minute)
	require.True(t, g.ApplyLiveConfig(&candidate).Applied)

	candidate.Config.Lite.Routes[0].Host[0] = "mutated.example.test"
	candidate.Config.Lite.Routes[0].Backend[0] = "mutated.example.test:25565"
	candidate.Config.Lite.Routes[0].CachePingTTL = configutil.Duration(2 * time.Minute)

	published := g.Java().Config().Lite.Routes[0]
	require.Equal(t, []string{"play.example.test"}, []string(published.Host))
	require.Equal(t, []string{"backend.example.test:25565"}, []string(published.Backend))
	require.Equal(t, configutil.Duration(time.Minute), published.CachePingTTL)
}

func TestGateApplyLiveConfigRejectsInvalidCandidateAndRetainsLastKnownGood(t *testing.T) {
	initial := liveReloadConfig()
	g, err := New(Options{Config: initial})
	require.NoError(t, err)

	candidate := *initial
	candidate.Config.Lite.Routes = []liteconfig.Route{{Host: []string{"play.example.test"}}}

	result := g.ApplyLiveConfig(&candidate)
	require.False(t, result.Applied)
	require.Equal(t, "invalid", result.Code)
	require.Equal(t, initial.Config.Lite.Routes, g.Java().Config().Lite.Routes)
}

func TestGateApplyLiveConfigRejectsUnsupportedChangesWithoutDisconnectingOrPublishing(t *testing.T) {
	initial := liveReloadConfig()
	g, err := New(Options{Config: initial})
	require.NoError(t, err)

	candidate := *initial
	candidate.Config.Bind = "127.0.0.1:25566"

	result := g.ApplyLiveConfig(&candidate)
	require.False(t, result.Applied)
	require.Equal(t, "unsupported", result.Code)
	require.Equal(t, initial.Config.Bind, g.Java().Config().Bind)
}

func TestGateApplyLiveConfigTreatsUnchangedCandidateAsNoOp(t *testing.T) {
	initial := liveReloadConfig()
	g, err := New(Options{Config: initial})
	require.NoError(t, err)

	result := g.ApplyLiveConfig(initial)
	require.True(t, result.Unchanged)
	require.False(t, result.Applied)
}

func TestGateApplyLiveConfigRejectsSemanticFailureAndConcurrentReadersNeverSeePartialConfig(t *testing.T) {
	initial := liveReloadConfig()
	g, err := New(Options{Config: initial})
	require.NoError(t, err)

	invalid := *initial
	invalid.Config.Lite.Routes = append([]liteconfig.Route(nil), initial.Config.Lite.Routes...)
	invalid.Config.Lite.Routes[0].Strategy = "not-a-strategy"
	require.Equal(t, "invalid", g.ApplyLiveConfig(&invalid).Code)

	var readers sync.WaitGroup
	for range 32 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for range 200 {
				cfg := g.Java().Config()
				require.NotEmpty(t, cfg.Lite.Routes)
				require.NotEmpty(t, cfg.Lite.Routes[0].Backend)
			}
		}()
	}
	for i := range 200 {
		candidate := *initial
		candidate.Config.Lite.Routes = append([]liteconfig.Route(nil), initial.Config.Lite.Routes...)
		candidate.Config.Lite.Routes[0].CachePingTTL = configutil.Duration(time.Duration(i+1) * time.Second)
		require.True(t, g.ApplyLiveConfig(&candidate).Applied)
	}
	readers.Wait()
}

func TestValidateConfigFileSyntaxRejectsPartialAndUnknownCandidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte("config:\n  lite: ["), 0o600))
	require.Error(t, validateConfigFileSyntax(path))

	require.NoError(t, os.WriteFile(path, []byte("config:\n  unknownOption: true\n"), 0o600))
	require.Error(t, validateConfigFileSyntax(path))
}

func TestNewConfigCandidateDoesNotMutateMutableDefaults(t *testing.T) {
	originalMotd := config.DefaultConfig.Config.Status.Motd
	originalShutdownReason := config.DefaultConfig.Config.ShutdownReason
	defer func() {
		config.DefaultConfig.Config.Status.Motd = originalMotd
		config.DefaultConfig.Config.ShutdownReason = originalShutdownReason
	}()

	config.DefaultConfig.Config.Status.Motd = &configutil.Component{}
	candidate := newConfigCandidate()
	before, err := json.Marshal(config.DefaultConfig.Config.Status.Motd)
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal([]byte("status:\n  motd: changed\n"), &candidate.Config))
	after, err := json.Marshal(config.DefaultConfig.Config.Status.Motd)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.NotSame(t, config.DefaultConfig.Config.Status.Motd, candidate.Config.Status.Motd)
	require.NotSame(t, config.DefaultConfig.Config.ShutdownReason, candidate.Config.ShutdownReason)
}

func TestDecodeConfigStrictRejectsUnknownBedrockFields(t *testing.T) {
	unknownFields := []string{
		"config:\n  bedrock:\n    unknownOption: true\n",
		"config:\n  bedrock:\n    managed:\n      enabled: true\n      unknownOption: true\n",
	}
	for _, content := range unknownFields {
		var candidate config.Config
		require.Error(t, decodeConfigStrict([]byte(content), ".yml", &candidate))
	}
}

func TestLoadLiveConfigCandidateRejectsInvalidFilesAndRecovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	v := viper.New()
	v.SetConfigFile(path)

	require.NoError(t, os.WriteFile(path, []byte("config:\n  lite: ["), 0o600))
	_, err := loadLiveConfigCandidate(v, path)
	require.Error(t, err)

	require.NoError(t, os.WriteFile(path, []byte("config:\n  unknownOption: true\n"), 0o600))
	_, err = loadLiveConfigCandidate(v, path)
	require.Error(t, err)

	require.NoError(t, os.WriteFile(path, []byte(`
config:
  lite:
    enabled: true
    routes:
      - host: play.example.test
        backend: backend.example.test:25565
        strategy: not-a-strategy
`), 0o600))
	semantic, err := loadLiveConfigCandidate(v, path)
	require.NoError(t, err)
	_, semanticErrors := semantic.Validate()
	require.NotEmpty(t, semanticErrors)

	require.NoError(t, os.WriteFile(path, []byte(`
config:
  lite:
    enabled: true
    routes:
      - host: play.example.test
        backend: backend.example.test:25565
        cachePingTTL: 45s
`), 0o600))
	recovered, err := loadLiveConfigCandidate(v, path)
	require.NoError(t, err)
	require.Equal(t, configutil.Duration(45*time.Second), recovered.Config.Lite.Routes[0].CachePingTTL)
}

func liveReloadConfig() *config.Config {
	c := config.DefaultConfig
	c.Config.Bind = "127.0.0.1:25565"
	c.Config.Lite.Enabled = true
	c.Config.Lite.Routes = []liteconfig.Route{{
		Host:         []string{"play.example.test"},
		Backend:      []string{"backend.example.test:25565"},
		CachePingTTL: configutil.Duration(30 * time.Second),
	}}
	return &c
}

// TestGateApplyLiveConfigRejectsBedrockChangesAsRestartRequired pins the
// documented truth in https://connect.minekube.com/gate/config/reload: the config file watcher
// applies only Lite routes and messages in an already-enabled Lite config, so a bedrock
// change - notably the backendFloodgate trust switch a support case hinged on -
// is rejected as restart-required and the running proxy keeps the old value.
func TestGateApplyLiveConfigRejectsBedrockChangesAsRestartRequired(t *testing.T) {
	initial := liveReloadConfig()
	initial.Config.Bedrock.Enabled = true
	initial.Config.Bedrock.GeyserListenAddr = "127.0.0.1:25566"
	initial.Config.Bedrock.UsernameFormat = ".%s"
	initial.Config.Bedrock.FloodgateKeyPath = filepath.Join(t.TempDir(), "floodgate.pem")
	require.NoError(t, os.WriteFile(initial.Config.Bedrock.FloodgateKeyPath, []byte("key"), 0o600))
	initial.Config.Servers = map[string]string{"lobby": "backend.example.test:25565"}
	initial.Config.Forwarding.Mode = jconfig.VelocityForwardingMode
	initial.Config.Bedrock.BackendFloodgate = bedrockconfig.BackendFloodgate{
		Enabled:        true,
		AllowedServers: []string{"lobby"},
	}
	_, errs := initial.Validate()
	require.Empty(t, errs, "the fixture must be a valid config, or the rejection would be 'invalid'")

	g, err := New(Options{Config: initial})
	require.NoError(t, err)

	// floodgateKeyPath must stay a readable file, otherwise the candidate is
	// rejected as "invalid" before the live-safe check is even reached.
	otherKeyPath := filepath.Join(t.TempDir(), "other.pem")
	require.NoError(t, os.WriteFile(otherKeyPath, []byte("key"), 0o600))

	tests := map[string]func(*config.Config){
		"backendFloodgate.enabled": func(c *config.Config) {
			c.Config.Bedrock.BackendFloodgate = bedrockconfig.BackendFloodgate{
				Enabled:        false,
				AllowedServers: []string{"lobby"},
			}
		},
		"backendFloodgate.allowedServers": func(c *config.Config) {
			c.Config.Bedrock.BackendFloodgate.AllowedServers = []string{"lobby", "survival"}
			c.Config.Servers["survival"] = "backend.example.test:25566"
		},
		"floodgateKeyPath": func(c *config.Config) {
			c.Config.Bedrock.FloodgateKeyPath = otherKeyPath
		},
		"geyserListenAddr": func(c *config.Config) {
			c.Config.Bedrock.GeyserListenAddr = "127.0.0.1:25567"
		},
		"usernameFormat": func(c *config.Config) {
			c.Config.Bedrock.UsernameFormat = "_%s"
		},
		"enabled": func(c *config.Config) {
			c.Config.Bedrock.Enabled = false
			c.Config.Bedrock.BackendFloodgate.Enabled = false
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			candidate := *initial
			mutate(&candidate)

			result := g.ApplyLiveConfig(&candidate)
			require.False(t, result.Applied, "a bedrock change must not be applied live")
			require.Equal(t, "unsupported", result.Code,
				"the watcher reports code %q, which its log line surfaces as reason=unsupported", result.Code)
			require.Equal(t, initial.Config.Bedrock, g.Java().Config().Bedrock,
				"the running bedrock config must stay at the last applied value")
		})
	}
}

func TestGateApplyLiveConfigAppliesLiteDisconnectMessages(t *testing.T) {
	initial := liveReloadConfig()
	g, err := New(Options{Config: initial})
	require.NoError(t, err)

	candidate := *initial
	candidate.Config.Lite.NoRouteMessage = &configutil.TextComponent{Content: "no route"}
	candidate.Config.Lite.NoBackendMessage = &configutil.TextComponent{Content: "offline"}
	result := g.ApplyLiveConfig(&candidate)
	require.True(t, result.Applied, result.Code)

	candidate.Config.Lite.NoRouteMessage.Content = "mutated"
	published := g.Java().Config().Lite
	require.Equal(t, "no route", published.NoRouteMessage.Content)
	require.Equal(t, "offline", published.NoBackendMessage.Content)

	removed := *initial
	require.True(t, g.ApplyLiveConfig(&removed).Applied)
	require.Nil(t, g.Java().Config().Lite.NoRouteMessage)
}
