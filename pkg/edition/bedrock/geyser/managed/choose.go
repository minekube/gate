package managed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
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
	dir, err := programDir()
	if err != nil {
		return nil, err
	}
	programs := []program{geyseriteProgram(dir)}
	if withGeyserlite {
		programs = append(programs, geyserliteProgram(dir))
	}
	log := slog.Default().With("component", "bedrock.managed")
	engine, path, err := choose(ctx, log, programs)
	if err != nil {
		return nil, fmt.Errorf("%w; without the internet, install Geyserite and set bedrock.managed.geyserite.binaryPath", err)
	}
	return withProgram(cfg, bconfig.ManagedEngine(engine), path), nil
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

// choose returns the name and the path of the program that supports the newest
// Bedrock, or the first of them if several do.
func choose(ctx context.Context, log *slog.Logger, programs []program) (string, string, error) {
	type candidate struct {
		program
		release
		err error
	}
	candidates := make([]candidate, len(programs))
	var asked sync.WaitGroup
	for i, p := range programs {
		asked.Go(func() {
			newest, err := p.latest(ctx)
			if err != nil {
				if kept, _, ok := p.kept(); ok {
					log.Warn("using what was downloaded before", "engine", p.name, "version", kept.Version, "reason", err)
					newest, err = kept, nil
				}
			}
			candidates[i] = candidate{p, newest, err}
		})
	}
	asked.Wait()

	best := 0
	for i, c := range candidates {
		if c.err == nil && (candidates[best].err != nil || c.BedrockProtocol > candidates[best].BedrockProtocol) {
			best = i
		}
	}
	// The best one first. The others are for when it can't be downloaded.
	order := append([]candidate{candidates[best]}, candidates[:best]...)
	order = append(order, candidates[best+1:]...)

	var problems []error
	for _, c := range order {
		if c.err != nil {
			problems = append(problems, c.err)
			continue
		}
		path, err := c.get(ctx, c.Version)
		if err != nil {
			problems = append(problems, err)
			kept, keptPath, ok := c.kept()
			if !ok {
				continue
			}
			log.Warn("using what was downloaded before", "engine", c.name, "version", kept.Version, "reason", err)
			c.release, path = kept, keptPath
		}
		log.Info("chose the engine for bedrock players",
			"engine", c.name, "version", c.Version, "newestBedrock", c.BedrockVersion)
		return c.name, path, nil
	}
	return "", "", errors.Join(problems...)
}
