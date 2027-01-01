//go:build managed_smoke

package proxy

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/config"
)

// TestVivianiteDownloadSmoke starts what "via: {enabled: true}" starts on this
// machine, with the real releases or those at GATE_TEST_VIVIANITE_MIRROR.
func TestVivianiteDownloadSmoke(t *testing.T) {
	// Nothing was downloaded before
	cache := t.TempDir()
	for _, name := range []string{"XDG_CACHE_HOME", "HOME", "LocalAppData"} {
		t.Setenv(name, cache)
	}
	via := config.Via{Enabled: true}
	if mirror := os.Getenv("GATE_TEST_VIVIANITE_MIRROR"); mirror != "" {
		via.Engine, via.Mirror = config.ViaEngineVivianite, mirror
	}
	runner := newViaManagedRunner(&config.Config{Servers: map[string]string{"lobby": "127.0.0.1:25566"}, Via: via})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	require.NoError(t, runner.Start(ctx))
	t.Cleanup(runner.Stop)
	address, err := runner.BackendDialAddress("lobby")
	require.NoError(t, err)
	conn, err := net.Dial("tcp", address)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
}
