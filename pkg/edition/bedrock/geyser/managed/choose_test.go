package managed

import (
	"context"
	"testing"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
	"go.minekube.com/gate/pkg/internal/program"
)

func TestChoiceOfTheOperatorNeedsNoInternet(t *testing.T) {
	for _, own := range []bconfig.Geyserite{{BinaryPath: "/opt/geyserite"}, {Version: "0.2.0"}} {
		own.DataDir, own.MemoryLimit = "data", "256m"
		cfg := &bconfig.Config{Managed: &bconfig.ManagedGeyser{Enabled: true, Geyserite: &own}}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		chosen, err := Choose(ctx, cfg, true)
		if err != nil {
			t.Fatalf("Choose() error = %v", err)
		}
		managed := chosen.GetManaged()
		if managed.Engine != bconfig.ManagedEngineGeyserite || managed.Geyserite.BinaryPath != own.BinaryPath ||
			managed.Geyserite.Version != own.Version || managed.Geyserite.MemoryLimit != "256m" {
			t.Fatalf("Choose() = %q with %+v", managed.Engine, managed.Geyserite)
		}
	}
}

// The names of the files are a promise between the repositories.
func TestFilesOfTheReleases(t *testing.T) {
	for target, want := range map[[2]string][2]string{
		{"linux", "amd64"}:   {"geyserite-linux-amd64-musl", "geyserlite-linux-amd64"},
		{"linux", "arm64"}:   {"geyserite-linux-arm64-musl", "geyserlite-linux-arm64"},
		{"darwin", "arm64"}:  {"geyserite-darwin-arm64", ""},
		{"windows", "amd64"}: {"geyserite-windows-amd64.exe", "geyserlite-windows-amd64.exe"},
		{"freebsd", "amd64"}: {"", ""},
	} {
		if got := [2]string{program.NativeAsset("geyserite", target[0], target[1]), geyserliteAsset(target[0], target[1])}; got != want {
			t.Errorf("%v has %q, want %q", target, got, want)
		}
	}
}
