package managed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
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
// Bedrock, or the first of them if several do. One that can't be downloaded only
// counts with the release that is on this machine.
func choose(ctx context.Context, log *slog.Logger, programs []program) (string, string, error) {
	type candidate struct {
		program
		release
		path   string // empty until it is on this machine
		reason error  // why it isn't the newest release
	}
	candidates := make([]candidate, len(programs))
	var asked sync.WaitGroup
	for i, p := range programs {
		asked.Go(func() {
			newest, err := p.latest(ctx)
			candidates[i] = candidate{program: p, release: newest, reason: err}
		})
	}
	asked.Wait()

	// keep makes a candidate the release that was downloaded before, if there is one.
	keep := func(c *candidate, reason error) bool {
		var ok bool
		c.reason = reason
		c.release, c.path, ok = c.kept()
		return ok
	}
	var problems []error
	for i := 0; i < len(candidates); {
		c := &candidates[i]
		if c.reason != nil && !keep(c, c.reason) {
			problems = append(problems, c.reason)
			candidates = slices.Delete(candidates, i, i+1)
			continue
		}
		i++
	}
	for len(candidates) > 0 {
		best := 0
		for i, c := range candidates {
			if c.BedrockProtocol > candidates[best].BedrockProtocol {
				best = i
			}
		}
		c := &candidates[best]
		if c.path == "" {
			path, err := c.get(ctx, c.Version)
			if err != nil {
				// Another one may be better than what is left of this one.
				if !keep(c, err) {
					problems = append(problems, err)
					candidates = slices.Delete(candidates, best, best+1)
				}
				continue
			}
			c.path = path
		}
		if c.reason != nil {
			log.Warn("using what was downloaded before", "engine", c.name, "version", c.Version, "reason", c.reason)
		}
		log.Info("chose the engine for bedrock players",
			"engine", c.name, "version", c.Version, "newestBedrock", c.BedrockVersion)
		return c.name, c.path, nil
	}
	return "", "", errors.Join(problems...)
}
