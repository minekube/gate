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
	"go.minekube.com/gate/pkg/edition/bedrock/geyser/managed"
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
	port := unusedPort(t)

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

// Without an engine in the config, Gate starts whichever one the choice names, and
// passes everything on to it.
func TestAutoEngineRunsTheChosenOne(t *testing.T) {
	cfg := &config.Config{FloodgateKeyPath: filepath.Join(t.TempDir(), "floodgate.pem"), Managed: &config.ManagedGeyser{
		Enabled: true, Geyserite: &config.Geyserite{DataDir: t.TempDir()},
		ConfigOverrides: map[string]any{"bedrock": map[string]any{"address": "127.0.0.1", "port": unusedPort(t)}},
	}}
	runner, err := newManagedRunner(cfg)
	if err != nil {
		t.Fatal(err)
	}
	auto, ok := runner.(*autoManagedRunner)
	if !ok {
		t.Fatalf("newManagedRunner() = %T, want *autoManagedRunner", runner)
	}
	if err := auto.EnsureKey(context.Background()); err != nil {
		t.Fatal(err)
	}
	if auto.Done() != nil || auto.Err() != nil {
		t.Fatal("something runs before the start")
	}
	auto.Stop() // of a start that failed

	unavailable := errors.New("nothing to start")
	auto.choose = func(context.Context) (*config.Config, error) { return nil, unavailable }
	if err := auto.Start(context.Background()); !errors.Is(err, unavailable) {
		t.Fatalf("Start() error = %v, want the reason of the choice", err)
	}

	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for Geyserite is a shell script")
	}
	program := filepath.Join(t.TempDir(), "geyserite")
	script := "#!/bin/sh\n[ \"$1\" = --health ] && exit 0\ntrap 'exit 0' TERM\nwhile :; do sleep 0.05; done\n"
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	auto.choose = func(ctx context.Context) (*config.Config, error) {
		cfg.Managed.Geyserite.BinaryPath = program
		return managed.Choose(ctx, cfg, geyserliteAvailable)
	}
	if err := auto.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, ok := auto.runner().(*geyseriteManagedRunner); !ok {
		t.Fatalf("it runs %T, want Geyserite", auto.runner())
	}
	done := auto.Done()
	auto.Stop()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Geyserite still runs after Stop")
	}
}

// unusedPort returns a port that is free for UDP and TCP, as Bedrock needs both.
func unusedPort(t *testing.T) int {
	t.Helper()
	for range 20 {
		probe, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer probe.Close()
		tcp, err := net.Listen("tcp", probe.LocalAddr().String())
		if err != nil {
			continue
		}
		defer tcp.Close()
		return probe.LocalAddr().(*net.UDPAddr).Port
	}
	t.Fatal("no port is free for UDP and TCP")
	return 0
}
