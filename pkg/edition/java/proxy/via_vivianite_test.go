package proxy

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/util/loopback"
)

// The engine reserves its addresses while the runner still starts, and Gate only
// dials those that it has reserved for it.
func TestViaManagedRunnerRunsVivianite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for the program is a shell script")
	}
	program := filepath.Join(t.TempDir(), "vivianite")
	require.NoError(t, os.WriteFile(program, []byte(`#!/bin/sh
sed -E 's/.*"name":"([^"]*)".*"bind":"([^"]*)".*/INFO backend "\1": \2/' "$2" >&2
echo >&2
exec sleep 1000
`), 0o755))
	runner := newViaManagedRunner(&config.Config{
		Servers: map[string]string{"Lobby": "127.0.0.1:25566"},
		Via:     config.Via{Enabled: true, Engine: config.ViaEngineVivianite, BinaryPath: program},
	})
	started := make(chan error, 1)
	go func() { started <- runner.Start(context.Background()) }()
	select {
	case err := <-started:
		require.NoError(t, err)
	case <-time.After(20 * time.Second):
		t.Fatal("it waits for itself")
	}
	defer runner.Stop()
	alloc, err := loopback.Default()
	require.NoError(t, err)

	added, err := runner.AddBackend(context.Background(), NewServerInfo("session", mustParseAddr("127.0.0.1:25567")))
	require.NoError(t, err)
	require.True(t, added)
	var addresses []string
	for _, name := range []string{"lobby", "session"} {
		require.True(t, runner.backendEnabled(name))
		address, err := runner.BackendDialAddress(name)
		require.NoError(t, err)
		require.True(t, alloc.HandedOut(address), address)
		addresses = append(addresses, address)
	}
	require.NotEqual(t, addresses[0], addresses[1])
	require.NoError(t, runner.RemoveBackend(context.Background(), "session"))
	require.False(t, alloc.HandedOut(addresses[1]))
	runner.Stop()
	require.False(t, alloc.HandedOut(addresses[0]))
}

// What Gate says while it shuts down has to reach the players before their
// connections to the backends are gone, so only Stop ends the engine.
func TestViaRuntimeOutlivesTheContextOfItsStart(t *testing.T) {
	fake := &fakeViaRuntime{die: make(chan struct{})}
	runner := newViaManagedRunner(&config.Config{Via: config.Via{Enabled: true}})
	runner.newServer = func() (viaRuntime, error) { return fake, nil }
	ctx, cancel := context.WithCancel(context.Background())
	require.NoError(t, runner.Start(ctx))
	require.Eventually(t, fake.started.Load, time.Second, time.Millisecond)
	cancel()
	time.Sleep(50 * time.Millisecond)
	require.True(t, fake.started.Load())
	runner.Stop()
	require.False(t, fake.started.Load())
}
