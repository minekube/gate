package gate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"go.minekube.com/gate/pkg/runtime/process"
)

// Environment variables that configure the memory pressure profile capture.
//
// The capture exists because the proxy has no debug endpoint: when a Machine
// runs out of memory, nobody can attach a profiler to the process anymore.
// Whenever the live Go heap crosses a threshold the process writes heap and
// goroutine profiles plus a MemStats summary to disk, so the dominant
// allocator of a pressure event can be read back afterwards.
const (
	envMemProfileDir         = "GATE_MEMPROFILE_DIR"
	envMemProfileHeapBytes   = "GATE_MEMPROFILE_HEAP_BYTES"
	envMemProfileInterval    = "GATE_MEMPROFILE_INTERVAL"
	envMemProfileMinInterval = "GATE_MEMPROFILE_MIN_INTERVAL"
	envMemProfileMaxDumps    = "GATE_MEMPROFILE_MAX_DUMPS"
)

const (
	// 512 MiB is a quarter of a 2048 MiB Machine's usable memory and half of a
	// 1024 MiB one; a gate heap that big is already the pressure condition
	// the alert rules page on.
	defaultMemProfileHeapBytes   = 512 << 20
	defaultMemProfileInterval    = 30 * time.Second
	defaultMemProfileMinInterval = 10 * time.Minute
	defaultMemProfileMaxDumps    = 4
	memProfileDirPrefix          = "gate-memprofile-"
)

// memProfiler captures heap and goroutine pprof profiles when the live Go
// heap crosses heapThreshold, at most once per minInterval and keeping at
// most maxDumps captures on disk.
type memProfiler struct {
	dir           string
	heapThreshold uint64
	interval      time.Duration
	minInterval   time.Duration
	maxDumps      int

	now          func() time.Time
	readMemStats func(*runtime.MemStats)
	lastDump     time.Time
}

func newMemProfilerFromEnv() *memProfiler {
	return &memProfiler{
		dir:           envString(envMemProfileDir, os.TempDir()),
		heapThreshold: envUint64(envMemProfileHeapBytes, defaultMemProfileHeapBytes),
		interval:      envDuration(envMemProfileInterval, defaultMemProfileInterval),
		minInterval:   envDuration(envMemProfileMinInterval, defaultMemProfileMinInterval),
		maxDumps:      int(envUint64(envMemProfileMaxDumps, defaultMemProfileMaxDumps)),
		now:           time.Now,
		readMemStats:  runtime.ReadMemStats,
	}
}

func (p *memProfiler) enabled() bool {
	return p.heapThreshold > 0 && p.dir != "" && p.maxDumps > 0
}

// captureIfNeeded dumps the profiles if the live heap is at or over the
// threshold and the minimum interval since the previous dump has passed.
func (p *memProfiler) captureIfNeeded(log logr.Logger) (string, bool) {
	if !p.enabled() {
		return "", false
	}
	var ms runtime.MemStats
	p.readMemStats(&ms)
	if ms.HeapAlloc < p.heapThreshold {
		return "", false
	}
	now := p.now()
	if !p.lastDump.IsZero() && now.Sub(p.lastDump) < p.minInterval {
		return "", false
	}
	dir, err := p.dump(now, &ms)
	if err != nil {
		log.Error(err, "failed to capture memory pressure profiles",
			"dir", p.dir, "heapAllocBytes", ms.HeapAlloc, "heapObjects", ms.HeapObjects)
		return "", false
	}
	p.lastDump = now
	log.Info("captured memory pressure profiles",
		"dir", dir,
		"heapAllocBytes", ms.HeapAlloc,
		"heapObjects", ms.HeapObjects,
		"heapSysBytes", ms.HeapSys,
		"goroutines", runtime.NumGoroutine(),
		"numGC", ms.NumGC)
	return dir, true
}

// dump writes one capture directory holding the heap and goroutine profiles
// and a small MemStats summary, then prunes older captures beyond maxDumps.
func (p *memProfiler) dump(now time.Time, ms *runtime.MemStats) (string, error) {
	if err := os.MkdirAll(p.dir, 0o755); err != nil {
		return "", err
	}
	dir := filepath.Join(p.dir, fmt.Sprintf("%s%d", memProfileDirPrefix, now.Unix()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := writeProfileToFile(filepath.Join(dir, "heap.pprof"), "heap"); err != nil {
		return "", err
	}
	if err := writeProfileToFile(filepath.Join(dir, "goroutine.pprof"), "goroutine"); err != nil {
		return "", err
	}
	summary := fmt.Sprintf("timestamp=%s\nheapAllocBytes=%d\nheapObjects=%d\nheapSysBytes=%d\nstackInuseBytes=%d\ngoroutines=%d\nnumGC=%d\n",
		now.UTC().Format(time.RFC3339),
		ms.HeapAlloc, ms.HeapObjects, ms.HeapSys, ms.StackInuse,
		runtime.NumGoroutine(), ms.NumGC)
	if err := os.WriteFile(filepath.Join(dir, "memstats.txt"), []byte(summary), 0o644); err != nil {
		return "", err
	}
	// Pruning is best effort: the capture itself already succeeded.
	_ = p.prune()
	return dir, nil
}

func writeProfileToFile(path, name string) error {
	prof := pprof.Lookup(name)
	if prof == nil {
		return fmt.Errorf("pprof profile %q not found", name)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := prof.WriteTo(f, 0); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// prune removes the oldest capture directories so only maxDumps remain.
func (p *memProfiler) prune() error {
	entries, err := os.ReadDir(p.dir)
	if err != nil {
		return err
	}
	var captures []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), memProfileDirPrefix) {
			captures = append(captures, e.Name())
		}
	}
	if len(captures) <= p.maxDumps {
		return nil
	}
	// Directory names end in the unix timestamp, so lexical order is age order.
	sort.Strings(captures)
	for _, name := range captures[:len(captures)-p.maxDumps] {
		if err := os.RemoveAll(filepath.Join(p.dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// setupMemoryPressureProfile runs the profiler for the lifetime of the Gate
// process. It is a no-op (and silent at default verbosity) when disabled.
func setupMemoryPressureProfile(p *memProfiler) process.Runnable {
	return process.RunnableFunc(func(ctx context.Context) error {
		log := logr.FromContextOrDiscard(ctx).WithName("memprofile")
		if !p.enabled() {
			log.V(1).Info("memory pressure profile capture disabled",
				"heapThresholdBytes", p.heapThreshold, "dir", p.dir, "maxDumps", p.maxDumps)
			<-ctx.Done()
			return nil
		}
		log.Info("watching Go heap for memory pressure profiles",
			"dir", p.dir,
			"heapThresholdBytes", p.heapThreshold,
			"interval", p.interval.String(),
			"minInterval", p.minInterval.String(),
			"maxDumps", p.maxDumps)
		ticker := time.NewTicker(p.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				p.captureIfNeeded(log)
			}
		}
	})
}

func envString(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

func envUint64(name string, def uint64) uint64 {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil {
		return def
	}
	return n
}

func envDuration(name string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return def
	}
	return d
}
