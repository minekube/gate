package geyser

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"go.minekube.com/gate/pkg/edition/bedrock/config"
)

// Geyserite is a program of its own, so unlike geyserlite it also works in a
// Gate that is built for musl. This file has no build tag for that reason.
func TestGeyseriteEngineReportsAHeldBedrockPort(t *testing.T) {
	holder, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Close() })

	dataDir := filepath.Join(t.TempDir(), "data")
	runner, err := newManagedRunner(&config.Config{
		GeyserListenAddr: "localhost:25567",
		FloodgateKeyPath: filepath.Join(t.TempDir(), "floodgate.pem"),
		Managed: &config.ManagedGeyser{
			Enabled:   true,
			Engine:    config.ManagedEngineGeyserite,
			Geyserite: &config.Geyserite{BinaryPath: os.Args[0], DataDir: dataDir},
			ConfigOverrides: map[string]any{"bedrock": map[string]any{
				"address": "127.0.0.1", "port": holder.LocalAddr().(*net.UDPAddr).Port,
			}},
		},
	})
	if err != nil {
		t.Fatalf("newManagedRunner() error = %v", err)
	}
	if err := runner.EnsureKey(context.Background()); err != nil {
		t.Fatalf("EnsureKey() error = %v", err)
	}

	var unavailable *BedrockPortUnavailableError
	if err := runner.Start(context.Background()); !errors.As(err, &unavailable) {
		t.Fatalf("Start() error = %v, want the port that is in use", err)
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatal("Geyserite was started, although it can't get its port")
	}
	runner.Stop()
}
