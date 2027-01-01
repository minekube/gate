package managed

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
	"go.minekube.com/gate/pkg/internal/program"
)

// Choose returns the config with the engine that the engine "auto" stands for at
// this moment, with a program that is on this machine.
//
// That is Geyserite. Geyserlite is only the better choice while its newest release
// already lets a newer Bedrock join, and only a Gate that can run it is asked to:
// withGeyserlite says so. Without the internet it is what was downloaded before.
func Choose(ctx context.Context, cfg *bconfig.Config, withGeyserlite bool) (*bconfig.Config, error) {
	managed := cfg.GetManaged()
	if own := managed.Geyserite; own != nil && (own.BinaryPath != "" || own.Version != "") {
		// Somebody has already chosen.
		return withProgram(cfg, bconfig.ManagedEngineGeyserite, own.BinaryPath), nil
	}
	dir, err := program.Dir("bedrock")
	if err != nil {
		return nil, err
	}
	programs := []program.Program{geyseriteProgram(dir)}
	if withGeyserlite {
		programs = append(programs, geyserliteProgram(dir))
	}
	log := slog.Default().With("component", "bedrock.managed")
	chosen, err := chooseEngine(ctx, log, programs...)
	if err != nil {
		return nil, fmt.Errorf("%w; without the internet, install Geyserite and set bedrock.managed.geyserite.binaryPath", err)
	}
	return withProgram(cfg, bconfig.ManagedEngine(chosen.Name), chosen.Path), nil
}

func withProgram(cfg *bconfig.Config, engine bconfig.ManagedEngine, path string) *bconfig.Config {
	chosen, managed := *cfg, cfg.GetManaged()
	managed.Engine = engine
	if engine == bconfig.ManagedEngineGeyserite {
		geyserite := bconfig.DefaultGeyserite
		if managed.Geyserite != nil {
			geyserite = *managed.Geyserite
		}
		geyserite.BinaryPath = path
		managed.Geyserite = &geyserite
	} else {
		managed.Mode, managed.BinaryPath = "subprocess", path
	}
	chosen.Managed = &managed
	return &chosen
}

// chooseEngine is program.Choose that says what it took.
func chooseEngine(ctx context.Context, log *slog.Logger, programs ...program.Program) (program.Choice, error) {
	chosen, err := program.Choose(ctx, log, programs...)
	if err == nil {
		log.Info("chose the engine for bedrock players",
			"engine", chosen.Name, "version", chosen.Version, "newestBedrock", chosen.Minecraft)
	}
	return chosen, err
}

func geyseriteProgram(dir string) program.Program {
	return program.Program{
		Name:      "geyserite",
		Releases:  "https://github.com/minekube/geyserite/releases",
		Checksums: "SHA256SUMS",
		Asset:     program.NativeAsset("geyserite", runtime.GOOS, runtime.GOARCH),
		Dir:       filepath.Join(dir, "geyserite"),
	}
}

func geyserliteProgram(dir string) program.Program {
	return program.Program{
		Name:      "geyserlite",
		Releases:  "https://github.com/minekube/geyserlite/releases",
		Checksums: "checksums.txt",
		Asset:     geyserliteAsset(runtime.GOOS, runtime.GOARCH),
		Dir:       filepath.Join(dir, "geyserlite"),
	}
}

func geyserliteAsset(system, architecture string) string {
	switch target := system + "-" + architecture; target {
	case "linux-amd64", "linux-arm64":
		return "geyserlite-" + target
	case "windows-amd64":
		return "geyserlite-" + target + ".exe"
	}
	return ""
}
