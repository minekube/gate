//go:build unix

package vivianite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/internal/program"
	"go.minekube.com/gate/pkg/util/loopback"
)

// fakeVivianite makes this test program behave like Vivianite when a server starts
// it, so that the tests have a real process with pipes, ports and signals. It is the
// folder of the test, in which "starts" gets a line for each start and "refuse"
// makes it fail. Its backends answer with their own name.
const fakeVivianite = "GATE_TEST_FAKE_VIVIANITE"

func TestMain(m *testing.M) {
	if folder := os.Getenv(fakeVivianite); folder != "" {
		os.Exit(runFake(folder))
	}
	os.Exit(m.Run())
}

func runFake(folder string) int {
	content, err := os.ReadFile(os.Args[2])
	if os.Args[1] != "--config" || err != nil {
		return 2
	}
	starts, _ := os.OpenFile(filepath.Join(folder, "starts"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	fmt.Fprintf(starts, "%d %s\n", os.Getpid(), content)
	_ = starts.Close()
	if reason, err := os.ReadFile(filepath.Join(folder, "refuse")); err == nil {
		if string(reason) != "" {
			fmt.Fprintf(os.Stderr, "ERROR %s\n", reason)
			return 1
		}
		time.Sleep(time.Hour) // It never listens
	}
	var config struct {
		Backends []struct{ Name, Bind string }
	}
	if json.Unmarshal(content, &config) != nil {
		return 3
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	for _, backend := range config.Backends {
		listener, err := net.Listen("tcp", backend.Bind)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR can't listen on %s: %v\n", backend.Bind, err)
			return 1
		}
		fmt.Fprintf(os.Stderr, "INFO backend %q: %s\n", backend.Name, backend.Bind)
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				fmt.Fprintf(os.Stderr, "WARN backend %q: there is no way from 1.21.4 to the server, which has 1.7.6\n", backend.Name)
				_, _ = io.WriteString(conn, backend.Name)
				_ = conn.Close()
			}
		}()
	}
	<-stop
	_ = os.WriteFile(filepath.Join(folder, "stopped"), nil, 0o600)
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

// newTest returns a server with the fake program, and the folder of that.
func newTest(t *testing.T, opts Options) (*Server, string, *testLog) {
	t.Helper()
	folder := t.TempDir()
	t.Setenv(fakeVivianite, folder)
	log := &testLog{}
	alloc, err := loopback.Default()
	require.NoError(t, err)
	opts.Log = slog.New(slog.NewTextHandler(log, nil))
	opts.Reserve = func(string) (string, func(), error) { return alloc.Reserve() }
	if opts.BinaryPath == "" && opts.Mirror == "" {
		opts.BinaryPath = os.Args[0]
	}
	s := New(opts)
	s.timing = timing{
		startup: 20 * time.Second, shutdown: 10 * time.Second,
		minBackoff: 5 * time.Millisecond, maxBackoff: 20 * time.Millisecond, stable: time.Hour,
	}
	return s, folder, log
}

// run starts a server, and returns what stops it.
func run(t *testing.T, s *Server) (stop func(), err error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = s.Start(ctx)
	}()
	stop = func() { cancel(); <-ended }
	t.Cleanup(stop)
	return stop, s.WaitReady(context.Background())
}

func ask(t *testing.T, s *Server, name string) string {
	t.Helper()
	address, err := s.BackendDialAddress(name)
	require.NoError(t, err)
	conn, err := net.Dial("tcp", address)
	require.NoError(t, err)
	defer conn.Close()
	answer, _ := io.ReadAll(conn)
	return string(answer)
}

func pids(t *testing.T, folder string) (all []int, configs []string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(folder, "starts"))
	require.NoError(t, err)
	for line := range strings.Lines(string(content)) {
		var pid int
		_, err := fmt.Sscanf(line, "%d ", &pid)
		require.NoError(t, err)
		_, config, _ := strings.Cut(strings.TrimSpace(line), " ")
		all, configs = append(all, pid), append(configs, config)
	}
	return all, configs
}

var lobbies = []Backend{{Name: "Lobby", Address: "127.0.0.1:25566", Forwarding: "velocity"}, {Name: "games", Address: "127.0.0.1:25567"}}

func TestStaticBackendsShareAProcess(t *testing.T) {
	s, folder, log := newTest(t, Options{Backends: lobbies})
	stop, err := run(t, s)
	require.NoError(t, err, log)
	require.Equal(t, "Lobby", ask(t, s, "lobby"))
	require.Equal(t, "games", ask(t, s, "games"))
	_, err = s.BackendDialAddress("other")
	require.ErrorIs(t, err, ErrNoSuchBackend)

	started, configs := pids(t, folder)
	require.Len(t, started, 1)
	require.Contains(t, configs[0], `{"name":"Lobby","address":"127.0.0.1:25566","forwarding":"velocity","bind":"127.0.0.1:`)
	stop()
	require.FileExists(t, filepath.Join(folder, "stopped"), "it was not asked to stop")
	require.ErrorIs(t, syscall.Kill(started[0], 0), syscall.ESRCH, "the process is still there")
	_, err = s.BackendDialAddress("lobby")
	require.ErrorIs(t, err, ErrNotRunning)
	require.NotContains(t, log.String(), "ended", "a stop is not a crash")
}

func TestDynamicBackendsHaveTheirOwnProcess(t *testing.T) {
	s, folder, _ := newTest(t, Options{MaxDynamicBackends: 2, Bind: "127.0.0.1:1"})
	_, err := s.AddBackend(context.Background(), lobbies[0])
	require.ErrorIs(t, err, ErrNotRunning)
	stop, err := run(t, s)
	require.NoError(t, err)
	require.NoFileExists(t, filepath.Join(folder, "starts"), "nobody needs a process yet")

	for _, backend := range lobbies {
		address, err := s.AddBackend(context.Background(), backend)
		require.NoError(t, err)
		published, err := s.BackendDialAddress(backend.Name)
		require.NoError(t, err)
		require.Equal(t, address, published)
		require.Equal(t, backend.Name, ask(t, s, backend.Name))
	}
	_, err = s.AddBackend(context.Background(), Backend{Name: "LOBBY", Address: "127.0.0.1:1"})
	require.ErrorContains(t, err, "already")
	_, err = s.AddBackend(context.Background(), Backend{Name: "third", Address: "127.0.0.1:1"})
	require.ErrorIs(t, err, ErrBackendsExhausted)

	require.NoError(t, s.RemoveBackend(context.Background(), "lobby"))
	require.ErrorIs(t, s.RemoveBackend(context.Background(), "lobby"), ErrNoSuchBackend)
	started, _ := pids(t, folder)
	require.Len(t, started, 2)
	require.ErrorIs(t, syscall.Kill(started[0], 0), syscall.ESRCH)
	require.NoError(t, syscall.Kill(started[1], 0))
	require.Equal(t, "games", ask(t, s, "games"))
	_, err = s.AddBackend(context.Background(), Backend{Name: "third", Address: "127.0.0.1:1"})
	require.NoError(t, err, "a place is free again")
	stop()
	started, _ = pids(t, folder)
	for _, pid := range started {
		require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH)
	}
}

func TestIsStartedAgainAfterACrash(t *testing.T) {
	s, folder, log := newTest(t, Options{Backends: lobbies})
	_, err := run(t, s)
	require.NoError(t, err)
	_, err = s.AddBackend(context.Background(), Backend{Name: "dynamic", Address: "127.0.0.1:1"})
	require.NoError(t, err)
	for crash := 1; crash <= 4; crash++ {
		started, _ := pids(t, folder)
		require.NoError(t, syscall.Kill(started[crash-1], syscall.SIGKILL))
		require.Eventually(t, func() bool {
			return strings.Count(log.String(), "vivianite translates again") == crash
		}, 10*time.Second, time.Millisecond, "log:\n%s", log)
	}
	require.Equal(t, "Lobby", ask(t, s, "lobby"))
	require.Equal(t, "dynamic", ask(t, s, "dynamic"))
	require.Contains(t, log.String(), "signal: killed")

	// While it is gone, joins say so
	require.NoError(t, os.WriteFile(filepath.Join(folder, "refuse"), []byte("no memory"), 0o600))
	started, _ := pids(t, folder)
	for _, pid := range started {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	require.Eventually(t, func() bool {
		_, err := s.BackendDialAddress("lobby")
		return err != nil && strings.Contains(err.Error(), "starts again: exit status 1: no memory")
	}, 10*time.Second, time.Millisecond)
}

func TestAStartThatFailsSaysWhy(t *testing.T) {
	s, folder, log := newTest(t, Options{Backends: lobbies})
	refuse := filepath.Join(folder, "refuse")
	require.NoError(t, os.WriteFile(refuse, []byte("config.json: a mistake"), 0o600))
	_, err := run(t, s)
	require.EqualError(t, err, "vivianite did not start: exit status 1: config.json: a mistake")
	started, _ := pids(t, folder)
	require.Len(t, started, firstStarts)
	require.NotContains(t, log.String(), "starting it again")

	s, folder, _ = newTest(t, Options{})
	_, err = run(t, s)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "refuse"), nil, 0o600))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = s.AddBackend(ctx, lobbies[0])
	require.ErrorIs(t, err, context.DeadlineExceeded)
	started, _ = pids(t, folder)
	require.ErrorIs(t, syscall.Kill(started[0], 0), syscall.ESRCH, "it was left running")
	require.NoError(t, os.Remove(filepath.Join(folder, "refuse")))
	_, err = s.AddBackend(context.Background(), lobbies[0])
	require.NoError(t, err, "its name is free again")
}

// Somebody else who listens on the address must never count as Vivianite.
func TestAPortOfSomebodyElse(t *testing.T) {
	ports, err := loopback.Default()
	require.NoError(t, err)
	other, err := ports.Listen()
	require.NoError(t, err)
	defer other.Close()
	s, _, _ := newTest(t, Options{Backends: lobbies[:1], Bind: other.Addr().String()})
	_, err = run(t, s)
	require.ErrorContains(t, err, "can't listen on "+other.Addr().String())

	s, folder, _ := newTest(t, Options{Backends: lobbies[:1]})
	reserve, calls := s.opts.Reserve, 0
	s.opts.Reserve = func(host string) (string, func(), error) {
		if calls++; calls == 1 {
			return other.Addr().String(), func() {}, nil
		}
		return reserve(host)
	}
	_, err = run(t, s)
	require.NoError(t, err, "the next start has another port")
	started, _ := pids(t, folder)
	require.Len(t, started, 2)
	require.Equal(t, "Lobby", ask(t, s, "lobby"))
}

func TestAFixedPortIsForOneServer(t *testing.T) {
	s, _, _ := newTest(t, Options{Backends: lobbies, Bind: "127.0.0.1:25590"})
	_, err := run(t, s)
	require.ErrorContains(t, err, "via.bind")
}

func TestServersThatAreTooOld(t *testing.T) {
	const hint = "for older ones set via.engine to vialite"
	s, _, log := newTest(t, Options{Backends: lobbies[:1]})
	_, err := run(t, s)
	require.NoError(t, err)
	require.NotContains(t, log.String(), hint)
	for range 3 {
		ask(t, s, "lobby")
	}
	require.Eventually(t, func() bool { return strings.Count(log.String(), "level=WARN") == 3 }, 10*time.Second, time.Millisecond)
	require.Equal(t, 1, strings.Count(log.String(), hint), "once is enough")
	_, err = s.AddBackend(context.Background(), Backend{Name: "old", Address: "127.0.0.1:1", Version: "1.7.10"})
	require.NoError(t, err, "players of the same version can join")
	require.Contains(t, log.String(), `reason="backend \"old\" has version 1.7.10"`)
}

func TestLevels(t *testing.T) {
	for line, want := range map[string]slog.Level{
		`INFO a b`: slog.LevelInfo, `WARN a b`: slog.LevelWarn, `ERROR a b`: slog.LevelError,
	} {
		level, message := parseLine(line)
		require.Equal(t, want, level)
		require.Equal(t, "a b", message)
	}
	level, message := parseLine("thread 'main' panicked at src/main.rs:1:1:")
	require.Equal(t, slog.LevelError, level)
	require.Equal(t, "thread 'main' panicked at src/main.rs:1:1:", message)
}

// publish has this test program as a release of Vivianite.
func publish(t *testing.T) (mirror *httptest.Server, files map[string][]byte, publish func(version string)) {
	t.Helper()
	asset := program.NativeAsset("vivianite", runtime.GOOS, runtime.GOARCH)
	if asset == "" {
		t.Skip("there is no Vivianite for this system")
	}
	for _, name := range []string{"XDG_CACHE_HOME", "HOME"} {
		t.Setenv(name, t.TempDir())
	}
	content, err := os.ReadFile(os.Args[0])
	require.NoError(t, err)
	files = map[string][]byte{}
	mirror = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if file, ok := files[r.URL.Path]; ok {
			_, _ = w.Write(file)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(mirror.Close)
	return mirror, files, func(version string) {
		about := fmt.Appendf(nil, `{"version":%q,"minecraft":"26.4.1","protocol":777}`, version)
		folder := "/download/v" + version + "/"
		files["/latest/download/versions.json"], files[folder+"versions.json"] = about, about
		files[folder+asset] = content
		files[folder+"SHA256SUMS"] = fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(content), asset)
	}
}

func TestDownloadsTheNewestRelease(t *testing.T) {
	mirror, files, release := publish(t)
	release("0.1.0")
	start := func(opts Options) (string, error) {
		opts.Mirror, opts.Backends = mirror.URL+"/", lobbies
		s, _, log := newTest(t, opts)
		stop, err := run(t, s)
		if err == nil {
			require.Equal(t, "Lobby", ask(t, s, "lobby"))
		}
		stop()
		return log.String(), err
	}
	log, err := start(Options{})
	require.NoError(t, err)
	require.Contains(t, log, `msg="running vivianite" version=0.1.0 newestMinecraft=26.4.1`)
	release("0.2.0")
	log, err = start(Options{Offline: true})
	require.NoError(t, err)
	require.Contains(t, log, "version=0.1.0", "offline never asks for a newer one")
	_, err = start(Options{Offline: true, Version: "0.2.0"})
	require.ErrorContains(t, err, "via.offline")
	log, err = start(Options{})
	require.NoError(t, err)
	require.Contains(t, log, "version=0.2.0")

	// What doesn't have the checksum of its release never runs
	release("0.3.0")
	for name := range files {
		if strings.Contains(name, "/v0.3.0/vivianite-") {
			files[name] = []byte("something else")
		}
	}
	_, err = start(Options{Version: "0.3.0"})
	require.ErrorContains(t, err, "checksum")

	clear(files)
	log, err = start(Options{})
	require.NoError(t, err, "without the internet")
	require.Contains(t, log, "using what was downloaded before")
	require.Contains(t, log, "version=0.2.0")
	_, err = start(Options{Version: "v0.1.0"})
	require.NoError(t, err, "a pin that is there needs no internet")
}

func TestFindsTheInstalledProgram(t *testing.T) {
	for _, name := range []string{"XDG_CACHE_HOME", "HOME"} {
		t.Setenv(name, t.TempDir())
	}
	folder := t.TempDir()
	self, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)
	require.NoError(t, os.Symlink(self, filepath.Join(folder, "vivianite")))
	t.Setenv("PATH", folder)
	s, _, _ := newTest(t, Options{Offline: true, Installed: true, Mirror: "http://127.0.0.1:1"})
	path, err := s.findProgram(context.Background())
	require.NoError(t, err)
	require.Equal(t, filepath.Join(folder, "vivianite"), path)

	s.opts.Installed = false
	_, err = s.findProgram(context.Background())
	require.ErrorContains(t, err, "neither installed nor")
	s.opts.BinaryPath = "vivianite-that-nobody-has"
	_, err = s.findProgram(context.Background())
	require.ErrorContains(t, err, "via.binaryPath")
}

func TestStopWhileItStarts(t *testing.T) {
	s, folder, _ := newTest(t, Options{Backends: lobbies})
	require.NoError(t, os.WriteFile(filepath.Join(folder, "refuse"), nil, 0o600))
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- s.Start(ctx) }()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(folder, "starts"))
		return err == nil
	}, 10*time.Second, time.Millisecond)
	cancel()
	err := <-result
	require.Truef(t, errors.Is(err, context.Canceled) || errors.Is(err, ErrNotRunning), "%v", err)
}
