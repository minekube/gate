// Package vivianite runs Vivianite, the port of ViaVersion, ViaBackwards and
// ViaRewind to Rust, as child processes of Gate. They listen on this machine, with a
// port for each backend, and translate between the version of the player and that of
// the backend.
package vivianite

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"go.minekube.com/gate/pkg/internal/program"
)

var (
	// ErrNotRunning says that the server hasn't started yet, or was stopped.
	ErrNotRunning = errors.New("vivianite is not running")
	// ErrNoSuchBackend says that nobody has added the backend.
	ErrNoSuchBackend = errors.New("no such via backend")
	// ErrBackendsExhausted says that there are as many dynamic backends as allowed.
	ErrBackendsExhausted = errors.New("no more dynamic via backends allowed")
)

const releases = "https://github.com/minekube/vivianite/releases"

// Backend is a server to translate to.
type Backend struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// Version is the version of the server. Empty means to ask the server.
	Version string `json:"version,omitempty"`
	// Forwarding is how Gate forwards players: none, legacy or velocity. All of them
	// work, Vivianite only wants to hear words that it knows.
	Forwarding string `json:"forwarding,omitempty"`
}

// Options say what to run and for whom.
type Options struct {
	BinaryPath string // the program, instead of looking for one
	Version    string // the release to run, empty for the newest one
	Mirror     string // where the releases are, instead of GitHub
	Offline    bool   // never ask for a release
	Installed  bool   // whether one on $PATH comes before a download

	Bind               string    // where to listen for the only backend, may be empty
	Backends           []Backend // the static ones, which share a process
	MaxDynamicBackends int       // 0 means no limit
	DynamicMemoryMB    int       // for the process of each dynamic backend, only on Linux, 0 means no limit

	// Reserve returns an address on this machine that nobody else gets until it is
	// released.
	Reserve func(host string) (address string, release func(), err error)
	Log     *slog.Logger
}

// Server has a process for all static backends, and one for each dynamic backend:
// an idle one needs about 6 MB. Whatever ends is started again.
type Server struct {
	opts   Options
	timing timing

	ready    chan struct{} // closed once players can join, or can't
	readyErr error

	mu      sync.Mutex
	path    string
	ctx     context.Context // ends with the server
	static  *child          // nil without static backends
	dynamic map[string]*child

	removals sync.WaitGroup // of dynamic backends whose process still ends
}

// New returns a server that Start starts.
func New(opts Options) *Server {
	return &Server{opts: opts, timing: defaultTiming, ready: make(chan struct{}), dynamic: map[string]*child{}}
}

// Start runs until ctx ends, or returns why players can't join.
func (s *Server) Start(ctx context.Context) error {
	err := s.start(ctx)
	s.readyErr = err
	close(s.ready)
	if err == nil {
		<-ctx.Done()
	}
	s.mu.Lock()
	children := make([]*child, 0, len(s.dynamic)+1)
	for child := range maps.Values(s.dynamic) {
		children = append(children, child)
	}
	if s.static != nil {
		children = append(children, s.static)
	}
	s.ctx, s.static = nil, nil
	clear(s.dynamic)
	s.mu.Unlock()
	for _, child := range children {
		child.stop()
	}
	s.removals.Wait()
	return err
}

func (s *Server) start(ctx context.Context) error {
	if _, port, err := net.SplitHostPort(s.opts.Bind); err == nil && port != "0" && len(s.opts.Backends) > 1 {
		return fmt.Errorf("via.bind %s can't be the port of %d servers, leave it empty", s.opts.Bind, len(s.opts.Backends))
	}
	path, err := s.findProgram(ctx)
	if err != nil {
		return err
	}
	program.InheritFileLimit()
	s.mu.Lock()
	s.path, s.ctx = path, ctx
	if len(s.opts.Backends) > 0 {
		s.static = s.newChild(s.opts.Bind, s.opts.Backends)
	}
	static := s.static
	s.mu.Unlock()
	if static == nil {
		return nil
	}
	return static.start(ctx)
}

// WaitReady returns once players can join, or with the reason why they can't.
func (s *Server) WaitReady(ctx context.Context) error {
	select {
	case <-s.ready:
		return s.readyErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

// BackendDialAddress returns where to connect to, to get to a backend.
func (s *Server) BackendDialAddress(name string) (string, error) {
	s.mu.Lock()
	child := s.dynamic[strings.ToLower(name)]
	if child == nil {
		child = s.static
	}
	running := s.ctx != nil
	s.mu.Unlock()
	switch {
	case !running:
		return "", ErrNotRunning
	case child == nil:
		return "", fmt.Errorf("%w: %s", ErrNoSuchBackend, name)
	}
	return child.address(name)
}

// AddBackend starts a process for a backend, and returns its address once it is there.
func (s *Server) AddBackend(ctx context.Context, backend Backend) (string, error) {
	key := strings.ToLower(backend.Name)
	s.mu.Lock()
	if s.ctx == nil {
		s.mu.Unlock()
		return "", ErrNotRunning
	}
	if _, exists := s.dynamic[key]; exists || (s.static != nil && s.static.has(key)) {
		s.mu.Unlock()
		return "", fmt.Errorf("there already is a via backend %q", backend.Name)
	}
	if limit := s.opts.MaxDynamicBackends; limit > 0 && len(s.dynamic) >= limit {
		s.mu.Unlock()
		return "", fmt.Errorf("%w: all %d are in use, refusing %q", ErrBackendsExhausted, limit, backend.Name)
	}
	// Where to listen for the configured server is of no use for another one.
	child := s.newChild("", []Backend{backend})
	child.memory = uint64(max(s.opts.DynamicMemoryMB, 0)) << 20
	s.dynamic[key] = child
	s.mu.Unlock()

	if isTooOld(backend.Version) {
		child.sayTooOld(fmt.Sprintf("backend %q has version %s", backend.Name, backend.Version))
	}
	err := child.start(ctx)
	if err == nil {
		var address string
		if address, err = child.address(backend.Name); err == nil {
			return address, nil
		}
		child.stop() // It ended right after it was there
	}
	s.mu.Lock()
	if s.dynamic[key] == child {
		delete(s.dynamic, key)
	}
	s.mu.Unlock()
	return "", err
}

// RemoveBackend ends the process of a dynamic backend, and with it the connections
// of its players.
func (s *Server) RemoveBackend(_ context.Context, name string) error {
	key := strings.ToLower(name)
	s.mu.Lock()
	child := s.dynamic[key]
	if child != nil {
		delete(s.dynamic, key)
		s.removals.Add(1)
	}
	s.mu.Unlock()
	if child == nil {
		return fmt.Errorf("%w: %s", ErrNoSuchBackend, name)
	}
	defer s.removals.Done()
	child.stop()
	return nil
}

// findProgram returns the path of the program of the options, or else of one that
// Gate downloads or has downloaded.
func (s *Server) findProgram(ctx context.Context) (string, error) {
	log := s.opts.Log
	if name := s.opts.BinaryPath; name != "" {
		path, err := exec.LookPath(name)
		if err != nil {
			return "", fmt.Errorf("via.binaryPath: %w", err)
		}
		log.Info("running vivianite", "path", path)
		return filepath.Abs(path)
	}
	if s.opts.Installed && s.opts.Version == "" {
		if path, err := exec.LookPath("vivianite"); err == nil {
			log.Info("running vivianite", "path", path)
			return filepath.Abs(path)
		}
	}
	dir, err := program.Dir("java")
	if err != nil {
		return "", err
	}
	vivianite := program.Program{
		Name:      "vivianite",
		Releases:  strings.TrimRight(cmp.Or(s.opts.Mirror, releases), "/"),
		Checksums: "SHA256SUMS",
		Asset:     program.NativeAsset("vivianite", runtime.GOOS, runtime.GOARCH),
		Dir:       filepath.Join(dir, "vivianite"),
	}
	if s.opts.Version != "" {
		if s.opts.Offline && !vivianite.Has(s.opts.Version) {
			return "", fmt.Errorf("via.offline is set, but vivianite %s was not downloaded before", s.opts.Version)
		}
		path, err := vivianite.Get(ctx, s.opts.Version)
		if err == nil {
			log.Info("running vivianite", "version", s.opts.Version, "path", path)
		}
		return path, err
	}
	if s.opts.Offline {
		release, path, ok := vivianite.Kept()
		if !ok {
			return "", errors.New("via.offline is set, but vivianite is neither installed nor was it downloaded before; set via.binaryPath")
		}
		log.Info("running vivianite", "version", release.Version, "newestMinecraft", release.Minecraft, "path", path)
		return path, nil
	}
	chosen, err := program.Choose(ctx, log, vivianite)
	if err != nil {
		return "", fmt.Errorf("%w; without the internet, install Vivianite and set via.engine to vivianite and via.binaryPath", err)
	}
	log.Info("running vivianite", "version", chosen.Version, "newestMinecraft", chosen.Minecraft, "path", chosen.Path)
	return chosen.Path, nil
}

// isTooOld tells whether a server has a version that Vivianite can't translate to.
func isTooOld(version string) bool {
	return version == "1.7" || strings.HasPrefix(version, "1.7.")
}

type timing struct {
	startup    time.Duration // how long it may take until players can join
	shutdown   time.Duration // how long it may take to end
	minBackoff time.Duration // before the first new start
	maxBackoff time.Duration
	stable     time.Duration // after running this long, the next crash counts as the first one
}

var defaultTiming = timing{
	startup:    30 * time.Second,
	shutdown:   10 * time.Second,
	minBackoff: 100 * time.Millisecond,
	maxBackoff: 30 * time.Second,
	stable:     time.Minute,
}
