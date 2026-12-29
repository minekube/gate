package geyser

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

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

// Geyserite has to be there for the farewell of Stop, also when all of Gate ends
// and its context goes first.
func TestGeyseriteEngineOutlivesItsContextUntilStop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for Geyserite is a shell script")
	}
	program := filepath.Join(t.TempDir(), "geyserite")
	script := "#!/bin/sh\n[ \"$1\" = --health ] && exit 0\ntouch running\ntrap 'rm running; exit 0' TERM\nwhile :; do sleep 0.05; done\n"
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	probe, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.LocalAddr().(*net.UDPAddr).Port
	_ = probe.Close()

	dataDir := filepath.Join(t.TempDir(), "data")
	runner := newGeyseriteManagedRunner(&config.Config{
		GeyserListenAddr: "localhost:25567",
		FloodgateKeyPath: filepath.Join(t.TempDir(), "floodgate.pem"),
		Managed: &config.ManagedGeyser{
			Enabled:   true,
			Engine:    config.ManagedEngineGeyserite,
			Geyserite: &config.Geyserite{BinaryPath: program, DataDir: dataDir},
			ConfigOverrides: map[string]any{"bedrock": map[string]any{
				"address": "127.0.0.1", "port": port,
			}},
		},
	})
	t.Cleanup(runner.Stop)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := runner.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	running := filepath.Join(dataDir, "running")

	cancel()
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(running); err != nil {
		t.Fatalf("Geyserite ended before Stop: %v", err)
	}
	runner.Stop()
	if _, err := os.Stat(running); !os.IsNotExist(err) {
		t.Fatalf("Geyserite still runs after Stop: %v", err)
	}
}
