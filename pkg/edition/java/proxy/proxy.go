package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"go.minekube.com/gate/pkg/edition/java/lite"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/state/states"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/component/codec/legacy"
	"golang.org/x/sync/errgroup"

	"go.minekube.com/gate/pkg/command"
	"go.minekube.com/gate/pkg/edition/java/auth"
	"go.minekube.com/gate/pkg/edition/java/config"
	liteconfig "go.minekube.com/gate/pkg/edition/java/lite/config"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/proxy/message"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/internal/addrquota"
	"go.minekube.com/gate/pkg/internal/connwrap"
	"go.minekube.com/gate/pkg/internal/packetlimiter"
	"go.minekube.com/gate/pkg/internal/reload"
	connectiontelemetry "go.minekube.com/gate/pkg/telemetry/connection"
	"go.minekube.com/gate/pkg/util/errs"
	"go.minekube.com/gate/pkg/util/eventmgr"
	"go.minekube.com/gate/pkg/util/netutil"
	"go.minekube.com/gate/pkg/util/uuid"
	"go.minekube.com/gate/pkg/util/validation"
)

// Proxy is Gate's Java edition Minecraft proxy.
type Proxy struct {
	log logr.Logger
	// cfg remains the construction-time configuration for compatibility with
	// package-local setup code; all runtime readers use currentCfg via config().
	cfg              *config.Config
	currentCfg       atomic.Pointer[runtimeConfigSnapshot]
	liveConfigMu     sync.Mutex
	event            event.Manager
	command          command.Manager
	channelRegistrar *message.ChannelRegistrar
	authenticator    auth.Authenticator

	startTime atomic.Pointer[time.Time]

	closeMu     sync.Mutex
	startCtx    context.Context
	cancelStart context.CancelFunc
	started     bool

	openConns openConnections // client connections being handled

	muS           sync.RWMutex                 // Protects following fields
	servers       map[string]*registeredServer // registered backend servers: by lower case names
	configServers map[string]bool              // tracks which servers came from config (vs API)

	muP              sync.RWMutex                   // Protects following fields
	playerNames      map[string]*connectedPlayer    // lower case usernames map
	playerIDs        map[uuid.UUID]*connectedPlayer // uuids map
	currentSessionID uuid.UUID                      // session id for 26.2+ login, guarded by muP

	backendHandshakeAddresserMu sync.RWMutex
	backendHandshakeAddresser   BackendHandshakeAddresser
	backendHandshakeAddresserID uint64

	clientPluginMessageFilterMu sync.RWMutex
	clientPluginMessageFilter   ClientPluginMessageFilter
	clientPluginMessageFilterID uint64

	connectionsQuota *addrquota.Quota
	loginsQuota      *addrquota.Quota

	proxyProtocol atomic.Pointer[proxyProtocol] // PROXY protocol wrapper for accepted connections

	lite                   *lite.Lite // lite mode functionality
	via                    *viaManagedRunner
	connectionObservations connectiontelemetry.Observer
	forgeStatus            *forgeStatusCache // backend mod lists for announceForge
}

// telemetryWireConn keeps the byte counter on the accepted transport while a
// protocol wrapper above it consumes framing such as a PROXY v1/v2 header.
// Session.Attach recognizes this tiny carrier and still returns the outer
// connection to the Minecraft decoder.
type telemetryWireConn struct {
	net.Conn
	wire *connectiontelemetry.TrackedConn
}

func (c telemetryWireConn) TelemetryWireConn() *connectiontelemetry.TrackedConn { return c.wire }

// CloseWrite must reach the raw TCP transport even though the outer connection
// may be a PROXY decoder. Lite's tunnel uses this to preserve the other copy
// direction after a peer half-closes.
func (c telemetryWireConn) CloseWrite() error {
	if c.wire == nil {
		return net.ErrClosed
	}
	return c.wire.CloseWrite()
}

type runtimeConfigSnapshot struct {
	cfg        *config.Config
	generation uint64
}

// Options are the options for a new Java edition Proxy.
type Options struct {
	// Config requires configuration
	// validated by cfg.Validate.
	Config *config.Config
	// The event manager to use.
	// If none is set, no events are sent.
	//
	// One that is not from package eventmgr gets wrapped. Subscribe and fire on
	// Proxy.Event() then, not on the one set here: Shutdown waits only for events
	// fired there, the priorities of both are not compared, a recovered panic of a
	// subscriber is not logged, and after UnsubscribeAll on the one set here, new
	// subscribers of Proxy.Event() get nothing. Set
	// eventmgr.New(eventmgr.WithLogger(log)) to have a single manager.
	EventMgr event.Manager
	// Authenticator to authenticate users in online mode.
	// If not set, creates a default one.
	Authenticator auth.Authenticator
}

// New returns a new Proxy ready to start.
func New(options Options) (p *Proxy, err error) {
	if options.Config == nil {
		return nil, errs.ErrMissingConfig
	}
	// Shutdown waits for event handlers while first events may still start, which
	// not every event manager allows.
	eventMgr := eventmgr.Safe(options.EventMgr)
	authn := options.Authenticator
	if authn == nil {
		opts := auth.Options{
			// Default to mojang's session server
			HasJoinedURLFn: auth.CustomHasJoinedURL(options.Config.Auth.SessionServerURL.T()),
			PrivateKeyBits: options.Config.Auth.PrivateKeyBits,
		}
		authn, err = auth.New(opts)
		if err != nil {
			return nil, fmt.Errorf("erorr creating authenticator: %w", err)
		}
	}

	p = &Proxy{
		cfg:              options.Config,
		log:              logr.Discard(), // updated by Proxy.Start
		event:            eventMgr,
		channelRegistrar: message.NewChannelRegistrar(),
		servers:          map[string]*registeredServer{},
		configServers:    map[string]bool{},
		playerNames:      map[string]*connectedPlayer{},
		playerIDs:        map[uuid.UUID]*connectedPlayer{},
		authenticator:    authn,
		lite:             lite.NewLite(), // create lite mode functionality for this proxy instance
		via:              newViaManagedRunner(options.Config),
		forgeStatus:      newForgeStatusCache(forgeStatusTTL),
	}
	p.currentCfg.Store(&runtimeConfigSnapshot{cfg: options.Config})

	// Connection & login rate limiters
	p.initQuota(&options.Config.Quota)

	pp, err := newProxyProtocol(options.Config)
	if err != nil {
		return nil, err
	}
	p.proxyProtocol.Store(pp)

	if err = p.initMeter(); err != nil {
		return nil, fmt.Errorf("error initializing meter: %w", err)
	}

	return p, nil
}

func (p *Proxy) initQuota(quota *config.Quota) {
	q := quota.Connections
	if q.Enabled {
		p.connectionsQuota = addrquota.NewQuota(q.OPS, q.Burst, q.MaxEntries)
	} else {
		p.connectionsQuota = nil
	}

	q = quota.Logins
	if q.Enabled {
		p.loginsQuota = addrquota.NewQuota(q.OPS, q.Burst, q.MaxEntries)
	} else {
		p.loginsQuota = nil
	}
}

// ErrProxyAlreadyRun is returned by Proxy.Run if the proxy instance was already run.
var ErrProxyAlreadyRun = errors.New("proxy was already run, create a new one")

// Start runs the Java edition Proxy, blocks until the proxy is
// Shutdown or an error occurred while starting.
// The Proxy is already shutdown on method return.
// Another method of stopping the Proxy is to call Shutdown.
// A Proxy can only be run once or ErrProxyAlreadyRun is returned.
func (p *Proxy) Start(ctx context.Context) error {
	p.closeMu.Lock()
	if p.started {
		p.closeMu.Unlock()
		return ErrProxyAlreadyRun
	}
	ctx, span := tracer.Start(ctx, "Proxy.Start")
	defer span.End()

	p.started = true
	p.openConns.start()
	now := time.Now()
	p.startTime.Store(&now)
	p.log = logr.FromContextOrDiscard(ctx)

	p.startCtx, p.cancelStart = context.WithCancel(ctx)
	ctx = p.startCtx
	defer p.cancelStart()
	p.closeMu.Unlock()

	if p.via != nil && p.via.enabled() {
		if err := p.via.Start(ctx); err != nil {
			return fmt.Errorf("error starting the via engine: %w", err)
		}
		defer p.via.Stop()
	}

	if err := p.init(); err != nil {
		return fmt.Errorf("pre-initialization error: %w", err)
	}

	// Init "plugins" with the proxy
	if err := p.initPlugins(ctx); err != nil {
		return err
	}

	logInfo := func() {
		if p.config().Debug {
			p.log.Info("running in debug mode")
		}
		if p.config().Lite.Enabled {
			p.log.Info("running in lite mode")
		}
		if p.config().ProxyProtocol {
			p.log.Info("proxy protocol enabled",
				"trustedProxies", p.proxyProtocol.Load().trustedNetworks())
		}
		if p.config().Auth.SessionServerURL != nil {
			p.log.Info("using custom authentication server", "url", p.config().Auth.SessionServerURL)
		}
		if bits := p.config().Auth.PrivateKeyBits; bits > 0 {
			p.log.Info("using custom login RSA key size", "bits", bits)
		}
	}
	logInfo()

	defer func() {
		p.Shutdown(p.config().ShutdownReason.T()) // disconnects players
	}()

	eg, ctx := errgroup.WithContext(ctx)
	listen := func(addr string) context.CancelFunc {
		lnCtx, stop := context.WithCancel(ctx)
		eg.Go(func() error {
			defer stop()
			return p.listenAndServe(lnCtx, addr)
		})
		return stop
	}

	_ = listen(p.config().Bind)

	// Listen for config reloads until we exit
	defer reload.Subscribe(p.event, func(e *javaConfigUpdateEvent) {
		if e == nil || e.Config == nil {
			return
		}
		if err := p.ApplyLiveConfig(e.Config); err != nil {
			p.log.V(1).Info("rejected legacy config update", "reason", "unsupported")
		}
	})()

	return eg.Wait()
}

type javaConfigUpdateEvent = reload.ConfigUpdateEvent[config.Config]

func liteRoutesChanged(current, previous []liteconfig.Route) bool {
	if len(current) != len(previous) {
		return true
	}
	for i, route := range current {
		if !route.Equal(&previous[i]) {
			return true
		}
	}
	return false
}

// ApplyLiveConfig atomically publishes a new immutable Java configuration when it
// changes Lite routes and disconnect messages only. Existing Lite connections are direct pipes and retain
// their already-selected backend; subsequent handshakes read the new snapshot.
func (p *Proxy) ApplyLiveConfig(candidate *config.Config) error {
	p.liveConfigMu.Lock()
	defer p.liveConfigMu.Unlock()

	current, generation := p.configSnapshot()
	if candidate == nil || !current.Lite.Enabled || !candidate.Lite.Enabled {
		return errors.New("unsupported live configuration")
	}
	if reflect.DeepEqual(current, candidate) {
		return nil
	}
	currentRest := *current
	candidateRest := *candidate
	currentRest.Lite = current.Lite.WithoutLiveSettings()
	candidateRest.Lite = candidate.Lite.WithoutLiveSettings()
	if !reflect.DeepEqual(currentRest, candidateRest) {
		return errors.New("unsupported live configuration")
	}
	if _, errs := candidate.Validate(); len(errs) != 0 {
		return errors.New("invalid live configuration")
	}
	liteCfg, err := cloneLiteConfig(candidate.Lite)
	if err != nil {
		return errors.New("invalid live configuration")
	}
	published := *current
	published.Lite = liteCfg
	if liteRoutesChanged(candidate.Lite.Routes, current.Lite.Routes) {
		lite.ResetPingCache()
		p.log.Info("lite ping cache was reset")
		generation++
	}
	p.currentCfg.Store(&runtimeConfigSnapshot{cfg: &published, generation: generation})
	return nil
}

func cloneLiteConfig(cfg liteconfig.Config) (liteconfig.Config, error) {
	encoded, err := json.Marshal(cfg)
	if err != nil {
		return liteconfig.Config{}, err
	}
	var cloned liteconfig.Config
	if err := json.Unmarshal(encoded, &cloned); err != nil {
		return liteconfig.Config{}, err
	}
	return cloned, nil
}

// Shutdown stops the Proxy and/or blocks until the Proxy has finished shutdown.
//
// It first stops listening for new connections, disconnects
// all existing connections with the given reason (nil = blank reason)
// and waits for all event subscribers to finish, including those
// of players who were already leaving.
func (p *Proxy) Shutdown(reason component.Component) {
	p.closeMu.Lock()
	defer p.closeMu.Unlock()
	if !p.started {
		return // not started or already shutdown
	}
	p.started = false
	p.cancelStart()
	p.openConns.stop()

	p.log.Info("shutting down the proxy...")
	shutdownTime := time.Now()
	defer func() {
		p.log.Info("finished shutdown.",
			"shutdownTime", time.Since(shutdownTime).Round(time.Microsecond).String(),
			"totalTime", time.Since(*p.startTime.Load()).Round(time.Millisecond).String())
	}()

	pre := &PreShutdownEvent{reason: reason}
	p.event.Fire(pre)
	reason = pre.Reason()

	reasonStr := new(strings.Builder)
	if reason != nil && !reflect.ValueOf(reason).IsNil() {
		err := (&legacy.Legacy{}).Marshal(reasonStr, reason)
		if err != nil {
			p.log.Error(err, "error marshal disconnect reason to legacy format")
		}
	}

	p.log.Info("disconnecting all players...", "reason", reasonStr.String())
	disconnectTime := time.Now()
	p.DisconnectAll(reason)
	p.log.Info("disconnected all players.", "time", time.Since(disconnectTime).String())

	// What is left are connections without a player and players who were already
	// leaving. Their last events must start before waiting for the handlers.
	if left := p.openConns.closeAndWait(shutdownConnectionsTimeout); left != 0 {
		p.log.Info("some connections did not end in time, going on without them",
			"connections", left, "timeout", shutdownConnectionsTimeout.String())
	}

	p.log.Info("waiting for all event handlers to complete...")
	p.event.Fire(&ShutdownEvent{})
	p.event.Wait()
}

// called before starting to actually run the proxy
func (p *Proxy) init() (err error) {
	c := p.config()

	// No need to check, nil default to mojang's session server
	p.authenticator.SetHasJoinedURLFn(auth.CustomHasJoinedURL(c.Auth.SessionServerURL.T()))

	// Register the config.permissions provider before the plugin init hooks run,
	// so an extension answering PermissionsSetupEvent can still override it.
	p.setupConfigPermissions()

	if !c.Lite.Enabled {
		// Sync servers: register new/updated servers and unregister removed servers
		if len(c.Servers) != 0 {
			p.log.Info("syncing servers...", "count", len(c.Servers))
		}

		// Track which servers should exist after sync
		expectedServers := make(map[string]ServerInfo)

		// Process servers from config
		for name, addr := range c.Servers {
			pAddr, err := netutil.Parse(addr, "tcp")
			if err != nil {
				return fmt.Errorf("error parsing server %q address %q: %w", name, addr, err)
			}
			info := NewServerInfo(name, pAddr)
			if p.via != nil && p.via.backendEnabled(name) {
				info = newViaServerInfo(info, p.via)
			}
			expectedServers[strings.ToLower(name)] = info

			// Check if server is already registered
			if rs := p.Server(name); rs != nil {
				if serverInfoSyncEqual(rs.ServerInfo(), info) {
					// Server exists and is identical - mark as config-managed and continue
					p.muS.Lock()
					p.configServers[strings.ToLower(name)] = true
					p.muS.Unlock()
					continue
				} else {
					// Server exists but is different - unregister the old one first
					_ = p.Unregister(rs.ServerInfo())
				}
			}

			// Register the new/updated server
			_, err = p.Register(info)
			if err != nil {
				p.log.Error(err, "could not register server", "server", info)
			} else {
				// Mark as config-managed
				p.muS.Lock()
				p.configServers[strings.ToLower(name)] = true
				p.muS.Unlock()
			}
		}

		// Unregister config-managed servers that are no longer in config
		// (but preserve API-registered servers)
		currentServers := p.Servers()
		for _, rs := range currentServers {
			serverName := strings.ToLower(rs.ServerInfo().Name())
			p.muS.RLock()
			isConfigManaged := p.configServers[serverName]
			p.muS.RUnlock()
			_, shouldExist := expectedServers[serverName]

			// Only unregister if it's config-managed AND not in new config
			if isConfigManaged && !shouldExist {
				if p.Unregister(rs.ServerInfo()) {
					p.muS.Lock()
					delete(p.configServers, serverName)
					p.muS.Unlock()
					p.log.Info("unregistered server removed from config", "name", rs.ServerInfo().Name())
				}
			}
		}

		// Register builtin commands
		if c.BuiltinCommands {
			names := p.registerBuiltinCommands()
			p.log.Info("registered builtin commands", "count", len(names), "cmds", names)
		}
	}

	return nil
}

func (p *Proxy) initPlugins(ctx context.Context) error {
	log := logr.FromContextOrDiscard(ctx)
	for _, pl := range Plugins {
		start := time.Now()
		if err := pl.Init(ctx, p); err != nil {
			return fmt.Errorf("error running init hook for plugin %q: %w", pl.Name, err)
		}
		log.Info("initialized plugin", "name", pl.Name, "time", time.Since(start).Round(time.Millisecond).String())
	}
	return nil
}

// Event returns the Proxy's event manager.
func (p *Proxy) Event() event.Manager {
	return p.event
}

// Command returns the Proxy's command manager.
func (p *Proxy) Command() *command.Manager {
	return &p.command
}

// Config returns the current runtime configuration snapshot used by the Proxy.
func (p *Proxy) Config() config.Config {
	return *p.config()
}

func (p *Proxy) config() *config.Config {
	cfg, _ := p.configSnapshot()
	return cfg
}

func (p *Proxy) configSnapshot() (*config.Config, uint64) {
	if current := p.currentCfg.Load(); current != nil {
		return current.cfg, current.generation
	}
	return p.cfg, 0
}

// Lite returns the proxy's lite mode functionality.
func (p *Proxy) Lite() *lite.Lite {
	return p.lite
}

// SetBackendHandshakeAddresser sets a low-level hook applied to backend handshakes.
// It returns an unregister function that only clears this registration.
func (p *Proxy) SetBackendHandshakeAddresser(ha BackendHandshakeAddresser) func() {
	p.backendHandshakeAddresserMu.Lock()
	p.backendHandshakeAddresserID++
	id := p.backendHandshakeAddresserID
	p.backendHandshakeAddresser = ha
	p.backendHandshakeAddresserMu.Unlock()

	return func() {
		p.backendHandshakeAddresserMu.Lock()
		defer p.backendHandshakeAddresserMu.Unlock()
		if p.backendHandshakeAddresserID == id {
			p.backendHandshakeAddresser = nil
		}
	}
}

func (p *Proxy) backendHandshakeAddresserSnapshot() BackendHandshakeAddresser {
	p.backendHandshakeAddresserMu.RLock()
	defer p.backendHandshakeAddresserMu.RUnlock()
	return p.backendHandshakeAddresser
}

// SetClientPluginMessageFilter sets a low-level hook consulted before a plugin
// message a player sent is forwarded to the backend server it is connected to.
// It returns an unregister function that only clears this registration.
func (p *Proxy) SetClientPluginMessageFilter(f ClientPluginMessageFilter) func() {
	p.clientPluginMessageFilterMu.Lock()
	p.clientPluginMessageFilterID++
	id := p.clientPluginMessageFilterID
	p.clientPluginMessageFilter = f
	p.clientPluginMessageFilterMu.Unlock()

	return func() {
		p.clientPluginMessageFilterMu.Lock()
		defer p.clientPluginMessageFilterMu.Unlock()
		if p.clientPluginMessageFilterID == id {
			p.clientPluginMessageFilter = nil
		}
	}
}

func (p *Proxy) clientPluginMessageFilterSnapshot() ClientPluginMessageFilter {
	p.clientPluginMessageFilterMu.RLock()
	defer p.clientPluginMessageFilterMu.RUnlock()
	return p.clientPluginMessageFilter
}

// Server gets a backend server registered with the proxy by name.
// Returns nil if not found.
func (p *Proxy) Server(name string) RegisteredServer {
	s := p.server(name)
	if s == (*registeredServer)(nil) {
		return nil // return correct nil
	}
	return s
}

func (p *Proxy) server(name string) *registeredServer {
	name = strings.ToLower(name)
	p.muS.RLock()
	s := p.servers[name] // may be nil
	p.muS.RUnlock()
	return s
}

// Servers gets all registered servers.
func (p *Proxy) Servers() []RegisteredServer {
	p.muS.RLock()
	defer p.muS.RUnlock()
	l := make([]RegisteredServer, 0, len(p.servers))
	for _, rs := range p.servers {
		l = append(l, rs)
	}
	return l
}

// ServerRegistry is used to retrieve registered servers that players can connect to.
type ServerRegistry interface {
	// Server gets a registered server by name or returns nil if not found.
	Server(name string) RegisteredServer
	ServerRegistrar
}

// ServerRegistrar is used to register servers.
type ServerRegistrar interface {
	// Register registers a server with the proxy and returns it.
	// If the there is already a server with the same info
	// error ErrServerAlreadyExists is returned and the already registered server.
	Register(info ServerInfo) (RegisteredServer, error)
	// Unregister unregisters the server exactly matching the
	// given ServerInfo and returns true if found.
	Unregister(info ServerInfo) bool
}

// ErrServerAlreadyExists indicates that a server is already registered in ServerRegistrar.
var ErrServerAlreadyExists = errors.New("server already exists")

var _ ServerRegistry = (*Proxy)(nil)

// Register - See ServerRegistrar
func (p *Proxy) Register(info ServerInfo) (RegisteredServer, error) {
	if info == nil {
		return nil, errors.New("info must not be nil")
	}
	if !validation.ValidServerName(info.Name()) {
		return nil, errors.New("invalid server name")
	}
	if err := validation.ValidHostPort(info.Addr().String()); err != nil {
		return nil, fmt.Errorf("invalid address: %w", err)
	}

	name := strings.ToLower(info.Name())

	p.muS.Lock()
	if exists, ok := p.servers[name]; ok {
		p.muS.Unlock()
		return exists, ErrServerAlreadyExists
	}
	p.muS.Unlock()

	var viaAdded bool
	if _, alreadyVia := info.(*viaServerInfo); !alreadyVia && p.via != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		enabled, err := p.via.AddBackend(ctx, info)
		if err != nil {
			return nil, fmt.Errorf("error adding via backend %q: %w", info.Name(), err)
		}
		if enabled {
			viaAdded = true
			info = newViaServerInfo(info, p.via)
		}
	}

	p.muS.Lock()
	if exists, ok := p.servers[name]; ok {
		p.muS.Unlock()
		if viaAdded {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := p.via.RemoveBackend(ctx, info.Name()); err != nil {
				p.log.Error(err, "could not remove duplicate via backend", "server", info.Name())
			}
		}
		return exists, ErrServerAlreadyExists
	}
	defer p.muS.Unlock()
	rs := newRegisteredServer(info)
	p.servers[name] = rs
	// Note: We don't mark API-registered servers as config-managed
	// so they won't be unregistered during config reloads

	p.log.Info("registered new server", "name", info.Name(), "addr", info.Addr())

	// Fire ServerRegisteredEvent
	p.event.Fire(&ServerRegisteredEvent{server: rs})

	return rs, nil
}

// Unregister unregisters the server exactly matching the
// given ServerInfo and returns true if found.
func (p *Proxy) Unregister(info ServerInfo) bool {
	if info == nil {
		return false
	}
	name := strings.ToLower(info.Name())
	p.muS.Lock()
	defer p.muS.Unlock()
	rs, ok := p.servers[name]
	if !ok || !ServerInfoEqual(rs.ServerInfo(), info) {
		return false
	}
	delete(p.servers, name)
	delete(p.configServers, name) // Clean up config tracking
	if p.via != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := p.via.RemoveBackend(ctx, info.Name()); err != nil {
			p.log.Error(err, "could not remove via backend", "server", info.Name())
		}
	}

	p.log.Info("unregistered backend server",
		"name", info.Name(), "addr", info.Addr())

	// Fire ServerUnregisteredEvent
	p.event.Fire(&ServerUnregisteredEvent{server: info})

	return true
}

// DisconnectAll disconnects all current connected players
// in parallel and waits until all players have been disconnected.
func (p *Proxy) DisconnectAll(reason component.Component) {
	p.muP.RLock()
	players := make([]*connectedPlayer, 0, len(p.playerIDs))
	for _, player := range p.playerIDs {
		players = append(players, player)
	}
	p.muP.RUnlock()

	var wg sync.WaitGroup
	wg.Add(len(players))
	for _, pl := range players {
		go func(pl *connectedPlayer) {
			defer wg.Done()
			pl.Disconnect(reason)
		}(pl)
	}
	wg.Wait()
}

// listenAndServe starts listening for connections on addr until closed channel receives.
func (p *Proxy) listenAndServe(ctx context.Context, addr string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { <-ctx.Done(); _ = ln.Close() }()

	p.event.Fire(&ReadyEvent{addr: addr})

	defer p.log.Info("stopped listening for new connections", "addr", addr)
	p.log.Info("listening for connections", "addr", addr)

	for {
		conn, err := ln.Accept()
		if err != nil {
			var opErr *net.OpError
			if errors.As(err, &opErr) && errs.IsConnClosedErr(opErr.Err) {
				// Listener was closed
				return nil
			}
			return fmt.Errorf("error accepting new connection: %w", err)
		}

		if p.config().ProxyProtocol {
			// Count raw wire bytes before the decoder strips a trusted PROXY v1/v2
			// header. This also makes flood accounting observably match the socket.
			wire := connectiontelemetry.Wrap(conn)
			conn = telemetryWireConn{Conn: p.proxyProtocol.Load().wrapConn(wire), wire: wire}
		}

		go p.HandleConn(conn)
	}
}

// HandleConn handles a just-accepted client connection
// that has not had any I/O performed on it yet.
func (p *Proxy) HandleConn(raw net.Conn) {
	ctx, ok := raw.(context.Context)
	if !ok {
		ctx = context.Background()
	}
	p.handleConn(ctx, raw)
}

// HandleLoopbackConn is the explicit trusted Bedrock-to-Java boundary.  The
// caller supplies its marked context so the one Java session is started here,
// around the actual socket, rather than at Geyser and again at this front door.
func (p *Proxy) HandleLoopbackConn(ctx context.Context, raw net.Conn) {
	p.handleConn(connectiontelemetry.WithLoopbackBoundary(ctx), raw)
}

func (p *Proxy) handleConn(ctx context.Context, raw net.Conn) {
	open := p.openConns.add(raw)
	if open == nil { // shutting down
		_ = raw.Close()
		return
	}
	defer open.done()

	ctx, observation := connectiontelemetry.Start(ctx, p.connectionObservations)
	// Attach before any RemoteAddr call. For PROXY protocol connections that
	// first address lookup consumes the v1/v2 header, so this is the only point
	// that reliably counts the complete raw wire -- including rate-limit exits.
	raw = observation.Attach(raw)
	if p.connectionsQuota != nil && p.connectionsQuota.Blocked(netutil.Host(raw.RemoteAddr())) {
		observation.Observe(ctx, connectiontelemetry.Closed, connectiontelemetry.RateLimited)
		p.log.Info("connection exceeded rate limit, closed", "remoteAddr", raw.RemoteAddr())
		_ = raw.Close()
		return
	}

	// Create context for connection
	ctx = logr.NewContext(ctx, p.log)
	ctx = trace.ContextWithSpan(ctx, trace.SpanFromContext(p.startCtx))

	// OpenTelemetry span for connection
	ctx, span := tracer.Start(ctx, "HandleConn", trace.WithAttributes(
		attribute.String("remote.host", netutil.Host(raw.RemoteAddr())),
		attribute.Stringer("local.addr", raw.LocalAddr()),
	))
	defer span.End()

	// Fire connection event
	if p.event.HasSubscriber((*ConnectionEvent)(nil)) {
		conn := &connwrap.Conn{Conn: raw}
		e := &ConnectionEvent{
			conn:     conn,
			original: conn,
		}
		p.event.Fire(e)
		if conn.Closed() || e.Connection() == nil {
			observation.Observe(ctx, connectiontelemetry.Closed, connectiontelemetry.Failed)
			_ = conn.Close()
			p.log.V(1).Info("connection closed by ConnectionEvent subscriber", "remoteAddr", raw.RemoteAddr())
			return
		}
		raw = e.Connection()
	}
	// Create client connection. Client connections are serverbound (untrusted),
	// so apply the configured per-connection packet rate limiter.
	pl := p.config().PacketLimiter
	limiter := packetlimiter.New(pl.PacketsPerSecond, pl.BytesPerSecond, time.Duration(pl.Interval))
	conn, readLoop := netmc.NewMinecraftConn(
		ctx, raw, proto.ServerBound,
		time.Duration(p.config().ReadTimeout),
		time.Duration(p.config().WriteTimeout),
		p.config().Compression.Level,
		limiter,
	)
	open.setCloser(conn)
	conn.SetActiveSessionHandler(state.Handshake, newHandshakeSessionHandler(conn, &sessionHandlerDeps{
		proxy:          p,
		registrar:      p,
		configProvider: p,
		eventMgr:       p.event,
		authenticator:  p.authenticator,
		loginsQuota:    p.loginsQuota,
	}))
	readLoop()
	observation.Observe(ctx, connectiontelemetry.Closed, connectiontelemetry.ConnectionClosed)
}

// PlayerCount returns the number of players on the proxy.
func (p *Proxy) PlayerCount() int {
	p.muP.RLock()
	defer p.muP.RUnlock()
	return len(p.playerIDs)
}

// Players returns all players on the proxy.
func (p *Proxy) Players() []Player {
	p.muP.RLock()
	defer p.muP.RUnlock()
	pls := make([]Player, 0, len(p.playerIDs))
	for _, player := range p.playerIDs {
		pls = append(pls, player)
	}
	return pls
}

// Player returns the online player by their Minecraft id.
// Returns nil if the player was not found.
func (p *Proxy) Player(id uuid.UUID) Player {
	p.muP.RLock()
	defer p.muP.RUnlock()
	player, ok := p.playerIDs[id]
	if !ok {
		return nil // return correct nil
	}
	return player
}

// PlayerByName returns the online player by their Minecraft name (search is case-insensitive).
// Returns nil if the player was not found.
func (p *Proxy) PlayerByName(username string) Player {
	player := p.playerByName(username)
	if player == (*connectedPlayer)(nil) {
		return nil // return correct nil
	}
	return player
}
func (p *Proxy) playerByName(username string) *connectedPlayer {
	p.muP.RLock()
	defer p.muP.RUnlock()
	player, ok := p.playerNames[strings.ToLower(username)]
	if !ok {
		return nil
	}
	return player
}

// nameReservedByOnlinePlayer reports whether offlineModeUsernameBlacklistOnlinePlayers
// refuses the player: it is not authenticated, and an authenticated player with
// another id is online with the same name.
//
// It is part of the registration, not of the check of the login packet against
// offlineModeUsernameBlacklist, for two reasons: the authenticated player may come
// online while this login is under way, and the name of a Bedrock player is only
// final after GameProfileRequestEvent.
func (p *Proxy) nameReservedByOnlinePlayer(player *connectedPlayer) bool {
	p.muP.RLock()
	defer p.muP.RUnlock()
	return p.nameReservedByOnlinePlayerLocked(player)
}

func (p *Proxy) nameReservedByOnlinePlayerLocked(player *connectedPlayer) bool {
	c := p.config()
	if !c.OfflineModeUsernameBlacklistOnlinePlayers || player.authenticated {
		return false
	}
	if c.OfflineModeUsernameBlacklistScope == config.OfflineModeUsernameBlacklistScopeConnect &&
		!connectTunnelIngress(player.MinecraftConn) {
		return false
	}
	existing := p.playerNames[strings.ToLower(player.Username())]
	return existing != nil && existing.authenticated && existing.ID() != player.ID() &&
		// Closed or being kicked is not online, see supersedableRegistration.
		existing.Active() && !existing.disconnecting.Load()
}

func (p *Proxy) canRegisterConnection(player *connectedPlayer) bool {
	if p.nameReservedByOnlinePlayer(player) {
		return false
	}
	c := p.config()
	if c.OnlineMode && c.OnlineModeKickExistingPlayers {
		return true
	}
	lowerName := strings.ToLower(player.Username())
	p.muP.RLock()
	defer p.muP.RUnlock()
	stallBudget := p.serverConnectStallBudget()
	for _, existing := range p.collidingRegistrations(lowerName, player.ID()) {
		if existing != player && !supersedableRegistration(existing, stallBudget) {
			return false
		}
	}
	return true
}

// collidingRegistrations returns the registered players that occupy the given
// name or id. Callers must hold p.muP.
func (p *Proxy) collidingRegistrations(lowerName string, id uuid.UUID) []*connectedPlayer {
	var colliding []*connectedPlayer
	if existing := p.playerNames[lowerName]; existing != nil {
		colliding = append(colliding, existing)
	}
	if existing := p.playerIDs[id]; existing != nil && existing != p.playerNames[lowerName] {
		colliding = append(colliding, existing)
	}
	return colliding
}

// supersedeFarewellBudget bounds the farewell write of a session that a newer
// login is superseding. The old client is either gone or a duplicate, so it
// gets a short chance to receive the kick instead of making the new login wait
// out a write that may never drain.
const supersedeFarewellBudget = 250 * time.Millisecond

// supersedableRegistration reports whether an existing registration may be
// replaced by a newer connection of the same identity instead of refusing the
// newer connection with "You are already connected to this server!".
//
// The duplicate check exists to keep one *live player session* per identity, so
// it only has to hold for sessions that can still be playing. Two kinds of
// registrations are not live sessions and are superseded by the connection the
// client is making right now:
//
//   - the registration's connection is already closed, but its teardown has not
//     unregistered it yet (the connection and the new login race each other);
//   - the proxy already started kicking the session (Disconnect), so it is on
//     its way out even though the farewell write may not have returned: a
//     reconnect right after a kick must not wait for that write, which on a
//     client that stopped reading blocks the close, the teardown and with it
//     the registration (production: a player stayed "already connected" on one
//     edge machine for 21 hours after an internal-error kick);
//   - the session never reached play: it is still logging in or connecting to
//     its first backend, which is what an abandoned login attempt looks like
//     after a client timeout, a kick before play, or a network drop with a
//     half-open connection that is not reaped yet.
//
// A session that has been placed on a backend (playing, or switching servers
// through the configuration state) is never superseded.
func supersedableRegistration(existing *connectedPlayer, stallBudget time.Duration) bool {
	if existing == nil {
		return true
	}
	if existing.MinecraftConn == nil {
		// A registration without a connection is not a live session; refuse
		// rather than guess, since this only happens for hand-built players.
		return false
	}
	if !existing.Active() || existing.disconnecting.Load() {
		return true
	}
	if existing.CurrentServer() != nil {
		return false
	}
	if stalledInFlightConnect(existing, stallBudget) {
		// The session has no server and its move has outlived the budget that
		// bounds every move: it is not playing and cannot arrive, so it holds
		// the identity for nothing.
		return true
	}
	if registry := existing.State(); registry != nil && registry.State == states.PlayState {
		return false
	}
	return true
}

// serverConnectStallBudget bounds how long a registration may sit with a server
// connect in flight and no current server before a duplicate login treats it as
// stale. Every server connect is bounded by the connection timeout, apart from the
// time in which the player answers a question of the backend, so twice
// that budget means the bound did not act - the connect is wedged rather than
// slow. Returns 0 (rule disabled) when no connection timeout is configured.
func (p *Proxy) serverConnectStallBudget() time.Duration {
	connect := time.Duration(p.config().ConnectionTimeout)
	if connect <= 0 {
		return 0
	}
	return 2 * connect
}

// stalledInFlightConnect reports whether a registration has a server connect in
// flight that has outlived the stall budget. Production shape (2026-11-22): a
// player kicked from an endpoint into a browser-hub redirect whose hand-over
// never completed kept the identity for 10+ minutes, and every reconnect was
// refused with "You are already connected to this server!" - the connect
// attempt was parked, so nothing ever reached the kick that would have
// unregistered it.
func stalledInFlightConnect(existing *connectedPlayer, stallBudget time.Duration) bool {
	if stallBudget <= 0 {
		return false
	}
	existing.mu.RLock()
	defer existing.mu.RUnlock()
	if existing.connInFlight == nil || existing.connInFlightStart.IsZero() {
		return false
	}
	start := existing.connInFlightStart
	if budget := existing.connInFlight.joinBudget.Load(); budget != nil {
		since, ok := budget.runningSince()
		if !ok {
			return false // the player reads a question of the backend
		}
		if since.After(start) {
			start = since
		}
	}
	return time.Since(start) > stallBudget
}

// Attempts to register the connection with the proxy.
func (p *Proxy) registerConnection(player *connectedPlayer) bool {
	lowerName := strings.ToLower(player.Username())
	c := p.config()
	stallBudget := p.serverConnectStallBudget()

	for attempt := 0; attempt < maxRegisterConnectionAttempts; attempt++ {
		p.muP.Lock()
		// Neither branch below protects the authenticated player: they only compare
		// ids when existing players are kicked, and otherwise supersede a player who
		// has not reached play yet.
		if p.nameReservedByOnlinePlayerLocked(player) {
			p.muP.Unlock()
			return false
		}
		if c.OnlineModeKickExistingPlayers {
			existing := p.playerIDs[player.ID()]
			if existing != nil && existing != player {
				existing.disconnectDueToDuplicateConnection.Store(true)
				if existing.disconnecting.Load() {
					// Its kick is already in flight. Disconnecting again would
					// queue behind the same farewell write, which may be stuck on
					// a client that stopped reading, and stall this login on its
					// goroutine. Release the slot instead; the old session's
					// teardown is value-scoped and cannot evict the new one.
					p.removePlayerRegistration(existing)
					p.muP.Unlock()
					p.log.Info("superseding registration of player that is already being disconnected",
						"player", existing.Username(),
						"id", existing.ID(),
						"newConnection", player.Username())
					continue
				}
				// Make sure we disconnect existing duplicate
				// player connection before we register the new one.
				//
				// Disconnecting the existing connection will call p.unregisterConnection in the
				// teardown needing the p.muP.Lock() so we unlock.
				p.muP.Unlock()
				existing.Disconnect(&component.Translation{
					Key: "multiplayer.disconnect.duplicate_login",
				})
				// Now we can retry in case another duplicate connection
				// occurred before we could acquire the lock again.
				//
				// Meaning we keep disconnecting incoming duplicates until
				// we can register our connection, but this shall be uncommon anyway. :)
				continue
			}
		} else {
			colliding := p.collidingRegistrations(lowerName, player.ID())
			var superseded []*connectedPlayer
			for _, existing := range colliding {
				if existing == player {
					continue
				}
				if !supersedableRegistration(existing, stallBudget) {
					p.muP.Unlock()
					return false
				}
				superseded = append(superseded, existing)
			}
			if len(superseded) > 0 {
				// Release the slots before closing the superseded connections:
				// their teardown must not be able to unregister this newer
				// connection (unregisterConnection is value-scoped), and the
				// newer connection owns the registration from now on.
				for _, existing := range superseded {
					// Set the conflict flag before releasing the registration: the
					// teardown takes muP before it reads the flag, so it cannot
					// report a plain cancellation if a farewell write completes
					// between the release and the Disconnect below.
					existing.disconnectDueToDuplicateConnection.Store(true)
					p.removePlayerRegistration(existing)
				}
				p.muP.Unlock()
				for _, existing := range superseded {
					stateName := "unknown"
					if registry := existing.State(); registry != nil {
						stateName = registry.State.String()
					}
					alreadyDisconnecting := existing.disconnecting.Load()
					p.log.Info("superseding abandoned registration of player",
						"player", existing.Username(),
						"id", existing.ID(),
						"state", stateName,
						"alreadyDisconnecting", alreadyDisconnecting,
						"newConnection", player.Username())
					if alreadyDisconnecting {
						// Its kick is already in flight. Disconnecting again would
						// queue behind the same stuck write on this goroutine and
						// stall the newer login, which is what this path avoids.
						continue
					}
					// Bound its farewell write: the slot is already released
					// and its teardown is value-scoped, so this login must not
					// queue behind a client that stopped reading.
					existing.disconnectWithBudget(&component.Translation{
						Key: "multiplayer.disconnect.duplicate_login",
					}, supersedeFarewellBudget)
				}
				continue
			}
		}

		p.playerIDs[player.ID()] = player
		p.playerNames[lowerName] = player
		p.muP.Unlock()
		return true
	}
	return false
}

// maxRegisterConnectionAttempts bounds the duplicate resolution loop; one pass
// evicts the superseded registrations and the next one registers.
const maxRegisterConnectionAttempts = 5

// removePlayerRegistration deletes the player's own registry entries and
// reports whether the player was registered. Entries that have meanwhile been
// taken over by a newer connection are left alone.
//
// Callers must hold p.muP.
func (p *Proxy) removePlayerRegistration(player *connectedPlayer) (found bool) {
	if current, ok := p.playerIDs[player.ID()]; ok && current == player {
		delete(p.playerIDs, player.ID())
		found = true
	}
	lowerName := strings.ToLower(player.Username())
	if current, ok := p.playerNames[lowerName]; ok && current == player {
		delete(p.playerNames, lowerName)
	}
	return found
}

// unregisters a connected player
func (p *Proxy) unregisterConnection(player *connectedPlayer) (found bool) {
	p.muP.Lock()
	// Value-scoped removal, like Velocity's
	// connectionsByName.remove(name, connection): a connection that lost the
	// registration race (e.g. a refused duplicate whose teardown runs after the
	// winner registered) must not evict the player that owns the slot now.
	found = p.removePlayerRegistration(player)
	empty := len(p.playerIDs) == 0
	p.muP.Unlock()
	if empty {
		p.resetSessionIDIfEmpty()
	}
	return found
}

// sessionID returns the proxy session id shared by 26.2+ logins while the
// proxy has players. It is guarded by muP, like the player registry: call it
// without holding muP.
func (p *Proxy) sessionID() uuid.UUID {
	p.muP.Lock()
	defer p.muP.Unlock()
	if p.currentSessionID == uuid.Nil {
		p.currentSessionID = uuid.New()
	}
	return p.currentSessionID
}

// resetSessionIDIfEmpty clears the shared session id once the last player is
// unregistered, so a later empty proxy starts a fresh session id. The empty
// check and reset happen under one write lock.
func (p *Proxy) resetSessionIDIfEmpty() {
	p.muP.Lock()
	defer p.muP.Unlock()
	if len(p.playerIDs) == 0 {
		p.currentSessionID = uuid.Nil
	}
}

//
//
//
//
//
//

func (p *Proxy) ChannelRegistrar() *message.ChannelRegistrar {
	return p.channelRegistrar
}

//
//
//
//
//

// MessageSink is a message sink.
type MessageSink interface {
	// SendMessage sends a message component to the entity.
	SendMessage(msg component.Component, opts ...command.MessageOption) error
}

// BroadcastMessage broadcasts a message to all given sinks (e.g. Player).
func BroadcastMessage(sinks []MessageSink, msg component.Component) {
	for _, sink := range sinks {
		go func(s MessageSink) { _ = s.SendMessage(msg) }(sink)
	}
}

//
//
//

// withConnectionTimeout bounds connecting a player to a backend server with the
// configured connection timeout, which is what the config documents ("The time
// Gate waits to connect to a server before timing out"). Use it for every join
// deadline instead of re-deriving one, so a second conversion of the configured
// duration cannot creep back in - and so the join budget stays independent of
// the per-flush write budget (writeTimeout).
//
// The deadline does not run while the player answers a question of the backend, see
// joinBudget.
func withConnectionTimeout(parent context.Context, cfg *config.Config) (context.Context, context.CancelFunc) {
	return newJoinBudget(parent, time.Duration(cfg.ConnectionTimeout))
}

type (
	configProvider interface {
		config() *config.Config
	}
)
