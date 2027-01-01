//go:build !musl

package proxy

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/vivianite"
	vialite "go.minekube.com/vialite"
)

func TestViaManagedRunnerOptionsMapConfig(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]string{
			"lobby":    "127.0.0.1:25566",
			"survival": "127.0.0.1:25567",
		},
		Forwarding: config.Forwarding{Mode: config.VelocityForwardingMode},
		Via: config.Via{
			Enabled:     true,
			Mode:        "subprocess",
			Bind:        "127.0.0.1:25590",
			LibraryPath: "/opt/vialite/libvialite.so",
			BinaryPath:  "/opt/vialite/vialite",
			Version:     "v0.1.0",
			Mirror:      "https://mirror.example.com/vialite",
			Offline:     true,
		},
	}

	opts, err := newViaManagedRunner(cfg).vialiteOptions()
	if err != nil {
		t.Fatalf("vialiteOptions: %v", err)
	}
	if opts.Mode != vialite.ModeSubprocess {
		t.Fatalf("Mode = %v, want subprocess", opts.Mode)
	}
	if opts.Bind != "127.0.0.1:25590" || opts.LibraryPath != "/opt/vialite/libvialite.so" || opts.BinaryPath != "/opt/vialite/vialite" {
		t.Fatalf("unexpected paths/bind: %#v", opts)
	}
	if opts.Version != "v0.1.0" || opts.Mirror != "https://mirror.example.com/vialite" || !opts.Offline {
		t.Fatalf("unexpected release settings: %#v", opts)
	}
	if len(opts.Backends) != 2 {
		t.Fatalf("Backends len = %d, want 2", len(opts.Backends))
	}
	backendByName := map[string]vialite.Backend{}
	for _, backend := range opts.Backends {
		backendByName[backend.Name] = backend
	}
	for name, address := range cfg.Servers {
		backend, ok := backendByName[name]
		if !ok {
			t.Fatalf("missing backend %q in %#v", name, opts.Backends)
		}
		if backend.Address != address || backend.Forwarding != vialite.ForwardingVelocity {
			t.Fatalf("unexpected backend %q: %#v", name, backend)
		}
	}
}

func TestViaManagedRunnerOptionsAllowDynamicBackendsWithoutConfiguredServers(t *testing.T) {
	cfg := &config.Config{
		Via: config.Via{
			Enabled: true,
		},
	}

	opts, err := newViaManagedRunner(cfg).vialiteOptions()
	if err != nil {
		t.Fatalf("vialiteOptions: %v", err)
	}
	if !opts.AllowDynamicBackends {
		t.Fatal("AllowDynamicBackends = false")
	}
	if len(opts.Backends) != 0 {
		t.Fatalf("Backends len = %d, want 0", len(opts.Backends))
	}
}

// The ViaLite runtime's "resolved runtime" startup line (artifact version +
// provenance) only reaches the Gate console when Gate hands it a logger.
func TestViaManagedRunnerOptionsPassRuntimeLogger(t *testing.T) {
	cfg := &config.Config{
		Via: config.Via{Enabled: true},
	}

	opts, err := newViaManagedRunner(cfg).vialiteOptions()
	if err != nil {
		t.Fatalf("vialiteOptions: %v", err)
	}
	if opts.ReserveLoopbackAddress == nil {
		t.Fatal("ViaLite would take its addresses from a range that Gate's allocator doesn't know")
	}
	if opts.Logger == nil {
		t.Fatal("options().Logger = nil, want the Gate logger so the runtime can report the resolved version and provenance")
	}
}

func TestViaModeDefaults(t *testing.T) {
	tests := []struct {
		name        string
		mode        string
		goos        string
		libraryPath string
		want        vialite.Mode
	}{
		{name: "linux empty defaults subprocess", mode: "", goos: "linux", want: vialite.ModeSubprocess},
		{name: "linux explicit embedded", mode: "embedded", goos: "linux", want: vialite.ModeEmbedded},
		{name: "linux subprocess", mode: "subprocess", goos: "linux", want: vialite.ModeSubprocess},
		{name: "windows empty defaults subprocess", mode: "", goos: "windows", want: vialite.ModeSubprocess},
		{name: "windows explicit embedded uses subprocess", mode: "embedded", goos: "windows", want: vialite.ModeSubprocess},
		{name: "windows custom library explicit embedded", mode: "embedded", goos: "windows", libraryPath: "C:\\vialite\\libvialite.dll", want: vialite.ModeEmbedded},
		{name: "windows subprocess", mode: "subprocess", goos: "windows", want: vialite.ModeSubprocess},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := viaMode(tt.mode, tt.goos, tt.libraryPath); got != tt.want {
				t.Fatalf("viaMode(%q, %q, %q) = %v, want %v", tt.mode, tt.goos, tt.libraryPath, got, tt.want)
			}
		})
	}
}

func TestViaManagedRunnerOptionsUseConfiguredServerNames(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]string{
			"Lobby": "127.0.0.1:25566",
		},
		Via: config.Via{
			Enabled: true,
		},
	}

	opts, err := newViaManagedRunner(cfg).vialiteOptions()
	if err != nil {
		t.Fatalf("vialiteOptions: %v", err)
	}
	if len(opts.Backends) != 1 {
		t.Fatalf("Backends len = %d, want 1", len(opts.Backends))
	}
	backend := opts.Backends[0]
	if backend.Name != "Lobby" || backend.Address != "127.0.0.1:25566" {
		t.Fatalf("unexpected backend: %#v", backend)
	}
}

// Gate must name the runtime artifact the runtime module reported, not only the
// configured pin (which is empty for the default "latest" setup).
func TestViaRuntimeResolutionCapturesResolvedVersion(t *testing.T) {
	resolution := &viaRuntimeResolution{}
	var out bytes.Buffer
	logger := slog.New(viaResolutionHandler{
		Handler:    slog.NewTextHandler(&out, nil),
		resolution: resolution,
	}).With("component", "vialite")

	logger.Info(viaResolvedRuntimeMessage, "kind", "binary", "source", "download", "version", "v0.3.7", "path", "/tmp/vialite-linux-amd64")
	if got := resolution.resolvedVersion(); got != "v0.3.7" {
		t.Fatalf("resolvedVersion = %q, want v0.3.7", got)
	}
	if !strings.Contains(out.String(), "resolved runtime") {
		t.Errorf("runtime log line must pass through unchanged, got %q", out.String())
	}

	// Unrelated records must not be mistaken for a resolution.
	logger.Info("some other line", "version", "v9.9.9")
	if got := resolution.resolvedVersion(); got != "v0.3.7" {
		t.Fatalf("resolvedVersion = %q, want it to stay v0.3.7", got)
	}
}

func TestViaManagedRunnerOptionsMapDynamicBackendBounds(t *testing.T) {
	cfg := &config.Config{
		Via: config.Via{
			Enabled:                true,
			MaxDynamicBackends:     3,
			DynamicBackendMemoryMB: 128,
		},
	}
	opts, err := newViaManagedRunner(cfg).vialiteOptions()
	if err != nil {
		t.Fatalf("vialiteOptions: %v", err)
	}
	if opts.MaxDynamicBackends != 3 {
		t.Fatalf("MaxDynamicBackends = %d, want 3", opts.MaxDynamicBackends)
	}
	if opts.DynamicBackendMemoryMB != 128 {
		t.Fatalf("DynamicBackendMemoryMB = %d, want 128", opts.DynamicBackendMemoryMB)
	}
}

func TestViaLiteErrorsMeanTheSameAsThoseOfOtherEngines(t *testing.T) {
	for own, want := range map[error]error{
		vialite.ErrDynamicBackendsUnsupported: errViaBackendsUnsupported,
		vialite.ErrDynamicBackendsExhausted:   vivianite.ErrBackendsExhausted,
		vialite.ErrBackendNotFound:            vivianite.ErrNoSuchBackend,
	} {
		if got := vialiteError(own); !errors.Is(got, want) || !errors.Is(got, own) {
			t.Errorf("vialiteError(%v) = %v, want also %v", own, got, want)
		}
	}
	if got := vialiteError(vialite.ErrNotStarted); got != vialite.ErrNotStarted {
		t.Errorf("vialiteError(%v) = %v", vialite.ErrNotStarted, got)
	}
	if vialiteError(nil) != nil {
		t.Error("vialiteError(nil) is an error")
	}
}
