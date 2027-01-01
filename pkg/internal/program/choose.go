package program

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
)

// Choice is a release of a program that is on this machine.
type Choice struct {
	Program
	Release
	Path string
}

// Choose returns the program that supports the newest Minecraft, or the first of
// them if several do. One that can't be downloaded only counts with the release
// that is on this machine.
func Choose(ctx context.Context, log *slog.Logger, programs ...Program) (Choice, error) {
	type candidate struct {
		Choice       // its path is empty until it is on this machine
		reason error // why it isn't the newest release
	}
	candidates := make([]candidate, len(programs))
	var asked sync.WaitGroup
	for i, p := range programs {
		asked.Go(func() {
			newest, err := p.latest(ctx)
			candidates[i] = candidate{Choice: Choice{Program: p, Release: newest}, reason: err}
		})
	}
	asked.Wait()

	// keep makes a candidate the release that was downloaded before, if there is one.
	keep := func(c *candidate, reason error) bool {
		var ok bool
		c.reason = reason
		c.Release, c.Path, ok = c.Kept()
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
			if c.Protocol > candidates[best].Protocol {
				best = i
			}
		}
		c := &candidates[best]
		if c.Path == "" {
			path, err := c.Get(ctx, c.Version)
			if err != nil {
				// Another one may be better than what is left of this one.
				if !keep(c, err) {
					problems = append(problems, err)
					candidates = slices.Delete(candidates, best, best+1)
				}
				continue
			}
			c.Path = path
		}
		if c.reason != nil {
			log.Warn("using what was downloaded before", "engine", c.Name, "version", c.Version, "reason", c.reason)
		}
		return c.Choice, nil
	}
	return Choice{}, errors.Join(problems...)
}
