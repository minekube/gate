//go:build unix

package managed

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
	"go.minekube.com/gate/pkg/internal/program"
)

// fakeGeyserite makes this test program behave like Geyserite when a runner
// starts it, so that the tests have a real process with pipes and signals.
const fakeGeyserite = "GATE_TEST_FAKE_GEYSERITE"

func TestMain(m *testing.M) {
	if os.Getenv(fakeGeyserite) != "" {
		os.Exit(runFakeGeyserite(os.Args[1:]))
	}
	// For the children, once for all tests, so that they can run at the same time
	_ = os.Setenv(fakeGeyserite, "1")
	os.Exit(m.Run())
}

// runFakeGeyserite works in its current folder: "health" is there while it takes
// players, "starts" gets a line for each start, and "stopped" says that it was
// asked to stop.
func runFakeGeyserite(args []string) int {
	if slices.Contains(args, "--health") {
		if state, _ := os.ReadFile("health"); string(state) != "ok" {
			fmt.Fprintln(os.Stderr, "Geyserite takes no players")
			return 1
		}
		return 0
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	starts, err := os.OpenFile("starts", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 9
	}
	fmt.Fprintf(starts, "%d %s\n", os.Getpid(), strings.Join(args, " "))
	_ = starts.Close()

	fmt.Println("[12:34:56 INFO] Loading")
	fmt.Println("[12:34:56 WARN] In use")
	fmt.Println("and more of it")
	switch {
	case slices.Contains(args, "-Dfake=refuse"):
		fmt.Println("[12:34:56 ERROR] The config is wrong")
		return 1
	case slices.Contains(args, "-Dfake=never-ready"):
	case slices.Contains(args, "-Dfake=long-line"):
		fmt.Println("[12:34:56 INFO] " + strings.Repeat("x", 5<<20))
		fmt.Println("[12:34:56 INFO] after the long line")
		_ = os.WriteFile("health", []byte("ok"), 0o600)
	default:
		_ = os.WriteFile("health", []byte("ok"), 0o600)
	}
	<-stop
	_ = os.Remove("health")
	_ = os.WriteFile("stopped", nil, 0o600)
	return 0
}

type testLog struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *testLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *testLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

func newTestGeyserite(t *testing.T, extraArgs ...string) (*GeyseriteRunner, string, *testLog) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	runner := NewGeyserite(&bconfig.Config{
		GeyserListenAddr: "localhost:25567",
		FloodgateKeyPath: "floodgate.pem",
		Managed: &bconfig.ManagedGeyser{
			Enabled: true,
			Engine:  bconfig.ManagedEngineGeyserite,
			Geyserite: &bconfig.Geyserite{
				BinaryPath: os.Args[0], DataDir: dir, MemoryLimit: "128m", ExtraArgs: extraArgs,
			},
		},
	})
	log := &testLog{}
	runner.log = slog.New(slog.NewTextHandler(log, nil))
	runner.timing = geyseriteTiming{
		startup: 20 * time.Second, poll: 5 * time.Millisecond, interval: 10 * time.Millisecond,
		patience: 10 * time.Second, shutdown: 10 * time.Second,
		minBackoff: 5 * time.Millisecond, maxBackoff: 20 * time.Millisecond, stable: time.Hour,
	}
	t.Cleanup(runner.Stop)
	return runner, dir, log
}

// starts returns the process ids and arguments of every start so far.
func starts(t *testing.T, dir string) (pids []int, args []string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, "starts"))
	require.NoError(t, err)
	for line := range strings.Lines(string(content)) {
		pid, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		number, err := strconv.Atoi(pid)
		require.NoError(t, err)
		pids, args = append(pids, number), append(args, rest)
	}
	return pids, args
}

func TestGeyseriteStartsAndStops(t *testing.T) {
	t.Parallel()
	runner, dir, log := newTestGeyserite(t, "-DgeyserSignalingAddress=0.0.0.0")
	require.NoError(t, runner.Start(context.Background()))
	require.Error(t, runner.Start(context.Background()), "it already runs")

	pids, args := starts(t, dir)
	require.Equal(t, []string{"--nogui -DgeyserMemoryLimit=128m -DgeyserSignalingAddress=0.0.0.0"}, args)
	require.FileExists(t, filepath.Join(dir, "config.yml"))

	done := runner.Done()
	select {
	case <-done:
		t.Fatal("Done closed while it runs")
	default:
	}
	runner.Stop()
	<-done
	require.FileExists(t, filepath.Join(dir, "stopped"), "it was not asked to stop")
	require.ErrorIs(t, syscall.Kill(pids[0], 0), syscall.ESRCH, "the process is still there")

	text := log.String()
	require.Contains(t, text, "level=INFO msg=Loading")
	require.Contains(t, text, `level=WARN msg="In use"`)
	require.Contains(t, text, `level=WARN msg="and more of it"`)
	require.NoError(t, runner.Start(context.Background()), "it can start again after a stop")
}

func TestGeyseriteStopsWithItsContext(t *testing.T) {
	t.Parallel()
	runner, dir, _ := newTestGeyserite(t)
	ctx, cancel := context.WithCancel(context.Background())
	require.NoError(t, runner.Start(ctx))
	done := runner.Done()
	cancel()
	<-done
	require.FileExists(t, filepath.Join(dir, "stopped"))
}

func TestGeyseriteReportsAStartThatFails(t *testing.T) {
	t.Parallel()
	runner, dir, log := newTestGeyserite(t, "-Dfake=refuse")
	err := runner.Start(context.Background())
	require.ErrorContains(t, err, "geyserite did not start: exit status 1")
	pids, _ := starts(t, dir)
	require.Len(t, pids, 1, "a wrong config doesn't get better")
	require.Contains(t, log.String(), `level=ERROR msg="The config is wrong"`)
}

func TestGeyseriteStartHasALimit(t *testing.T) {
	t.Parallel()
	runner, dir, _ := newTestGeyserite(t, "-Dfake=never-ready")
	runner.timing.startup = 300 * time.Millisecond
	err := runner.Start(context.Background())
	require.ErrorContains(t, err, "nobody could join within 300ms")
	require.ErrorContains(t, err, "Geyserite takes no players", "the reason is missing")
	require.FileExists(t, filepath.Join(dir, "stopped"), "it was left running")
}

func TestGeyseriteStartCanBeCancelled(t *testing.T) {
	t.Parallel()
	runner, dir, _ := newTestGeyserite(t, "-Dfake=never-ready")
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- runner.Start(ctx) }()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(dir, "starts"))
		return err == nil
	}, 10*time.Second, 5*time.Millisecond)
	cancel()
	require.ErrorIs(t, <-result, context.Canceled)
}

func TestGeyseriteIsStartedAgainAfterACrash(t *testing.T) {
	t.Parallel()
	runner, dir, log := newTestGeyserite(t)
	require.NoError(t, runner.Start(context.Background()))
	config := filepath.Join(dir, "config.yml")
	rendered, err := os.ReadFile(config)
	require.NoError(t, err)

	for crash := 1; crash <= 3; crash++ {
		// As Geyserite does, which writes its own version of the config back.
		require.NoError(t, os.WriteFile(config, []byte("changed: true"), 0o600))
		pids, _ := starts(t, dir)
		require.NoError(t, syscall.Kill(pids[len(pids)-1], syscall.SIGKILL))
		require.Eventually(t, func() bool {
			pids, _ := starts(t, dir)
			return len(pids) == crash+1 && strings.Count(log.String(), "bedrock players can join again") == crash
		}, 10*time.Second, 5*time.Millisecond, "log:\n%s", log)
		again, err := os.ReadFile(config)
		require.NoError(t, err)
		require.Equal(t, string(rendered), string(again))
	}
	require.Contains(t, log.String(), "signal: killed")
	select {
	case <-runner.Done():
		t.Fatal("a crash must not end the runner, as that would stop Gate")
	default:
	}
}

func TestGeyseriteIsStartedAgainIfItHangs(t *testing.T) {
	t.Parallel()
	runner, dir, log := newTestGeyserite(t)
	require.NoError(t, runner.Start(context.Background()))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "health"), []byte("bad"), 0o600))
	require.Eventually(t, func() bool {
		pids, _ := starts(t, dir)
		return len(pids) == 2
	}, 10*time.Second, 5*time.Millisecond, "log:\n%s", log)
	require.Contains(t, log.String(), "misses=3")
	require.Contains(t, log.String(), "nobody could join anymore")
}

func TestGeyseriteSurvivesAMissedHealthCheck(t *testing.T) {
	t.Parallel()
	runner, dir, log := newTestGeyserite(t)
	runner.timing.interval = 150 * time.Millisecond
	require.NoError(t, runner.Start(context.Background()))
	health := filepath.Join(dir, "health")
	require.NoError(t, os.WriteFile(health, []byte("bad"), 0o600))
	require.Eventually(t, func() bool { return strings.Contains(log.String(), "misses=1") }, 10*time.Second, time.Millisecond)
	require.NoError(t, os.WriteFile(health, []byte("ok"), 0o600))
	time.Sleep(4 * runner.timing.interval)
	pids, _ := starts(t, dir)
	require.Len(t, pids, 1, "log:\n%s", log)
}

func TestGeyseriteSurvivesAMissingProgram(t *testing.T) {
	t.Parallel()
	runner, dir, log := newTestGeyserite(t)
	program := filepath.Join(t.TempDir(), "geyserite")
	self, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)
	require.NoError(t, os.Symlink(self, program))
	runner.cfg.Managed.Geyserite.BinaryPath = program
	require.NoError(t, runner.Start(context.Background()))
	require.NoError(t, os.Remove(program))
	require.Eventually(t, func() bool {
		return strings.Count(log.String(), "can't tell whether geyserite is healthy") > geyseriteMisses
	}, 10*time.Second, 5*time.Millisecond, "log:\n%s", log)
	pids, _ := starts(t, dir)
	require.Len(t, pids, 1, "the one that runs is fine")
}

func TestGeyseriteNeverWaitsForItsLog(t *testing.T) {
	t.Parallel()
	runner, _, log := newTestGeyserite(t, "-Dfake=long-line")
	require.NoError(t, runner.Start(context.Background()), "a full pipe stops it")
	// It can be healthy a moment before Gate has read its last line
	require.Eventually(t, func() bool {
		return strings.Contains(log.String(), "after the long line")
	}, 10*time.Second, time.Millisecond)
	require.Less(t, len(log.String()), 2*program.LineLimit)
}

func TestGeyseriteNeedsItsProgram(t *testing.T) {
	runner, _, _ := newTestGeyserite(t)
	runner.cfg.Managed.Geyserite.BinaryPath = "geyserite-that-nobody-has"
	require.ErrorContains(t, runner.Start(context.Background()), "bedrock.managed.geyserite.binaryPath")

	// A name is looked up like any other command
	folder := t.TempDir()
	self, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)
	require.NoError(t, os.Symlink(self, filepath.Join(folder, "geyserite")))
	t.Setenv("PATH", folder)
	runner.cfg.Managed.Geyserite.BinaryPath = ""
	require.NoError(t, runner.Start(context.Background()))
}

func TestGeyseriteConfigOfSomebodyElseIsReplaced(t *testing.T) {
	runner, dir, _ := newTestGeyserite(t)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	file := filepath.Join(dir, "config.yml")
	require.NoError(t, os.WriteFile(file, []byte("old"), 0o400))
	if runtime.GOOS == "windows" {
		require.NoError(t, os.Chmod(file, 0o600)) // There, a read-only file can't be replaced
	}
	require.NoError(t, runner.Start(context.Background()))
	content, err := os.ReadFile(file)
	require.NoError(t, err)
	require.NotEqual(t, "old", string(content))
}

func TestGeyseriteDataDirThatCanNotBeWritten(t *testing.T) {
	folder, cache := t.TempDir(), t.TempDir()
	t.Chdir(folder)
	for _, name := range []string{"XDG_CACHE_HOME", "HOME", "LocalAppData"} {
		t.Setenv(name, cache)
	}
	runner, _, log := newTestGeyserite(t)
	geyserite := runner.cfg.Managed.Geyserite
	geyserite.DataDir = bconfig.DefaultGeyserite.DataDir

	dir, err := runner.makeDataDir()
	require.NoError(t, err)
	expected, err := filepath.Abs(geyserite.DataDir)
	require.NoError(t, err)
	require.Equal(t, expected, dir)
	require.Empty(t, log.String())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries)

	programs, err := program.Dir("bedrock")
	require.NoError(t, err)
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		// It is there, but belongs to somebody else
		require.NoError(t, os.Chmod(dir, 0o500))
		other, err := runner.makeDataDir()
		require.NoError(t, err)
		require.Equal(t, filepath.Join(programs, "geyserite-data"), other)
	}

	// A file with its name is in the way on every system, unlike missing rights
	require.NoError(t, os.Remove(dir))
	require.NoError(t, os.WriteFile(dir, nil, 0o600))
	dir, err = runner.makeDataDir()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(programs, "geyserite-data"), dir)
	require.DirExists(t, dir)
	require.Contains(t, log.String(), "can't write to the default dataDir")

	// Who chose a directory gets that one or an error
	geyserite.DataDir = filepath.Join(folder, ".geyserite", "chosen")
	_, err = runner.prepare(os.Args[0])
	require.ErrorContains(t, err, "bedrock.managed.geyserite.dataDir")
}

func TestGeyseriteConfig(t *testing.T) {
	t.Parallel()
	render := func(t *testing.T, listen string, overrides map[string]any) map[string]any {
		t.Helper()
		runner := NewGeyserite(&bconfig.Config{GeyserListenAddr: listen, FloodgateKeyPath: "keys/floodgate.pem"})
		content, err := runner.renderConfig(overrides)
		require.NoError(t, err)
		var config map[string]any
		require.NoError(t, yaml.Unmarshal(content, &config))
		return config
	}
	key, err := filepath.Abs("keys/floodgate.pem")
	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"config-version":     4,
		"bedrock":            map[string]any{"transport": "both", "webrtc-port": 19133},
		"remote":             map[string]any{"address": "localhost", "port": 25567, "auth-type": "floodgate", "forward-hostname": true},
		"advanced":           map[string]any{"java": map[string]any{"use-haproxy-protocol": true}},
		"floodgate-key-file": key,
	}, render(t, "localhost:25567", nil))

	for listen, address := range map[string]string{
		"0.0.0.0:1": "127.0.0.1", "[::]:1": "127.0.0.1", ":1": "127.0.0.1", "10.0.0.5:1": "10.0.0.5", "[::1]:1": "::1",
	} {
		require.Equal(t, address, render(t, listen, nil)["remote"].(map[string]any)["address"], listen)
	}

	overrides := map[string]any{
		"bedrock":     map[string]any{"port": 25565},
		"advanced":    map[string]any{"java": map[string]any{"disable-compression": false}},
		"max-players": 7,
	}
	config := render(t, "localhost:25567", overrides)
	require.Equal(t, map[string]any{"port": 25565, "transport": "both", "webrtc-port": 25566}, config["bedrock"])
	require.Equal(t, map[string]any{"use-haproxy-protocol": true, "disable-compression": false}, config["advanced"].(map[string]any)["java"])
	require.Equal(t, 7, config["max-players"])
	require.Equal(t, map[string]any{"port": 25565}, overrides["bedrock"], "the operator's config was changed")

	for _, name := range []string{"remote", "java"} {
		overrides := map[string]any{name: map[string]any{"forward-hostname": false}}
		config := render(t, "localhost:25567", overrides)
		require.Equal(t, map[string]any{"address": "localhost", "port": 25567, "auth-type": "floodgate", "forward-hostname": false}, config["remote"], name)
		require.NotContains(t, config, "java")
		require.Equal(t, map[string]any{name: map[string]any{"forward-hostname": false}}, overrides, "the operator's config was changed")
	}

	runner := NewGeyserite(&bconfig.Config{GeyserListenAddr: "localhost:25567"})
	_, err = runner.renderConfig(map[string]any{"bedrock": map[string]any{"port": 19133, "webrtc-port": 19133}})
	require.ErrorContains(t, err, "bedrock.managed.configOverrides")
}

func TestParseGeyseriteLine(t *testing.T) {
	for line, want := range map[string]slog.Level{
		"[12:34:56 ERROR] a [b] c": slog.LevelError,
		"[12:34:56 WARN] a [b] c":  slog.LevelWarn,
		"[12:34:56 INFO] a [b] c":  slog.LevelInfo,
		"[12:34:56 TRACE] a [b] c": slog.LevelDebug,
	} {
		level, message, ok := parseGeyseriteLine(line)
		require.True(t, ok, line)
		require.Equal(t, want, level)
		require.Equal(t, "a [b] c", message)
	}
	for _, line := range []string{"", "[", "text", "[12:34:56 LOUD] a", "[12:34:56 INFO", "thread 'main' panicked at src/main.rs:1:1:"} {
		_, _, ok := parseGeyseriteLine(line)
		require.False(t, ok, line)
	}
}
