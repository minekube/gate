//go:build managed_smoke

package geyser

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.minekube.com/gate/pkg/edition/bedrock/config"
)

// TestAutoManagedRunnerDownloadSmoke starts what `bedrock: true` starts on this
// machine, with the real releases.
func TestAutoManagedRunnerDownloadSmoke(t *testing.T) {
	t.Setenv("GEYSERLITE_BINARY", "")
	t.Setenv("GEYSERLITE_LIBRARY", "")
	// Nothing was downloaded before
	cache := t.TempDir()
	for _, name := range []string{"XDG_CACHE_HOME", "HOME", "LocalAppData"} {
		t.Setenv(name, cache)
	}

	keyPath := filepath.Join(t.TempDir(), "floodgate.key")
	if err := os.WriteFile(keyPath, []byte("0123456789abcdef"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	runner := newAutoManagedRunner(&config.Config{
		GeyserListenAddr: "127.0.0.1:25567",
		FloodgateKeyPath: keyPath,
		Managed: &config.ManagedGeyser{
			Enabled:   true,
			Engine:    config.ManagedEngineAuto,
			Geyserite: &config.Geyserite{DataDir: t.TempDir()},
			ConfigOverrides: map[string]any{
				"bedrock": map[string]any{"address": "127.0.0.1", "port": 19143},
			},
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	if err := runner.Start(ctx); err != nil {
		t.Fatalf("start managed bedrock: %v", err)
	}
	t.Cleanup(runner.Stop)
}
