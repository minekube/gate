package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"go.minekube.com/gate/pkg/edition/java/forge/modernforge"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/state/states"

	"github.com/dboslee/lru"
	"github.com/go-logr/logr"
	"go.uber.org/atomic"

	"go.minekube.com/gate/pkg/edition/java/internal/protoutil"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/phase"
	"go.minekube.com/gate/pkg/gate/proto"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/forge"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/plugin"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proxy/message"
	"go.minekube.com/gate/pkg/util/netutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

// Players is a list of players safe for concurrent use.
type Players interface {
	Len() int                  // Returns the size of the player list.
	Range(func(p Player) bool) // Loops through the players, breaks if func returns false.
}

type players struct {
	mu   sync.RWMutex // Protects following fields
	list map[uuid.UUID]serverPlayer
}

// serverPlayer records which serverConnection registered the player on this
// server. Removal is value-scoped to that connection so a stale connection's
// Disconnected cannot evict the player after reconnecting to the same server.
type serverPlayer struct {
	player *connectedPlayer
	conn   *serverConnection
}

func newPlayers() *players {
	return &players{list: map[uuid.UUID]serverPlayer{}}
}

// Len returns the size of the players list
func (p *players) Len() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.list)
}

// Range loops through the player list.
func (p *players) Range(fn func(p Player) bool) {
	p.mu.RLock()
	list := p.list
	p.mu.RUnlock()
	for _, entry := range list {
		if !fn(entry.player) {
			return
		}
	}
}

// PlayersToSlice returns a slice of all players.
func PlayersToSlice[R any](p Players) []R {
	var s []R
	p.Range(func(p Player) bool {
		r, ok := p.(R)
		if ok {
			s = append(s, r)
		}
		return true
	})
	return s
}

// addConn registers player for a specific backend connection.
func (p *players) addConn(conn *serverConnection, player *connectedPlayer) {
	if conn == nil || player == nil {
		return
	}
	p.mu.Lock()
	p.list[player.ID()] = serverPlayer{player: player, conn: conn}
	p.mu.Unlock()
}

// removeConn removes player only if this connection is the one currently
// registered for them on this server.
func (p *players) removeConn(conn *serverConnection, player *connectedPlayer) {
	if conn == nil || player == nil {
		return
	}
	p.mu.Lock()
	if entry, ok := p.list[player.ID()]; ok && entry.conn == conn {
		delete(p.list, player.ID())
	}
	p.mu.Unlock()
}

//
//
//
//
//
//
//
//
//
//
//

// ServerInfo is the info of a backend server.
type ServerInfo interface {
	Name() string   // Returns the server name.
	Addr() net.Addr // Returns the server address.
}

func NewServerInfo(name string, addr net.Addr) ServerInfo {
	return &serverInfo{name: name, addr: addr}
}

// ServerInfoEqual returns true if ServerInfo a and b are equal.
// They are never equal if one of them is nil.
func ServerInfoEqual(a, b ServerInfo) bool {
	return a != nil && b != nil &&
		a.Name() == b.Name() &&
		a.Addr().String() == b.Addr().String() &&
		a.Addr().Network() == b.Addr().Network()
}

func serverInfoSyncEqual(a, b ServerInfo) bool {
	if !ServerInfoEqual(a, b) {
		return false
	}
	_, aVia := a.(*viaServerInfo)
	_, bVia := b.(*viaServerInfo)
	return aVia == bVia
}

type serverInfo struct {
	name string
	addr net.Addr
}

func (i *serverInfo) Name() string {
	return i.name
}

func (i *serverInfo) Addr() net.Addr {
	return i.addr
}

func (i *serverInfo) String() string { return fmt.Sprintf("%s (%s)", i.name, i.addr.String()) }

//
//
//
//
//
//
//
//
//
//

// RegisteredServer is a backend server that has been registered with the proxy.
type RegisteredServer interface {
	ServerInfo() ServerInfo
	Players() Players // The players connected to the server on THIS proxy.
}

// RegisteredServerEqual returns true if RegisteredServer a and b are equal.
// They are never equal if one of them is nil.
func RegisteredServerEqual(a, b RegisteredServer) bool {
	return a != nil && b != nil && ServerInfoEqual(a.ServerInfo(), b.ServerInfo())
}

type registeredServer struct {
	info    ServerInfo
	players *players
}

func newRegisteredServer(info ServerInfo) *registeredServer {
	return &registeredServer{info: info, players: newPlayers()}
}

func (r *registeredServer) ServerInfo() ServerInfo {
	return r.info
}

func (r *registeredServer) Players() Players {
	return r.players
}

var _ RegisteredServer = (*registeredServer)(nil)

// BroadcastPluginMessage sends the plugin message to all players on the server.
func BroadcastPluginMessage(sinks []message.ChannelMessageSink, identifier message.ChannelIdentifier, data []byte) {
	for _, sink := range sinks {
		go func(s message.ChannelMessageSink) { _ = s.SendPluginMessage(identifier, data) }(sink)
	}
}

//
//
//
//
//
//
//
//
//

// ServerConnection is a connection to a backend server from the proxy for a client.
type ServerConnection interface {
	message.ChannelMessageSink
	message.ChannelMessageSource

	Server() RegisteredServer // Returns the server that this connection is connected to.
	Player() Player           // Returns the player that this connection is associated with.
}

type serverConnection struct {
	server *registeredServer
	player *connectedPlayer
	log    logr.Logger

	previousServer *registeredServer // nil-able
	// replaces is the connection the player leaves if this one succeeds, guarded by player.mu
	replaces *serverConnection
	// onSwitchFailed takes care of the player, who lost this connection while a
	// switch was on its way, and failedOver says that this has begun. Both are
	// guarded by player.mu, see leaveToSwitch.
	onSwitchFailed func()
	failedOver     bool

	completedJoin      atomic.Bool
	gracefulDisconnect atomic.Bool
	// playerMovedOn is claimed by the one who takes care of the player after
	// their current server is gone, see claimPlayer.
	playerMovedOn atomic.Bool
	// switchJoinPending is armed when a proxy-style reconfiguration cycle on this
	// reused backend connection completed (the backend is a proxy behind Gate,
	// e.g. a Connect tunnel, doing a /server switch). The next JoinGame from the
	// backend is the switch's JoinGame and must be forwarded to the client; any
	// later one is a duplicate.
	switchJoinPending atomic.Bool
	// joinBudget bounds the join on this connection. It is nil if the caller of the
	// connection request brought a context of their own.
	joinBudget   atomic.Pointer[joinBudget]
	pendingPings *lru.SyncCache[int64, time.Time]

	entityID int // entity ID of the player on this server connection

	mu         sync.RWMutex        // Protects following fields
	connection netmc.MinecraftConn // the backend server connection
	connPhase  phase.BackendConnectionPhase
	// backendRead observes the backend socket so that a backend which never
	// answers can be reported with its name, address and the stage the
	// connection reached; backendStage names that stage and
	// backendConnectedAt is when the backend socket was established.
	backendRead        *backendReadMonitor
	backendStage       string
	backendConnectedAt time.Time
	// bridgeDialFailure reads the dial failure of the translation bridge this
	// backend was reached through, if it was reached through one. It lets the
	// login teardown name a dynamic backend the bridge could not reach instead
	// of reporting a generic closed connection.
	bridgeDialFailure func() error
}

const pendingKeepAliveCapacity = 64

func newServerConnection(server *registeredServer, previousServer *registeredServer, player *connectedPlayer) *serverConnection {
	return &serverConnection{
		server:         server,
		player:         player,
		previousServer: previousServer,
		pendingPings:   lru.NewSync[int64, time.Time](lru.WithCapacity(pendingKeepAliveCapacity)),
		log: player.log.WithName("serverConn").WithValues(
			"serverName", server.info.Name(),
			"serverAddr", server.info.Addr()),
	}
}

var _ ServerConnection = (*serverConnection)(nil)

// returns the backend server connection, nil-able
func (s *serverConnection) conn() netmc.MinecraftConn {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.connection
}

func (s *serverConnection) SendPluginMessage(id message.ChannelIdentifier, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if id == nil {
		return errors.New("identifier must not be nil")
	}
	mc, ok := s.ensureConnected()
	if !ok {
		return netmc.ErrClosedConn
	}
	return mc.WritePacket(&plugin.Message{
		Channel: id.ID(),
		Data:    data,
	})
}

func (s *serverConnection) Server() RegisteredServer {
	if s == nil {
		return nil
	}
	return s.server
}

func (s *serverConnection) Player() Player {
	if s == nil {
		return nil
	}
	return s.player
}

func (s *serverConnection) SetPhase(phase phase.BackendConnectionPhase) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.connPhase = phase
}
func (s *serverConnection) phase() phase.BackendConnectionPhase {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connPhase
}

type (
	connRequestCxt struct {
		context.Context
		response chan<- *connResponse
		once     sync.Once
	}
	connResponse struct {
		*connectionResult
		error
	}
)

func (c *connRequestCxt) result(result *connectionResult, err error) {
	c.once.Do(func() { c.response <- &connResponse{connectionResult: result, error: err} })
}

// bridgeDialFailureProvider is implemented by a backend connection that was
// dialled through the translation bridge (via.go): it reports why the bridge could
// not reach the dynamic backend behind the connection, if it could not.
type bridgeDialFailureProvider interface {
	BridgeDialFailure() error
}

// ServerDialer provides the server connection for a joining player.
// A ServerInfo of a registered server or a RegisteredServer can implement this interface
// to provide custom connection establishment when a player wants to join a server.
// If no ServerInfo or RegisteredServer implements this interface the ServerInfo.Addr is
// used to dial the server using tcp.
type ServerDialer interface {
	Dial(ctx context.Context, player Player) (net.Conn, error)
}

func (s *serverConnection) dial(ctx context.Context) (net.Conn, error) {
	ctx, span := tracer.Start(ctx, "serverConnection.dial", trace.WithAttributes(
		attribute.String("server.name", s.server.info.Name()),
		attribute.Stringer("server.addr", s.server.info.Addr()),
	))
	defer span.End()

	var (
		sd ServerDialer
		ok bool
	)
	if sd, ok = s.Server().ServerInfo().(ServerDialer); !ok {
		if sd, ok = s.Server().(ServerDialer); !ok {
			dstAddr := s.Server().ServerInfo().Addr()
			span.SetAttributes(attribute.Stringer("server.addr", dstAddr))
			var d net.Dialer
			conn, err := d.DialContext(ctx, "tcp", dstAddr.String())
			if err != nil {
				return nil, err
			}

			return conn, nil
		}
	}
	return sd.Dial(ctx, s.player)
}

// HandshakeAddresser provides the ServerAddress sent with the packet.Handshake when a player joins the server
// implementing this interface.
// A ServerInfo of a registered server or a RegisteredServer can implement this interface.
// If no ServerInfo or RegisteredServer implements this interface the ServerInfo.Addr the default ServerAddress is used
// or the BungeeCord forwarding scheme if the proxy is in cfg.LegacyForwardingMode.
type HandshakeAddresser interface {
	HandshakeAddr(defaultPlayerVirtualHost string, player Player) (newPlayerVirtualHost string)
}

// ForwardingModeProvider lets dynamic ServerInfo implementations select the
// backend forwarding mode for this specific server registration.
type ForwardingModeProvider interface {
	ForwardingMode() config.ForwardingMode
}

// BackendVersionProvider lets dynamic ServerInfo implementations select the
// backend Minecraft version used by protocol translation.
type BackendVersionProvider interface {
	BackendVersion() string
}

// ClientProtocolProvider lets dynamic ServerInfo implementations expose the
// already-connected client protocol for per-player backend registration.
type ClientProtocolProvider interface {
	ClientProtocol() proto.Protocol
}

// BackendHandshakeAddresser provides the ServerAddress sent with the packet.Handshake
// for integrations that need the target backend server context.
type BackendHandshakeAddresser interface {
	BackendHandshakeAddr(defaultServerAddress string, player Player, target RegisteredServer) (newServerAddress string, err error)
}

func (s *serverConnection) handshakeAddr(vHost string, player Player) (string, error) {
	var ha HandshakeAddresser
	var ok bool
	usedForwarding := false
	info := s.Server().ServerInfo()
	if via, translated := info.(*viaServerInfo); translated {
		info = via.ServerInfo // the one that was registered knows what its server wants to read
	}
	if ha, ok = info.(HandshakeAddresser); !ok {
		if ha, ok = s.Server().(HandshakeAddresser); !ok {
			switch s.config().Forwarding.Mode {
			case config.LegacyForwardingMode:
				vHost = s.createLegacyForwardingAddress()
				usedForwarding = true
			case config.BungeeGuardForwardingMode:
				secret := s.config().Forwarding.BungeeGuardSecret
				vHost = s.createBungeeGuardForwardingAddress(secret)
				usedForwarding = true
			}
		}
	}
	if ha != nil {
		vHost = ha.HandshakeAddr(vHost, player)
	}
	forgeTokenSource := vHost
	if !usedForwarding {
		if backendAddresser := s.player.proxy.backendHandshakeAddresserSnapshot(); backendAddresser != nil {
			var err error
			vHost, err = backendAddresser.BackendHandshakeAddr(backendHandshakeBaseHost(vHost, s.player.Type()), player, s.Server())
			if err != nil {
				return "", err
			}
		}
	}
	if usedForwarding {
		return vHost, nil
	}
	if s.player.Type() == phase.LegacyForge {
		vHost += forge.HandshakeHostnameToken
	} else if s.player.Type() == phase.ModernForge {
		// Forge joins the hostname and the token (String.join("\0", hostName, MARKER)),
		// so the token must be appended, never replace the host. Assigning it drops the
		// virtual host, which breaks forced hosts and, behind another proxy, leaves the
		// next hop with an empty virtual host that matches no route.
		vHost = backendHandshakeBaseHost(vHost, phase.ModernForge) + modernforge.ModernToken(forgeTokenSource)
	}
	return vHost, nil
}

func backendHandshakeBaseHost(vHost string, connType phase.ConnectionType) string {
	if connType == phase.LegacyForge || connType == phase.ModernForge {
		return strings.SplitN(vHost, "\x00", 2)[0]
	}
	return vHost
}

func (s *serverConnection) connect(ctx context.Context) (result *connectionResult, err error) {
	// Connect proxy -> server
	debug := s.log.V(1)
	debug.Info("dialing backend server...")
	s.joinBudget.Store(joinBudgetOf(ctx))
	s.setBackendStage(backendStageHandshake)
	conn, err := s.dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("error connecting to backend server %q: %w", s.server.ServerInfo().Name(), err)
	}
	// Close the dialed socket on any error before the netmc connection below
	// takes ownership of it.
	connOwned := true
	defer func() {
		if connOwned {
			_ = conn.Close()
		}
	}()
	// A dynamic backend is dialled through the translation bridge. Keep the
	// bridge's failure reader with this connection, so the login teardown can
	// name the backend the bridge could not reach.
	var bridgeDialFailure func() error
	if pf, ok := conn.(bridgeDialFailureProvider); ok {
		bridgeDialFailure = pf.BridgeDialFailure
	}
	// Observe the backend socket so a backend that accepts the connection and
	// never speaks can be named (with address and stage) instead of ending in a
	// silent, generic disconnect.
	monitor := &backendReadMonitor{Conn: conn}
	conn = monitor
	s.mu.Lock()
	s.backendRead = monitor
	s.backendConnectedAt = time.Now()
	s.bridgeDialFailure = bridgeDialFailure
	s.mu.Unlock()

	if s.config().ProxyProtocolBackend {
		header := protoutil.ProxyHeader(s.player.RemoteAddr(), conn.RemoteAddr())
		debug.Info("writing proxy protocol header")
		if _, err = header.WriteTo(conn); err != nil {
			return nil, fmt.Errorf("error writing proxy protocol header to backend: %w", err)
		}
	}

	debug.Info("connected to server")

	// Wrap server connection
	logCtx := logr.NewContext(
		context.Background(),
		logr.FromContextOrDiscard(s.player.MinecraftConn.Context()),
	)
	serverMc, readLoop := netmc.NewMinecraftConn(
		logCtx, conn, proto.ClientBound,
		time.Duration(s.config().ReadTimeout),
		time.Duration(s.config().WriteTimeout),
		s.config().Compression.Level,
		nil, // backend connections are trusted; no serverbound rate limit
	)
	// From here on the netmc connection owns the dialed socket; closing
	// serverMc closes the underlying conn.
	connOwned = false
	// Buffered so a late result never blocks a handler after startHandshake
	// exits early on cancellation or skipped activation.
	resultChan := make(chan *connResponse, 1)

	// Kick off the connection process...
	if !serverMc.SwitchSessionHandler(state.Handshake) {
		handler := newBackendLoginSessionHandler(s, &connRequestCxt{
			Context:  ctx,
			response: resultChan,
		}, s.player.sessionHandlerDeps)
		serverMc.SetActiveSessionHandler(state.Handshake, handler)
		serverMc.AddSessionHandler(state.Login, handler)
	}

	// For Modern Forge server switches: set up replay relay using cached
	// FML exchanges from the initial connection. This allows the proxy to
	// respond to the new backend's fml:loginwrapper messages on behalf of
	// the client (which is already in PLAY state).
	s.player.mu.Lock()
	if s.player.forgeLoginCache != nil && s.player.connectedServer_ != nil {
		s.player.forgeReplayRelay = newModernForgeReplayRelay(s.player.forgeLoginCache)
	}
	s.player.mu.Unlock()

	// Set the connection phase, which may, for future forge (or whatever), be
	// determined at this point already
	s.mu.Lock()
	if s.gracefulDisconnect.Load() {
		s.mu.Unlock()
		// Teardown may have completed before the dial returned. Close outside
		// the lock because Disconnected() reads serverConnection state again.
		_ = netmc.CloseUnknown(serverMc)
		return nil, netmc.ErrClosedConn
	}
	s.connection = serverMc
	s.connPhase = serverMc.Type().InitialBackendPhase()
	s.mu.Unlock()

	debug.Info("establishing player connection with server...")
	return s.startHandshake(ctx, readLoop, resultChan)
}

func (s *serverConnection) startHandshake(
	ctx context.Context,
	readLoop func(),
	resultChan chan *connResponse,
) (*connectionResult, error) {
	serverMc, ok := s.ensureConnected()
	if !ok {
		return nil, netmc.ErrClosedConn
	}
	// Close the backend socket if we fail before the read loop owns it.
	owned := true
	defer func() {
		if owned {
			_ = serverMc.Close()
		}
	}()

	// Initiate the handshake.
	protocol := s.player.Protocol()
	handshake := &packet.Handshake{
		ProtocolVersion: int(protocol),
		NextStatus:      int(states.LoginState),
		Port:            int(netutil.Port(s.server.ServerInfo().Addr())),
	}

	// Set handshake ServerAddress
	{
		playerVHost := netutil.Host(s.player.virtualHost)
		if playerVHost == "" {
			playerVHost = netutil.Host(s.server.ServerInfo().Addr())
		}
		serverAddress, err := s.handshakeAddr(playerVHost, s.player)
		if err != nil {
			return nil, fmt.Errorf("error resolving backend handshake address: %w", err)
		}
		handshake.ServerAddress = serverAddress
	}
	if err := serverMc.BufferPacket(handshake); err != nil {
		return nil, fmt.Errorf("error buffer handshake packet in server connection: %w", err)
	}

	// Set server's protocol & state
	// after writing handshake, but before writing ServerLogin
	serverMc.SetProtocol(protocol)
	if !serverMc.SwitchSessionHandler(state.Login) {
		return nil, fmt.Errorf("error switching session handler to login in server connection")
	}

	serverLogin := &packet.ServerLogin{
		Username: s.player.Username(),
	}
	if s.player.IdentifiedKey() == nil &&
		s.player.Protocol().GreaterEqual(version.Minecraft_1_19_3) {
		serverLogin.HolderID = s.player.ID()
	} else {
		serverLogin.PlayerKey = s.player.IdentifiedKey()
	}

	// Kick off the connection process
	// connection from proxy -> backend server
	if err := serverMc.WritePacket(serverLogin); err != nil {
		return nil, fmt.Errorf("error writing ServerLogin packet to server connection: %w", err)
	}
	s.setBackendStage(backendStageLogin)
	owned = false
	go readLoop()

	// Block until we get a result or the request context is canceled.
	select {
	case r := <-resultChan:
		return r.connectionResult, r.error
	case <-ctx.Done():
		s.disconnect()
		return nil, ctx.Err()
	}
}

func (s *serverConnection) createLegacyForwardingAddress() string {
	// BungeeCord IP forwarding is simply a special injection after the "address" in the handshake,
	// separated by \0 (the null byte). In order, you send the original host, the player's IP, their
	// ID (undashed), and if you are in online-mode, their login properties (from Mojang).
	playerIP := netutil.Host(s.player.RemoteAddr())
	b := new(strings.Builder)
	b.WriteString(s.server.ServerInfo().Addr().String())
	const sep = "\000"
	b.WriteString(sep)
	b.WriteString(playerIP)
	b.WriteString(sep)
	b.WriteString(s.player.profile.ID.Undashed())
	b.WriteString(sep)
	// Add BungeeForge extraData property for Forge client compatibility.
	properties := s.player.profile.Properties
	if marker := s.forgeExtraDataProperty(); marker != "" {
		properties = append(properties, profile.Property{Name: "extraData", Value: marker})
	}
	props, err := json.Marshal(properties)
	if err != nil { // should never happen
		panic(err)
	}
	b.WriteString(string(props)) // first convert props to string
	return b.String()
}

func (s *serverConnection) createBungeeGuardForwardingAddress(secret string) string {
	// Bungeeguard IP forwading is the same as the legacy Bungeecord IP forwarding but with an additional
	// property in the profile properties that contains the bungeeguard-token.
	playerIP := netutil.Host(s.player.RemoteAddr())
	b := new(strings.Builder)
	b.WriteString(s.server.ServerInfo().Addr().String())
	const sep = "\000"
	b.WriteString(sep)
	b.WriteString(playerIP)
	b.WriteString(sep)
	b.WriteString(s.player.profile.ID.Undashed())
	b.WriteString(sep)
	// Add BungeeForge extraData property for Forge client compatibility.
	properties := s.player.profile.Properties
	if marker := s.forgeExtraDataProperty(); marker != "" {
		properties = append(properties, profile.Property{Name: "extraData", Value: marker})
	}
	properties = append(properties, profile.Property{Name: "bungeeguard-token", Value: secret})
	props, err := json.Marshal(properties)
	if err != nil { // should never happen
		panic(err)
	}
	b.WriteString(string(props)) // first convert props to string
	return b.String()
}

// forgeExtraDataProperty returns the Forge marker for BungeeForge's extraData property.
// BungeeForge expects a property named "extraData" with a value starting with "\x01FML"
// (for Forge 1.8-1.20.1) or "\x01FORGE" (for 1.20.2+).
func (s *serverConnection) forgeExtraDataProperty() string {
	if s.player.Type() == phase.ModernForge {
		vHost := netutil.Host(s.player.virtualHost)
		for _, pt := range strings.Split(vHost, "\000") {
			if strings.HasPrefix(pt, "FML2") || strings.HasPrefix(pt, "FML3") || strings.HasPrefix(pt, "FORGE") {
				return "\x01" + pt
			}
		}
	} else if s.player.Type() == phase.LegacyForge {
		return "\x01FML\x00"
	}
	return ""
}

// Returns the active backend server connection or false if inactive.
func (s *serverConnection) ensureConnected() (backend netmc.MinecraftConn, connected bool) {
	if s == nil {
		return nil, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.connection, s.connection != nil
}

// owned reports whether this connection is still the player's current or
// in-flight backend. A superseded serverConnection is owned by neither.
func (s *serverConnection) owned() bool {
	return s != nil && s.player != nil && s.player.ownsConnection(s)
}

func (s *serverConnection) setEntityID(id int) {
	s.mu.Lock()
	s.entityID = id
	s.mu.Unlock()
}

func (s *serverConnection) getEntityID() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.entityID
}

// Ensures that this server connection remains "active": the connection is established and not
// closed, the player is still connected to the server, and the player still remains online.
func (s *serverConnection) active() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	conn := s.connection
	s.mu.RUnlock()
	return conn != nil && !netmc.Closed(conn) &&
		!s.gracefulDisconnect.Load() &&
		s.player.Active() && s.owned()
}

// disconnects from the server
func (s *serverConnection) disconnect() {
	s.mu.Lock()
	conn := s.connection
	if conn == nil || !netmc.Closed(conn) {
		// A connection that was lost before stays lost: marking it now would keep
		// the handler of the loss from moving the player on.
		s.gracefulDisconnect.Store(true)
	}
	s.connection = nil // nil means not connected
	s.mu.Unlock()
	if conn == nil || netmc.Closed(conn) {
		// Only close if not already closing (closeOnce would deadlock otherwise).
		return
	}
	// Close outside the lock: netmc invokes the active session handler's
	// Disconnected() synchronously from Close(), and every backend handler's
	// teardown reads serverConnection state again (reportStalledBackend ->
	// backendStallSnapshot, ensureConnected, ...). Go mutexes are not reentrant,
	// so closing under s.mu deadlocked the whole teardown: a backend that ended
	// the CONFIGURATION phase left the join parked forever (no disconnect reason
	// reached the client, the player stayed registered and the next attempt was
	// refused with "You are already connected to this server!").
	_ = netmc.CloseUnknown(conn)
}

// Indicates that we have completed the plugin process.
func (s *serverConnection) completeJoin() {
	if s.completedJoin.CompareAndSwap(false, true) {
		s.mu.Lock()
		if s.connPhase == phase.UnknownBackendPhase {
			// Now we know
			s.connPhase = phase.VanillaBackendPhase
			if s.connection != nil {
				s.connection.SetType(phase.Vanilla)
			}
		}
		s.mu.Unlock()
	}
}

func (s *serverConnection) config() *config.Config {
	return s.player.config()
}
