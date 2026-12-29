package managed

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
)

// geyseriteTiming is a field of the runner so that tests don't have to wait.
type geyseriteTiming struct {
	startup    time.Duration // how long it may take until players can join
	poll       time.Duration // how often to ask while it starts
	interval   time.Duration // how often to ask afterwards
	patience   time.Duration // how long to wait for an answer
	shutdown   time.Duration // how long it may take to send the players away
	minBackoff time.Duration // before the first new start
	maxBackoff time.Duration
	stable     time.Duration // after running this long, the next crash counts as the first one
}

var defaultGeyseriteTiming = geyseriteTiming{
	startup:    2 * time.Minute,
	poll:       250 * time.Millisecond,
	interval:   30 * time.Second,
	patience:   10 * time.Second,
	shutdown:   30 * time.Second,
	minBackoff: time.Second,
	maxBackoff: time.Minute,
	stable:     10 * time.Minute,
}

// geyseriteMisses is how many times in a row Geyserite may fail its health check
// before it is started again. One miss can be a busy machine, and a new start
// disconnects everybody.
const geyseriteMisses = 3

// errNotAsked is a health check that could not even start, such as without memory
// or while somebody replaces the program. It says nothing about the running one.
var errNotAsked = errors.New("the health check did not run")

// GeyseriteRunner runs Geyserite as a child process, for as long as Gate runs.
//
// Everything it wants to know comes from one question, `geyserite --health` in
// the folder of the running one: whether players can join after a start, and
// whether they still can. The log is only for people, so its level and wording
// don't matter here.
//
// A start that fails is an error of the config or the installation, and Start
// returns it. After that the runner never gives up: whatever ends or hangs is
// started again, so Bedrock never takes the Java players down with it.
type GeyseriteRunner struct {
	cfg    *bconfig.Config
	log    *slog.Logger
	timing geyseriteTiming

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewGeyserite returns a runner for the geyserite engine of cfg.
func NewGeyserite(cfg *bconfig.Config) *GeyseriteRunner {
	return &GeyseriteRunner{
		cfg:    cfg,
		log:    slog.Default().With("component", "geyserite.managed"),
		timing: defaultGeyseriteTiming,
	}
}

// EnsureKey generates the Floodgate key if it doesn't exist.
func (r *GeyseriteRunner) EnsureKey(ctx context.Context) error {
	return New(r.cfg).EnsureKey(ctx)
}

// Start returns once players can join, or with the reason why they can't.
func (r *GeyseriteRunner) Start(ctx context.Context) error {
	program, err := r.findProgram(ctx)
	if err != nil {
		return err
	}
	r.mu.Lock()
	if r.done != nil {
		r.mu.Unlock()
		return errors.New("geyserite already running")
	}
	process, err := r.prepare(program)
	if err != nil {
		r.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	r.cancel, r.done = cancel, done
	r.mu.Unlock()

	started := make(chan error, 1)
	go func() {
		defer close(done)
		defer cancel()
		r.supervise(ctx, process, started)
	}()
	if err := <-started; err != nil {
		r.Stop()
		return err
	}
	return nil
}

// Stop sends the players away and waits until Geyserite has ended.
func (r *GeyseriteRunner) Stop() {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.cancel, r.done = nil, nil
	r.mu.Unlock()
	if done == nil {
		return
	}
	cancel()
	<-done
}

// Done closes once nothing starts Geyserite again. That is only so after a stop.
func (r *GeyseriteRunner) Done() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.done
}

// Err is always nil, as the runner only ends when it is asked to.
func (r *GeyseriteRunner) Err() error { return nil }

// supervise runs Geyserite until ctx ends. It sends to started once: nil when
// players can join, or why the first start failed.
func (r *GeyseriteRunner) supervise(ctx context.Context, process *geyseriteProcess, started chan<- error) {
	hasStarted := false
	backoff := r.timing.minBackoff
	for {
		begin := time.Now()
		err := process.run(ctx, func() {
			if hasStarted {
				r.log.Info("bedrock players can join again")
				return
			}
			hasStarted = true
			started <- nil
		})
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if !hasStarted {
			started <- fmt.Errorf("geyserite did not start: %w", err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		if time.Since(begin) >= r.timing.stable {
			backoff = r.timing.minBackoff
		}
		r.log.Error("geyserite ended, all bedrock players are disconnected; starting it again",
			"error", err, "in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, r.timing.maxBackoff)
	}
}

// geyseriteProcess is what it takes to start Geyserite any number of times.
type geyseriteProcess struct {
	log     *slog.Logger
	timing  geyseriteTiming
	program string
	dir     string
	args    []string
	config  []byte
}

// findProgram returns the path of the program of the config, or else of one that
// Gate downloads.
func (r *GeyseriteRunner) findProgram(ctx context.Context) (string, error) {
	managed := r.cfg.GetManaged()
	if managed.Geyserite == nil {
		return "", fmt.Errorf("the managed engine is %q, not %q", managed.Engine, bconfig.ManagedEngineGeyserite)
	}
	settings := managed.Geyserite
	if settings.BinaryPath != "" {
		program, err := exec.LookPath(settings.BinaryPath)
		if err != nil {
			return "", fmt.Errorf("bedrock.managed.geyserite.binaryPath: %w", err)
		}
		// It runs in another folder, for which a relative path means something else.
		return filepath.Abs(program)
	}
	if settings.Version == "" {
		if program, err := exec.LookPath("geyserite"); err == nil {
			return filepath.Abs(program)
		}
	}
	dir, err := programDir()
	if err != nil {
		return "", err
	}
	geyserite := geyseriteProgram(dir)
	if settings.Version != "" {
		return geyserite.get(ctx, settings.Version)
	}
	_, path, err := choose(ctx, r.log, []program{geyserite})
	return path, err
}

func (r *GeyseriteRunner) prepare(program string) (*geyseriteProcess, error) {
	managed := r.cfg.GetManaged()
	settings := managed.Geyserite
	dir, err := r.makeDataDir()
	if err != nil {
		return nil, fmt.Errorf("bedrock.managed.geyserite.dataDir: %w", err)
	}
	config, err := r.renderConfig(managed.ConfigOverrides)
	if err != nil {
		return nil, err
	}

	args := []string{"--nogui"}
	if settings.MemoryLimit != "" {
		args = append(args, "-DgeyserMemoryLimit="+settings.MemoryLimit)
	}
	return &geyseriteProcess{
		log:     r.log,
		timing:  r.timing,
		program: program,
		dir:     dir,
		args:    append(args, settings.ExtraArgs...),
		config:  config,
	}, nil
}

// makeDataDir returns the directory for the data of Geyserite, which exists then.
// Nobody chose the default one, so it doesn't stop a Gate that can't write to its
// own directory, such as in a read-only container. The data is then next to the
// downloaded programs.
func (r *GeyseriteRunner) makeDataDir() (string, error) {
	// The key that players trust is in there, so it isn't for everybody.
	makeDir := func(name string) (string, error) {
		dir, err := filepath.Abs(name)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return dir, err
		}
		// It can also be there and still belong to somebody else.
		probe, err := os.CreateTemp(dir, ".writable-*")
		if err != nil {
			return dir, err
		}
		return dir, errors.Join(probe.Close(), os.Remove(probe.Name()))
	}
	chosen := r.cfg.GetManaged().Geyserite.DataDir
	dir, err := makeDir(chosen)
	if err == nil || chosen != bconfig.DefaultGeyserite.DataDir {
		return dir, err
	}
	programs, programsErr := programDir()
	if programsErr != nil {
		return "", err
	}
	other, otherErr := makeDir(filepath.Join(programs, "geyserite-data"))
	if otherErr != nil {
		return "", err
	}
	r.log.Warn("can't write to the default dataDir, using another one; keep it between starts, or set bedrock.managed.geyserite.dataDir",
		"dataDir", other, "reason", err)
	return other, nil
}

// renderConfig returns the config.yml. It only has what connects Geyserite to
// Gate, everything else keeps the default of Geyser. The layout is the one of
// version 4, as for the other engines, so that the same configOverrides work for
// all of them. Geyserite updates it, and also takes options by their new names.
// Only "java" can't stand next to its old name "remote", so it goes in there.
func (r *GeyseriteRunner) renderConfig(overrides map[string]any) ([]byte, error) {
	key, err := filepath.Abs(r.cfg.FloodgateKeyPath)
	if err != nil {
		return nil, err
	}
	host := extractHost(r.cfg.GeyserListenAddr)
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		// Gate listens everywhere, but nobody can connect to everywhere.
		host = "127.0.0.1"
	}
	remote := map[string]any{
		"address":          host,
		"port":             extractPort(r.cfg.GeyserListenAddr),
		"auth-type":        "floodgate",
		"forward-hostname": true,
	}
	config := map[string]any{
		"config-version": 4,
		"remote":         remote,
		"advanced": map[string]any{
			"java": map[string]any{"use-haproxy-protocol": true},
		},
		"floodgate-key-file": key,
	}
	mergeConfigMaps(config, overrides)
	if java, ok := config["java"].(map[string]any); ok {
		mergeConfigMaps(remote, java)
		delete(config, "java")
	}
	effective, err := bconfig.EffectiveBedrockTransport(config)
	if err != nil {
		return nil, fmt.Errorf("bedrock.managed.configOverrides: %w", err)
	}
	return yaml.Marshal(effective)
}

// run starts Geyserite and returns why it ended. It calls ready once players can
// join. If ctx ends, Geyserite sends the players away first.
func (p *geyseriteProcess) run(ctx context.Context, ready func()) error {
	// Geyserite writes the updated config back, so each start gets a new one.
	// One that belongs to somebody else can only be replaced, and one that is mounted
	// on its own can only be written into.
	file := filepath.Join(p.dir, "config.yml")
	if os.WriteFile(file, p.config, 0o600) != nil {
		if err := replaceFile(file, p.config, 0o600); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	stdout := &geyseriteOutput{log: p.log, level: slog.LevelInfo}
	// Geyserite only writes there if it can't use its log anymore, such as in a panic.
	stderr := &geyseriteOutput{log: p.log, level: slog.LevelError}
	cmd := exec.CommandContext(ctx, p.program, p.args...)
	cmd.Dir = p.dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Cancel = func() error { return askToStop(cmd.Process) }
	cmd.WaitDelay = p.timing.shutdown
	ownProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	p.log.Info("started geyserite", "pid", cmd.Process.Pid, "path", p.program, "dataDir", p.dir)

	ended := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		stdout.flush()
		stderr.flush()
		ended <- err
	}()

	deadline := time.Now().Add(p.timing.startup)
	isReady, misses, next := false, 0, p.timing.poll
	for {
		select {
		case err := <-ended:
			if err == nil {
				err = errors.New("nobody asked it to stop")
			}
			return err
		case <-time.After(next):
		}

		err := p.check(ctx)
		switch {
		case ctx.Err() != nil:
			// It is on its way out.
		case err == nil:
			misses, next = 0, p.timing.interval
			if !isReady {
				isReady = true
				ready()
			}
		case !isReady && time.Now().Before(deadline):
			// It still starts.
		case !isReady:
			err = fmt.Errorf("nobody could join within %s: %w", p.timing.startup, err)
			cancel(err)
			<-ended
			return err
		case errors.Is(err, errNotAsked):
			p.log.Warn("can't tell whether geyserite is healthy", "error", err)
		default:
			misses++
			p.log.Warn("geyserite failed its health check", "error", err, "misses", misses)
			if misses == geyseriteMisses {
				err = fmt.Errorf("nobody could join anymore: %w", err)
				cancel(err)
				<-ended
				return err
			}
		}
	}
}

// check asks the Geyserite that runs in the folder whether it takes players.
func (p *geyseriteProcess) check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, p.timing.patience)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.program, "--health")
	cmd.Dir = p.dir
	cmd.WaitDelay = time.Second
	answer, err := cmd.CombinedOutput()
	var failed *exec.ExitError
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return fmt.Errorf("no answer within %s", p.timing.patience)
	case errors.As(err, &failed):
		reason, _, _ := strings.Cut(strings.TrimSpace(string(answer)), "\n")
		return fmt.Errorf("%w: %s", err, reason)
	default:
		return fmt.Errorf("%w: %w", errNotAsked, err)
	}
}

// geyseriteLineLimit is far more than Geyserite writes in one line. Whatever is
// longer gets cut, but it is always read to its end: a child whose pipe is full
// stands still.
const geyseriteLineLimit = 64 << 10

// geyseriteOutput writes the lines of Geyserite to Gate's log, with their level.
type geyseriteOutput struct {
	log   *slog.Logger
	level slog.Level // of lines that don't name one, the same as the line before
	line  []byte
}

func (o *geyseriteOutput) Write(data []byte) (int, error) {
	length := len(data)
	for {
		line, rest, complete := bytes.Cut(data, []byte{'\n'})
		o.line = append(o.line, line[:min(len(line), geyseriteLineLimit-len(o.line))]...)
		if !complete {
			return length, nil
		}
		o.flush()
		data = rest
	}
}

func (o *geyseriteOutput) flush() {
	line := strings.TrimRight(string(o.line), "\r")
	o.line = o.line[:0]
	if level, message, ok := parseGeyseriteLine(line); ok {
		o.level, line = level, message
	}
	if strings.TrimSpace(line) != "" {
		o.log.Log(context.Background(), o.level, line)
	}
}

// parseGeyseriteLine takes the time and the level off a line such as
// "[12:34:56 WARN] In use", as Gate's log has both.
func parseGeyseriteLine(line string) (slog.Level, string, bool) {
	const clock = "[15:04:05 "
	if len(line) < len(clock) || line[0] != '[' || line[len(clock)-1] != ' ' {
		return 0, "", false
	}
	name, message, ok := strings.Cut(line[len(clock):], "] ")
	if !ok {
		return 0, "", false
	}
	switch name {
	case "ERROR":
		return slog.LevelError, message, true
	case "WARN":
		return slog.LevelWarn, message, true
	case "INFO":
		return slog.LevelInfo, message, true
	case "DEBUG", "TRACE":
		return slog.LevelDebug, message, true
	}
	return 0, "", false
}
