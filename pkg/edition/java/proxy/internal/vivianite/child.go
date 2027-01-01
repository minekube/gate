package vivianite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"go.minekube.com/gate/pkg/internal/program"
)

// firstStarts is how often to try it until the first start counts as failed. The
// port can be gone between the moment it is found and the one it is used in, and the
// next start gets another one.
const firstStarts = 3

// child is a process of Vivianite for some backends. It is started again for as long
// as nobody stops it.
type child struct {
	log      *slog.Logger
	timing   timing
	path     string
	bind     string
	backends []Backend
	memory   uint64 // the most bytes of data, 0 means no limit
	reserve  func(host string) (string, func(), error)
	tooOld   sync.Once

	cancel context.CancelFunc
	ctx    context.Context
	done   chan struct{} // closed once nothing runs anymore, nil if nothing ever did

	mu        sync.Mutex
	addresses map[string]string // by the name of the backend, empty while it doesn't run
	problem   error             // why it doesn't run
}

// newChild needs the lock of the server.
func (s *Server) newChild(bind string, backends []Backend) *child {
	c := &child{
		log: s.opts.Log, timing: s.timing, path: s.path, bind: bind, backends: backends, reserve: s.opts.Reserve,
		done: make(chan struct{}), problem: ErrNotRunning,
	}
	c.ctx, c.cancel = context.WithCancel(s.ctx)
	return c
}

func (c *child) has(key string) bool {
	for _, backend := range c.backends {
		if strings.ToLower(backend.Name) == key {
			return true
		}
	}
	return false
}

func (c *child) address(name string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if address, ok := c.addresses[strings.ToLower(name)]; ok {
		return address, nil
	}
	if !c.has(strings.ToLower(name)) {
		return "", fmt.Errorf("%w: %s", ErrNoSuchBackend, name)
	}
	return "", fmt.Errorf("vivianite is not there for backend %q at the moment, but starts again: %w", name, c.problem)
}

func (c *child) set(addresses map[string]string, problem error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.addresses, c.problem = addresses, problem
}

// start returns once players can join. If they can't before ctx ends, nothing is
// left of it. It must be called once.
func (c *child) start(ctx context.Context) error {
	started := make(chan error, 1)
	go func() {
		defer close(c.done)
		defer c.cancel()
		c.supervise(started)
	}()
	var err error
	select {
	case err = <-started:
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		c.stop()
	}
	return err
}

func (c *child) stop() {
	c.cancel()
	<-c.done
}

// supervise sends to started once: nil when players can join, or why the first
// starts have failed.
func (c *child) supervise(started chan<- error) {
	hasStarted := false
	backoff := c.timing.minBackoff
	for attempt := 1; ; attempt++ {
		begin := time.Now()
		err := c.run(func(addresses map[string]string) {
			c.set(addresses, nil)
			if hasStarted {
				c.log.Info("vivianite translates again", "backends", c.names())
				return
			}
			hasStarted = true
			started <- nil
		})
		if c.ctx.Err() != nil {
			err = ErrNotRunning
		}
		c.set(nil, err)
		if c.ctx.Err() != nil || (!hasStarted && attempt == firstStarts) {
			if !hasStarted {
				started <- fmt.Errorf("vivianite did not start: %w", err)
			}
			return
		}
		if time.Since(begin) >= c.timing.stable {
			backoff = c.timing.minBackoff
		}
		if hasStarted {
			c.log.Error("vivianite ended, its players lose their connection; starting it again",
				"backends", c.names(), "error", err, "in", backoff)
		}
		select {
		case <-c.ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, c.timing.maxBackoff)
	}
}

func (c *child) names() string {
	names := make([]string, len(c.backends))
	for i, backend := range c.backends {
		names[i] = backend.Name
	}
	return strings.Join(names, ",")
}

// run starts Vivianite and returns why it ended. It calls ready with the addresses
// of the backends once it listens on all of them.
func (c *child) run(ready func(map[string]string)) error {
	type listening struct {
		Backend
		Bind string `json:"bind"`
	}
	var config struct {
		Backends []listening `json:"backends"`
	}
	addresses := make(map[string]string, len(c.backends))
	for _, backend := range c.backends {
		address, release, err := c.newAddress()
		if err != nil {
			return err
		}
		defer release()
		addresses[strings.ToLower(backend.Name)] = address
		config.Backends = append(config.Backends, listening{backend, address})
	}
	content, err := json.Marshal(config)
	if err != nil {
		return err
	}
	file, err := writeTemporary(content)
	if err != nil {
		return err
	}
	defer os.Remove(file)

	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	// What listens on an address could also be somebody else, so only the word of this
	// process counts.
	missing := make(map[string]string, len(addresses))
	for _, backend := range config.Backends {
		missing[fmt.Sprintf("backend %q: %s", backend.Name, backend.Bind)] = backend.Name
	}
	isListening, reason := make(chan struct{}), ""
	output := &program.Lines{Line: func(line string) {
		level, message := parseLine(line)
		if _, ok := missing[message]; ok && level == slog.LevelInfo {
			delete(missing, message)
			if len(missing) == 0 {
				close(isListening)
			}
			level = slog.LevelDebug
		}
		if level == slog.LevelError && !strings.HasPrefix(message, "note: ") {
			reason = message
		}
		c.log.Log(context.Background(), level, message)
		if strings.Contains(message, "there is no way from") && strings.Contains(message, "to the server, which has 1.7") {
			c.sayTooOld(message)
		}
	}}
	cmd := exec.CommandContext(ctx, c.path, "--config", file)
	cmd.Env = telemetryEnv(os.Environ())
	cmd.Stdout, cmd.Stderr = output, output // The same one, so it is never written to at the same time
	cmd.Cancel = func() error { return program.AskToStop(cmd.Process) }
	cmd.WaitDelay = c.timing.shutdown
	program.OwnProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	if c.memory > 0 {
		if err := program.LimitMemory(cmd.Process, c.memory); err != nil {
			c.log.Warn("the memory of vivianite has no limit", "backends", c.names(), "error", err)
		}
	}
	if err := program.EndsFirst(cmd.Process); err != nil {
		c.log.Debug("if the machine has no memory left, vivianite may not be the first to end", "error", err)
	}
	ended := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		output.Flush()
		switch {
		case err == nil:
			err = errors.New("nobody asked it to stop")
		case reason != "":
			err = fmt.Errorf("%w: %s", err, reason)
		}
		ended <- err
	}()
	select {
	case err := <-ended:
		return err
	case <-time.After(c.timing.startup):
		cancel()
		<-ended
		return fmt.Errorf("it did not listen within %s", c.timing.startup)
	case <-isListening:
	}
	_ = os.Remove(file) // It has been read
	c.log.Debug("started vivianite", "pid", cmd.Process.Pid, "backends", c.names())
	ready(addresses)
	return <-ended
}

// newAddress returns where to listen for a backend, and what to call afterwards.
func (c *child) newAddress() (string, func(), error) {
	host, port, _ := net.SplitHostPort(c.bind)
	if port != "" && port != "0" {
		return c.bind, func() {}, nil
	}
	return c.reserve(host)
}

func (c *child) sayTooOld(what string) {
	c.tooOld.Do(func() {
		c.log.Error("vivianite translates to servers from 1.8 on; for older ones set via.engine to vialite",
			"reason", what)
	})
}

func writeTemporary(content []byte) (string, error) {
	file, err := os.CreateTemp("", "vivianite-*.json")
	if err != nil {
		return "", err
	}
	_, err = file.Write(content)
	if err = errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

// parseLine takes the level off a line such as "WARN backend "lobby": ...". What has
// none is from a panic.
func parseLine(line string) (slog.Level, string) {
	name, message, _ := strings.Cut(line, " ")
	switch name {
	case "INFO":
		return slog.LevelInfo, message
	case "WARN":
		return slog.LevelWarn, message
	}
	return slog.LevelError, strings.TrimPrefix(line, "ERROR ")
}
