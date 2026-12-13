//go:build !musl

package geyser

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.minekube.com/gate/pkg/edition/bedrock/config"
	geyserlite "go.minekube.com/geyserlite"
)

// Geyser 26.70 makes NetherNet the default transport and removes RakNet-only
// (upstream 014d8bb529 + 64bb3993b4, arriving with geyserlite's Bedrock 26.70 /
// protocol 2259 pin). Geyser 26.70 rewrites `transport: raknet` to `nethernet`
// and warns; a managed runtime that renders no transport therefore becomes
// NetherNet-only, and the Bedrock UDP port it stops serving RakNet on stays
// bound by WebRTC - so the runtime is healthy, the port probe passes, and
// RakNet clients silently cannot join.
//
// These tests are the contract that keeps the next geyserlite bump from
// reintroducing that silent default: Gate's rendered Geyser config always
// carries an explicit bedrock.transport, plus the WebRTC port `both` needs.
//
// What they prove: the Options Gate hands to geyserlite (the map geyserlite
// deep-merges last into its rendered config.yml, see its buildConfigMap) always
// names the transport, operator overrides win, and the values Gate derives are
// the ones a player's transport actually depends on.
//
// What they do not prove: that Geyser binds them. That is measured against a
// real runtime by the opt-in
// TestGateManagedGeyserliteAutoDownloadColdAndWarmCacheRakNet acceptance test
// (build tag geyserlite_gate_acceptance), which needs a published release asset
// and a native process.

// testManagedRunnerConfig builds a managed geyserlite config with a floodgate
// key on disk, so options() can be exercised without a runtime.
func testManagedRunnerConfig(t *testing.T, overrides map[string]any) *config.Config {
	t.Helper()
	keyPath := filepath.Join(t.TempDir(), "floodgate.key")
	if err := os.WriteFile(keyPath, []byte("0123456789abcdef"), 0o600); err != nil {
		t.Fatalf("write floodgate key: %v", err)
	}
	return &config.Config{
		GeyserListenAddr: "localhost:25567",
		FloodgateKeyPath: keyPath,
		Managed: &config.ManagedGeyser{
			Enabled:         true,
			Engine:          config.ManagedEngineGeyserlite,
			ConfigOverrides: overrides,
		},
	}
}

// renderedBedrock returns the bedrock section of the overrides Gate renders,
// failing the test when it is missing or not a mapping.
func renderedBedrock(t *testing.T, overrides map[string]any) map[string]any {
	t.Helper()
	bedrock, ok := overrides["bedrock"].(map[string]any)
	if !ok {
		t.Fatalf("rendered overrides carry no bedrock mapping: %#v", overrides)
	}
	return bedrock
}

// TestLiteManagedRunnerRendersExplicitGeyserTransport is the regression guard
// for the geyserlite Geyser 26.70 bump: with no operator overrides the rendered
// Geyser config must name `transport: both` (RakNet kept, NetherNet added) and a
// WebRTC UDP port distinct from the RakNet one. Leaving either to Geyser makes
// the proxy healthy while every RakNet client is refused.
func TestLiteManagedRunnerRendersExplicitGeyserTransport(t *testing.T) {
	cfg := testManagedRunnerConfig(t, nil)
	runner := newLiteManagedRunner(cfg)

	opts, err := runner.options()
	if err != nil {
		t.Fatalf("options() error = %v", err)
	}
	bedrock := renderedBedrock(t, opts.ConfigOverrides)

	if got := bedrock["transport"]; got != managedBedrockTransportBoth {
		t.Errorf("rendered bedrock.transport = %#v, want %q: Geyser 26.70 defaults to NetherNet-only, "+
			"which silently stops serving RakNet on the configured Bedrock UDP port", got, managedBedrockTransportBoth)
	}
	if got, want := bedrock["webrtc-port"], managedBedrockDefaultPort+1; got != want {
		t.Errorf("rendered bedrock.webrtc-port = %#v, want %d: `both` needs NetherNet's WebRTC side on its "+
			"own UDP port beside RakNet's %d", got, want, managedBedrockDefaultPort)
	}

	// The operator's config object is compared across reloads
	// (pkg/edition/bedrock/proxy), so rendering must not rewrite it.
	if cfg.Managed.ConfigOverrides != nil {
		t.Errorf("operator overrides were replaced in place: %#v", cfg.Managed.ConfigOverrides)
	}
}

// TestLiteManagedRunnerRenderingIsIndependentOfOperatorMap proves the derived
// values are added to a copy: a configured map stays byte-for-byte what the
// operator wrote, which the reload path relies on to decide whether the Bedrock
// runtime must restart.
func TestLiteManagedRunnerRenderingIsIndependentOfOperatorMap(t *testing.T) {
	operator := map[string]any{
		"bedrock":    map[string]any{"port": 19140, "motd1": "Mine"},
		"debug-mode": true,
	}
	before := map[string]any{
		"bedrock":    map[string]any{"port": 19140, "motd1": "Mine"},
		"debug-mode": true,
	}

	runner := newLiteManagedRunner(testManagedRunnerConfig(t, operator))
	if _, err := runner.options(); err != nil {
		t.Fatalf("options() error = %v", err)
	}
	if !reflect.DeepEqual(operator, before) {
		t.Errorf("operator overrides were mutated: got %#v, want %#v", operator, before)
	}
}

// TestLiteManagedRunnerDerivesWebRTCPortBesideConfiguredBedrockPort pins the
// derivation to the configured Bedrock port rather than a fixed 19133, because
// the port itself is overridable and two embedded runtimes must not fight over
// a constant.
func TestLiteManagedRunnerDerivesWebRTCPortBesideConfiguredBedrockPort(t *testing.T) {
	runner := newLiteManagedRunner(testManagedRunnerConfig(t, map[string]any{
		"bedrock": map[string]any{"port": 19140},
	}))
	opts, err := runner.options()
	if err != nil {
		t.Fatalf("options() error = %v", err)
	}
	bedrock := renderedBedrock(t, opts.ConfigOverrides)
	if got, want := bedrock["transport"], managedBedrockTransportBoth; got != want {
		t.Fatalf("rendered bedrock.transport = %#v, want %q", got, want)
	}
	if got, want := bedrock["webrtc-port"], 19141; got != want {
		t.Errorf("rendered bedrock.webrtc-port = %#v, want %d (bedrock.port + 1)", got, want)
	}
}

// TestLiteManagedRunnerHonoursOperatorTransport keeps Gate out of an explicit
// decision: a value the operator wrote is rendered verbatim, and NetherNet-only
// is left without a WebRTC port because Geyser puts WebRTC on the Bedrock port
// itself in that mode.
func TestLiteManagedRunnerHonoursOperatorTransport(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]any
		want      map[string]any
	}{
		{
			name:      "nethernet",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "nethernet"}},
			want:      map[string]any{"transport": "nethernet"},
		},
		{
			name:      "both with an explicit webrtc port",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "both", "webrtc-port": 20000}},
			want:      map[string]any{"transport": "both", "webrtc-port": 20000},
		},
		{
			name:      "raknet is kept, not migrated here",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "raknet"}},
			want:      map[string]any{"transport": "raknet"},
		},
		{
			name:      "uppercase is normalised",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "Both"}},
			want:      map[string]any{"transport": "both", "webrtc-port": managedBedrockDefaultPort + 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newLiteManagedRunner(testManagedRunnerConfig(t, tt.overrides))
			opts, err := runner.options()
			if err != nil {
				t.Fatalf("options() error = %v", err)
			}
			bedrock := renderedBedrock(t, opts.ConfigOverrides)
			for key, want := range tt.want {
				if got := bedrock[key]; got != want {
					t.Errorf("rendered bedrock.%s = %#v, want %#v", key, got, want)
				}
			}
			if _, rendered := bedrock["webrtc-port"]; rendered != (tt.want["webrtc-port"] != nil) {
				t.Errorf("rendered bedrock.webrtc-port presence = %t, want %t (override map %#v)",
					rendered, tt.want["webrtc-port"] != nil, bedrock)
			}
		})
	}
}

// TestLiteManagedRunnerRejectsUnrenderableTransport fails closed on values Gate
// can see cannot work on a Geyser 26.70 runtime, instead of spawning a runtime
// that starts healthy and serves no current Bedrock client.
func TestLiteManagedRunnerRejectsUnrenderableTransport(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]any
		wantInErr string
	}{
		{
			name:      "unknown transport",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "nether_net"}},
			wantInErr: "bedrock.transport",
		},
		{
			name:      "both with colliding webrtc port",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "both", "webrtc-port": 19132}},
			wantInErr: "bedrock.webrtc-port",
		},
		{
			name:      "no room for a derived webrtc port",
			overrides: map[string]any{"bedrock": map[string]any{"port": 65535}},
			wantInErr: "bedrock.webrtc-port",
		},
		{
			name:      "bedrock node is not a mapping",
			overrides: map[string]any{"bedrock": "both"},
			wantInErr: "must be a mapping",
		},
		{
			name:      "unparseable webrtc port",
			overrides: map[string]any{"bedrock": map[string]any{"webrtc-port": "soon"}},
			wantInErr: "cannot read",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newLiteManagedRunner(testManagedRunnerConfig(t, tt.overrides))
			_, err := runner.options()
			if err == nil {
				t.Fatalf("options() error = nil, want a fail-closed transport error for %#v", tt.overrides)
			}
			if !strings.Contains(err.Error(), tt.wantInErr) {
				t.Errorf("options() error = %v, want it to name %q", err, tt.wantInErr)
			}
		})
	}
}

// TestManagedBedrockListenersFollowRenderedTransport pins which sockets the
// probe reasons about. This is what makes the port probe meaningful again: the
// UDP port it has always checked is RakNet's, and with NetherNet-only it stays
// bound by WebRTC while RakNet clients are gone.
func TestManagedBedrockListenersFollowRenderedTransport(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]any
		want      []managedBedrockListener
	}{
		{
			name: "default renders both",
			want: []managedBedrockListener{
				{Network: "udp", Addr: "0.0.0.0:19132", Role: managedBedrockRoleRakNet},
				{Network: "udp", Addr: "0.0.0.0:19133", Role: managedBedrockRoleWebRTC},
				{Network: "tcp", Addr: "0.0.0.0:19132", Role: managedBedrockRoleSignaling},
			},
		},
		{
			name:      "nethernet only",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "nethernet"}},
			want: []managedBedrockListener{
				{Network: "udp", Addr: "0.0.0.0:19132", Role: managedBedrockRoleWebRTC},
				{Network: "tcp", Addr: "0.0.0.0:19132", Role: managedBedrockRoleSignaling},
			},
		},
		{
			name:      "raknet only",
			overrides: map[string]any{"bedrock": map[string]any{"transport": "raknet"}},
			want: []managedBedrockListener{
				{Network: "udp", Addr: "0.0.0.0:19132", Role: managedBedrockRoleRakNet},
			},
		},
		{
			name: "custom address and ports",
			overrides: map[string]any{"bedrock": map[string]any{
				"address": "127.0.0.1", "port": 20000, "webrtc-port": 20005,
			}},
			want: []managedBedrockListener{
				{Network: "udp", Addr: "127.0.0.1:20000", Role: managedBedrockRoleRakNet},
				{Network: "udp", Addr: "127.0.0.1:20005", Role: managedBedrockRoleWebRTC},
				{Network: "tcp", Addr: "127.0.0.1:20000", Role: managedBedrockRoleSignaling},
			},
		},
		{
			name: "signaling port and nxs mode",
			overrides: map[string]any{"bedrock": map[string]any{
				"signaling": map[string]any{"port": 20009},
			}},
			want: []managedBedrockListener{
				{Network: "udp", Addr: "0.0.0.0:19132", Role: managedBedrockRoleRakNet},
				{Network: "udp", Addr: "0.0.0.0:19133", Role: managedBedrockRoleWebRTC},
				{Network: "tcp", Addr: "0.0.0.0:20009", Role: managedBedrockRoleSignaling},
			},
		},
		{
			name: "external signaling binds no local tcp port",
			overrides: map[string]any{"bedrock": map[string]any{
				"signaling": map[string]any{"mode": "nxs"},
			}},
			want: []managedBedrockListener{
				{Network: "udp", Addr: "0.0.0.0:19132", Role: managedBedrockRoleRakNet},
				{Network: "udp", Addr: "0.0.0.0:19133", Role: managedBedrockRoleWebRTC},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			effective, err := effectiveManagedBedrockOverrides(tt.overrides)
			if err != nil {
				t.Fatalf("effectiveManagedBedrockOverrides() error = %v", err)
			}
			got, ok := managedBedrockListeners(effective)
			if !ok {
				t.Fatalf("managedBedrockListeners() ok = false for rendered overrides %#v", effective)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("managedBedrockListeners() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// TestManagedBedrockListenersRefuseUnrenderedTransport guards the probe boundary:
// an override map with no explicit transport is exactly the state the pin
// exists to prevent, so the probe refuses to reason about it rather than
// fall back to an assumed value.
func TestManagedBedrockListenersRefuseUnrenderedTransport(t *testing.T) {
	if _, ok := managedBedrockListeners(map[string]any{}); ok {
		t.Fatal("managedBedrockListeners() ok = true for overrides without a transport, want false")
	}
}

// TestLiteManagedRunnerFailsFastWhenWebRTCPortIsHeld covers the socket that
// only exists because of the pin: with `both`, NetherNet's WebRTC side needs its
// own UDP port. A foreign holder there kills every current Bedrock client while
// RakNet and the RakNet-port probe both look healthy.
func TestLiteManagedRunnerFailsFastWhenWebRTCPortIsHeld(t *testing.T) {
	// Hold the WebRTC port first: freeUDPPort then has to pick a different
	// Bedrock port, so the RakNet and WebRTC probes cannot collide by accident.
	webRTCPort := holdUDPPort(t)
	bedrockPort := freeUDPPort(t)

	runner := newLiteManagedRunner(testManagedRunnerConfig(t, map[string]any{
		"bedrock": map[string]any{"port": bedrockPort, "webrtc-port": webRTCPort},
	}))
	runner.startupTimeout = 20 * time.Second
	started := make(chan struct{}, 1)
	runner.newServer = func(geyserlite.Options) (geyserliteServer, error) {
		started <- struct{}{}
		return &fakeGeyserliteServer{started: make(chan struct{})}, nil
	}

	begin := time.Now()
	err := runner.Start(context.Background())
	if err == nil {
		t.Fatal("Start() error = nil, want a WebRTC port conflict")
	}
	if elapsed := time.Since(begin); elapsed > failFastBudget {
		t.Errorf("Start() reported the WebRTC port conflict after %s, want <= %s", elapsed, failFastBudget)
	}

	var conflict *BedrockPortUnavailableError
	if !errors.As(err, &conflict) {
		t.Fatalf("Start() error = %#v, want a *BedrockPortUnavailableError", err)
	}
	if conflict.Role != managedBedrockRoleWebRTC {
		t.Errorf("conflict role = %q, want %q", conflict.Role, managedBedrockRoleWebRTC)
	}
	if conflict.Network != "udp" {
		t.Errorf("conflict network = %q, want udp", conflict.Network)
	}
	if want := net.JoinHostPort("0.0.0.0", strconv.Itoa(webRTCPort)); conflict.Addr != want {
		t.Errorf("conflict address = %q, want %q", conflict.Addr, want)
	}
	if !strings.Contains(err.Error(), "webrtc-port") {
		t.Errorf("Start() error = %v, want it to name the override that fixes it", err)
	}
	select {
	case <-started:
		t.Error("managed runtime was started although the WebRTC UDP port was held")
	default:
	}
}

// TestLiteManagedRunnerFailsFastWhenSignalingPortIsHeld covers the TCP side
// NetherNet needs: Bedrock clients fetch their connect info over TCP on the
// Bedrock port number, so a foreign holder there refuses every NetherNet client
// while RakNet still looks fine.
func TestLiteManagedRunnerFailsFastWhenSignalingPortIsHeld(t *testing.T) {
	bedrockPort := freeUDPPort(t)
	signalingPort := holdTCPPort(t)

	runner := newLiteManagedRunner(testManagedRunnerConfig(t, map[string]any{
		"bedrock": map[string]any{
			"port":      bedrockPort,
			"signaling": map[string]any{"port": signalingPort},
		},
	}))
	runner.startupTimeout = 20 * time.Second
	runner.newServer = func(geyserlite.Options) (geyserliteServer, error) {
		t.Error("managed runtime was started although the signaling TCP port was held")
		return &fakeGeyserliteServer{started: make(chan struct{})}, nil
	}

	err := runner.Start(context.Background())
	var conflict *BedrockPortUnavailableError
	if !errors.As(err, &conflict) {
		t.Fatalf("Start() error = %#v, want a *BedrockPortUnavailableError", err)
	}
	if conflict.Role != managedBedrockRoleSignaling {
		t.Errorf("conflict role = %q, want %q", conflict.Role, managedBedrockRoleSignaling)
	}
	if conflict.Network != "tcp" {
		t.Errorf("conflict network = %q, want tcp", conflict.Network)
	}
	if !strings.Contains(err.Error(), "signaling.port") {
		t.Errorf("Start() error = %v, want it to name the override that fixes it", err)
	}
}

// TestLiteManagedRunnerStillProbesRakNetPortWithExplicitTransport keeps the
// original fail-fast guarantee for an operator who chose `both` himself: the
// RakNet UDP port is still the front door for every client that speaks it.
func TestLiteManagedRunnerStillProbesRakNetPortWithExplicitTransport(t *testing.T) {
	port := holdUDPPort(t)
	runner := newLiteManagedRunner(testManagedRunnerConfig(t, map[string]any{
		"bedrock": map[string]any{"transport": "both", "port": port, "webrtc-port": freeUDPPort(t)},
	}))
	runner.startupTimeout = 20 * time.Second

	err := runner.Start(context.Background())
	var conflict *BedrockPortUnavailableError
	if !errors.As(err, &conflict) {
		t.Fatalf("Start() error = %#v, want a *BedrockPortUnavailableError", err)
	}
	if conflict.Role != managedBedrockRoleRakNet {
		t.Errorf("conflict role = %q, want %q", conflict.Role, managedBedrockRoleRakNet)
	}
}
