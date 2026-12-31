package gate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/gate/config"
)

// TestLoadConfigDefaultDurations loads a config without any timeout, as
// config-simple.yml is. The defaults pass through JSON on the way, which once
// turned 5 seconds into 57 days.
func TestLoadConfigDefaultDurations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte("config:\n  bind: 127.0.0.1:25577\n"), 0o644))
	v := viper.New()
	v.SetConfigFile(path)
	cfg, err := LoadConfig(v)
	require.NoError(t, err)

	want := config.DefaultConfig.Config
	require.Equal(t, want.ConnectionTimeout, cfg.Config.ConnectionTimeout)
	require.Equal(t, want.ReadTimeout, cfg.Config.ReadTimeout)
	require.Equal(t, want.WriteTimeout, cfg.Config.WriteTimeout)
	require.Equal(t, want.PacketLimiter, cfg.Config.PacketLimiter)
}
