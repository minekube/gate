package gate

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/testr"
)

func testMemProfiler(dir string, now *time.Time, heapAlloc, heapObjects uint64) *memProfiler {
	p := &memProfiler{
		dir:           dir,
		heapThreshold: 1 << 20,
		interval:      30 * time.Second,
		minInterval:   10 * time.Minute,
		maxDumps:      2,
		now:           func() time.Time { return *now },
		readMemStats: func(ms *runtime.MemStats) {
			ms.HeapAlloc = heapAlloc
			ms.HeapObjects = heapObjects
			ms.HeapSys = heapAlloc * 2
			ms.NumGC = 42
		},
	}
	return p
}

func captureDirs(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("ReadDir(%s): %v", dir, err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), memProfileDirPrefix) {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestMemProfilerCapturesProfilesWhenHeapCrossesThreshold(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 4, 20, 0, 0, time.UTC)
	p := testMemProfiler(dir, &now, 4<<20, 1234)
	p.maxDumps = 4

	got, ok := p.captureIfNeeded(testr.New(t))
	if !ok {
		t.Fatal("no capture despite HeapAlloc above the threshold")
	}
	dirs := captureDirs(t, dir)
	if len(dirs) != 1 || !strings.HasSuffix(got, dirs[0]) {
		t.Fatalf("capture dirs = %v, returned %q, want exactly the returned capture", dirs, got)
	}

	for _, name := range []string{"heap.pprof", "goroutine.pprof", "memstats.txt"} {
		info, err := os.Stat(filepath.Join(got, name))
		if err != nil {
			t.Fatalf("missing %s in capture: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("%s is empty", name)
		}
	}
	for _, name := range []string{"heap.pprof", "goroutine.pprof"} {
		b, err := os.ReadFile(filepath.Join(got, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		// pprof protobuf profiles are gzip compressed.
		if len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
			t.Fatalf("%s is not a gzip pprof profile (prefix % x)", name, b[:min(4, len(b))])
		}
	}
	summary, err := os.ReadFile(filepath.Join(got, "memstats.txt"))
	if err != nil {
		t.Fatalf("read memstats.txt: %v", err)
	}
	for _, want := range []string{"heapAllocBytes=4194304", "heapObjects=1234", "numGC=42"} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("memstats.txt lacks %q:\n%s", want, summary)
		}
	}
}

func TestMemProfilerStaysSilentBelowThreshold(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 4, 20, 0, 0, time.UTC)
	p := testMemProfiler(dir, &now, 1<<20-1, 10)

	if got, ok := p.captureIfNeeded(testr.New(t)); ok {
		t.Fatalf("captured %q below the threshold", got)
	}
	if dirs := captureDirs(t, dir); len(dirs) != 0 {
		t.Fatalf("capture dirs = %v, want none", dirs)
	}
}

func TestMemProfilerRateLimitsAndPrunesCaptures(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 4, 20, 0, 0, time.UTC)
	p := testMemProfiler(dir, &now, 4<<20, 1234)
	log := testr.New(t)

	if _, ok := p.captureIfNeeded(log); !ok {
		t.Fatal("first capture did not happen")
	}
	// Within minInterval: no new capture.
	now = now.Add(9 * time.Minute)
	if got, ok := p.captureIfNeeded(log); ok {
		t.Fatalf("captured %q again within the minimum interval", got)
	}
	if dirs := captureDirs(t, dir); len(dirs) != 1 {
		t.Fatalf("capture dirs = %v after rate-limited poll, want 1", dirs)
	}
	// Past minInterval: a second capture, older one still kept (maxDumps=2).
	now = now.Add(2 * time.Minute)
	if _, ok := p.captureIfNeeded(log); !ok {
		t.Fatal("capture after the minimum interval did not happen")
	}
	// Third capture prunes the oldest.
	now = now.Add(11 * time.Minute)
	if _, ok := p.captureIfNeeded(log); !ok {
		t.Fatal("third capture did not happen")
	}
	dirs := captureDirs(t, dir)
	if len(dirs) != p.maxDumps {
		t.Fatalf("capture dirs = %v, want %d kept", dirs, p.maxDumps)
	}
	if strings.HasSuffix(dirs[0], "1766120400") { // 2026-12-19 04:20:00 UTC, the pruned one
		t.Fatalf("oldest capture was not pruned: %v", dirs)
	}
}

func TestMemProfilerDisabledWhenThresholdIsZero(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 4, 20, 0, 0, time.UTC)
	p := testMemProfiler(dir, &now, 4<<20, 1234)
	p.heapThreshold = 0

	if _, ok := p.captureIfNeeded(testr.New(t)); ok {
		t.Fatal("captured profiles with the threshold disabled")
	}
	if dirs := captureDirs(t, dir); len(dirs) != 0 {
		t.Fatalf("capture dirs = %v, want none", dirs)
	}
}

func TestNewMemProfilerFromEnvParsesOverrides(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(envMemProfileDir, dir)
	t.Setenv(envMemProfileHeapBytes, "1048576")
	t.Setenv(envMemProfileInterval, "5s")
	t.Setenv(envMemProfileMinInterval, "1m")
	t.Setenv(envMemProfileMaxDumps, "3")

	p := newMemProfilerFromEnv()
	if p.dir != dir || p.heapThreshold != 1<<20 || p.interval != 5*time.Second ||
		p.minInterval != time.Minute || p.maxDumps != 3 {
		t.Fatalf("unexpected profiler from env: %+v", p)
	}
}

func TestNewMemProfilerFromEnvDefaults(t *testing.T) {
	for _, name := range []string{envMemProfileDir, envMemProfileHeapBytes, envMemProfileInterval,
		envMemProfileMinInterval, envMemProfileMaxDumps} {
		t.Setenv(name, "")
	}
	p := newMemProfilerFromEnv()
	if p.heapThreshold != defaultMemProfileHeapBytes || p.interval != defaultMemProfileInterval ||
		p.minInterval != defaultMemProfileMinInterval || p.maxDumps != defaultMemProfileMaxDumps {
		t.Fatalf("unexpected default profiler: %+v", p)
	}
	if p.dir != os.TempDir() {
		t.Fatalf("dir = %q, want %q", p.dir, os.TempDir())
	}
}
