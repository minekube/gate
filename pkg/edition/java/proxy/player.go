package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robinbraemer/event"

	cfgpacket "go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/state/states"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/internal/future"
	"go.minekube.com/gate/pkg/util/netutil"
	"go.minekube.com/gate/pkg/util/sets"

	"github.com/go-logr/logr"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/common/minecraft/component/codec/legacy"
	"go.uber.org/atomic"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/forge/modinfo"
	"go.minekube.com/gate/pkg/edition/java/lite"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/chat"
	"go.minekube.com/gate/pkg/edition/java/proxy/crypto"
	"go.minekube.com/gate/pkg/edition/java/proxy/phase"
	"go.minekube.com/gate/pkg/edition/java/proxy/tablist"
	internaltablist "go.minekube.com/gate/pkg/internal/tablist"

	"go.minekube.com/gate/pkg/command"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/plugin"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/title"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/message"
	"go.minekube.com/gate/pkg/edition/java/proxy/player"
	"go.minekube.com/gate/pkg/util/permission"
	"go.minekube.com/gate/pkg/util/uuid"
)

// Player is a connected Minecraft player.
type Player interface { // TODO convert to struct(?) bc this is a lot of methods and only *connectedPlayer implements it
	Inbound
	netmc.PacketWriter
	command.Source
	message.ChannelMessageSource
	// ChannelMessageSink sends a plugin message to the player's client.
	//
	// Note that this method does not send a plugin message to the server the player
	// is connected to. You should only use this method if you are trying to communicate
	// with a mod that is installed on the player's client.
	// To send a plugin message to the server from the player,
	// you should use CurrentServer(), check for non-nil and then currSrv.SendPluginMessage().
	message.ChannelMessageSink
	crypto.KeyIdentifiable

	ID() uuid.UUID    // The Minecraft ID of the player.
	Username() string // The username of the player.
	// CurrentServer returns the current server connection of the player.
	CurrentServer() ServerConnection // May be nil, if there is no backend server connection!
	Ping() time.Duration             // The player's ping or -1 if currently unknown.
	OnlineMode() bool                // Whether the player was authenticated with Mojang's session servers.
	// CreateConnectionRequest creates a connection request to begin switching the backend server.
	CreateConnectionRequest(target RegisteredServer) ConnectionRequest
	GameProfile() profile.GameProfile // Returns the player's game profile.
	Settings() player.Settings        // The player's client settings. Returns player.DefaultSettings if unknown.
	// Disconnect disconnects the player with a reason.
	// Once called, further interface calls to this player become undefined.
	Disconnect(reason component.Component)
	// SpoofChatInput sends chats input onto the player's current server as if
	// they typed it into the client chat box.
	SpoofChatInput(input string) error
	// SendResourcePack sends the specified resource pack from url to the user.
	// If at all possible, specify an 20-byte SHA-1 hash of the resource pack file.
	// To monitor the status of the sent resource pack, subscribe to PlayerResourcePackStatusEvent.
	SendResourcePack(info ResourcePackInfo) error
	// AppliedResourcePacks returns all applied resource packs that were applied to the player.
	AppliedResourcePacks() []*ResourcePackInfo
	// PendingResourcePacks returns all pending resource packs that are currently being sent to the player.
	PendingResourcePacks() []*ResourcePackInfo
	// SendActionBar sends an action bar to the player.
	SendActionBar(msg component.Component) error
	// TabList returns the player's tab list.
	// Used for modifying the player's tab list and header/footer.
	TabList() tablist.TabList
	ClientBrand() string // Returns the player's client brand. Empty if unspecified.
	// TransferToHost transfers the player to the specified host.
	// The host should be in the format of "host:port" or just "host" in which case the port defaults to 25565.
	// If the player is from a version lower than 1.20.5, this method will return ErrTransferUnsupportedClientProtocol.
	TransferToHost(addr string) error

	// AppliedResourcePack returns the resource pack that was applied to the player.
	// Returns nil if no resource pack was applied.
	//
	// Deprecated: Use AppliedResourcePacks instead.
	AppliedResourcePack() *ResourcePackInfo
	// PendingResourcePack returns the resource pack that is currently being sent to the player.
	// Returns nil if no resource pack is being sent.
	//
	// Deprecated: Use PendingResourcePacks instead.
	PendingResourcePack() *ResourcePackInfo

	// Context retrieves the player's context.
	// This context is invalidated when the player's connection is closed.
	//
	// It is beneficial for managing timeouts, cancellations, and other
	// operations that depend on the player, allowing them to run in the
	// background only while the player connection remains active.
	Context() context.Context

	// Looking for more methods?
	//
	// Use the dedicated packages:
	//  - https://pkg.go.dev/go.minekube.com/gate/pkg/edition/java/bossbar
	//  - https://pkg.go.dev/go.minekube.com/gate/pkg/edition/java/title
	//  - https://pkg.go.dev/go.minekube.com/gate/pkg/edition/java/cookie
	//  - https://pkg.go.dev/go.minekube.com/gate/pkg/edition/java/sound
	//  - https://pkg.go.dev/go.minekube.com/gate/pkg/edition/java/proxy/tablist
}

type connectedPlayer struct {
	netmc.MinecraftConn
	*sessionHandlerDeps

	log                 logr.Logger
	virtualHost         net.Addr
	onlineMode          bool
	profile             *profile.GameProfile
	ping                atomic.Duration
	permFunc            permission.Func
	playerKey           crypto.IdentifiedKey // 1.19+
	resourcePackHandler resourcepack.Handler
	bundleHandler       *resourcepack.BundleDelimiterHandler
	chatQueue           *chatQueue
	handshakeIntent     packet.HandshakeIntent
	// This field is true if this connection is being disconnected
	// due to another connection logging in with the same GameProfile.
	disconnectDueToDuplicateConnection atomic.Bool
	// disconnecting is set as soon as the proxy starts kicking this player
	// (Disconnect). From then on the registration no longer describes a live
	// session, even while the farewell write is still in flight or stuck.
	// netmc.KnownDisconnect is not a substitute: it only recognizes netmc's own
	// connection type, so it reports false for a connectedPlayer (which wraps
	// the connection) and for any substituted MinecraftConn, and it also turns
	// true for every known Close, not only a kick.
	disconnecting              atomic.Bool
	clientsideChannels         *sets.CappedSet[string]
	pendingConfigurationSwitch atomic.Bool

	tabList        internaltablist.InternalTabList // Player's tab list
	bossBarManager *bossBarManager                 // Boss bar manager for 1.20.2+

	mu                   sync.RWMutex // Protects following fields
	connectedServer_     *serverConnection
	connInFlight         *serverConnection
	connInFlightStart    time.Time // when connInFlight was set; zero if none
	settings             player.Settings
	clientSettingsPacket *packet.ClientSettings
	modInfo              *modinfo.ModInfo
	connPhase            phase.ClientConnectionPhase
	forgeLoginRelay      *modernForgeLoginRelay  // non-nil during initial Modern Forge login relay
	forgeReplayRelay     *modernForgeReplayRelay // non-nil during server switch FML replay
	forgeLoginCache      []forgeLoginExchange    // cached FML exchanges from initial connection

	clientBrand string // may be empty
	// clientModList is the raw minecraft:mod_list payload the client sent after
	// login (26.4+). The client sends it once, so it is replayed to every backend.
	clientModList []byte

	serversToTry []string // names of servers to try if we got disconnected from previous
	tryIndex     int
}

var _ Player = (*connectedPlayer)(nil)

const maxClientsidePluginChannels = 1024

func newConnectedPlayer(
	conn netmc.MinecraftConn,
	profile *profile.GameProfile,
	virtualHost net.Addr,
	handshakeIntent packet.HandshakeIntent,
	onlineMode bool,
	playerKey crypto.IdentifiedKey, // nil-able
	sessionHandlerDeps *sessionHandlerDeps,
) *connectedPlayer {
	var ping atomic.Duration
	ping.Store(-1)

	p := &connectedPlayer{
		sessionHandlerDeps: sessionHandlerDeps,
		MinecraftConn:      conn,
		log: logr.FromContextOrDiscard(conn.Context()).WithName("player").WithValues(
			"name", profile.Name, "id", profile.ID),
		profile:            profile,
		virtualHost:        virtualHost,
		handshakeIntent:    handshakeIntent,
		clientsideChannels: sets.NewCappedSet[string](maxClientsidePluginChannels),
		onlineMode:         onlineMode,
		connPhase:          conn.Type().InitialClientPhase(),
		ping:               ping,
		permFunc:           func(string) permission.TriState { return permission.Undefined },
		playerKey:          playerKey,
	}
	p.resourcePackHandler = resourcepack.NewHandler(p, p.eventMgr)
	p.bundleHandler = &resourcepack.BundleDelimiterHandler{Player: p}
	p.chatQueue = newChatQueue(p)
	p.tabList = internaltablist.New(p)
	p.bossBarManager = newBossBarManager(p)
	return p
}

func (p *connectedPlayer) IdentifiedKey() crypto.IdentifiedKey { return p.playerKey }

// BossBarManager returns the player's boss bar manager.
// It is used to handle proxy-level boss bars during server transitions on 1.20.2+.
func (p *connectedPlayer) BossBarManager() *bossBarManager { return p.bossBarManager }

func (p *connectedPlayer) connectionInFlight() *serverConnection {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.connInFlight
}

func (p *connectedPlayer) connectionInFlightOrConnectedServer() *serverConnection {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.connInFlight != nil {
		return p.connInFlight
	}
	return p.connectedServer_
}

// configuringServer returns the server the client in its configuration belongs to.
// A switch disconnects the current server before it sends the client there, so a
// current server that is still connected is reconfiguring the client itself.
func (p *connectedPlayer) configuringServer() *serverConnection {
	if current := p.connectedServer(); current != nil {
		if conn := current.conn(); conn != nil && !netmc.Closed(conn) {
			return current
		}
	}
	return p.connectionInFlightOrConnectedServer()
}

// ownsConnection reports whether conn is the player's in-flight connection or
// its current connected server. A superseded serverConnection is owned by
// neither and must not install state, route packets, or drive failover.
func (p *connectedPlayer) ownsConnection(conn *serverConnection) bool {
	if conn == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.connInFlight == conn || p.connectedServer_ == conn
}

// supersededBy reports whether another in-flight or connected server now
// belongs to the player, so a late result for conn must not disturb it. The
// server the player is about to leave for conn is not such a server: if conn
// fails, the player is still on it and has to be told why. Unless that server was
// lost as well: then its loss is what moves the player on, see leaveToSwitch.
func (p *connectedPlayer) supersededBy(conn *serverConnection) bool {
	if conn == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return (p.connInFlight != nil && p.connInFlight != conn) ||
		(conn.replaces != nil && conn.replaces.failedOver) ||
		(p.connectedServer_ != nil && p.connectedServer_ != conn && p.connectedServer_ != conn.replaces)
}

// leaveToSwitch reports whether the player, who lost their current server conn, is
// left to a switch that is on its way. If that switch fails, f takes care of them.
// Otherwise the caller has to do so now.
func (p *connectedPlayer) leaveToSwitch(conn *serverConnection, f func()) bool {
	p.mu.Lock()
	if conn == nil || p.connectedServer_ != conn {
		p.mu.Unlock()
		return false
	}
	if p.connInFlight == nil {
		conn.failedOver = true
		p.mu.Unlock()
		return false
	}
	conn.onSwitchFailed = f
	p.mu.Unlock()
	if h, ok := p.ActiveSessionHandler().(*clientConfigSessionHandler); ok {
		h.serverLost()
	}
	return true
}

// leftBehind reports whether the loss of conn is nothing the caller has to act on
// now: the player is on another server, or left to a switch, see leaveToSwitch.
func (p *connectedPlayer) leftBehind(conn *serverConnection, f func()) bool {
	return p.leaveToSwitch(conn, f) ||
		(conn != nil && conn != p.connectedServer() && p.supersededBy(conn))
}

// clearConnectedServerIf clears the current connected server only if it is
// still conn. It prevents a stale switch path from clearing a newer server.
func (p *connectedPlayer) clearConnectedServerIf(conn *serverConnection) bool {
	if conn == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.connectedServer_ != conn {
		return false
	}
	p.connectedServer_ = nil
	return true
}

// clearInFlightConnectionIf clears the in-flight connection only if it is
// still conn, so a failed or cancelled request cannot clear its successor.
func (p *connectedPlayer) clearInFlightConnectionIf(conn *serverConnection) bool {
	if conn == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.connInFlight != conn {
		return false
	}
	p.connInFlight = nil
	p.connInFlightStart = time.Time{}
	return true
}

// claimInFlightConnection atomically checks the single in-flight/current
// server invariants and installs a new in-flight connection. Concurrent
// connection requests cannot both pass the check and overwrite each other.
func (p *connectedPlayer) claimInFlightConnection(server *registeredServer, previousServer *registeredServer) (*serverConnection, ConnectionStatus, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.connInFlight != nil || (p.connectedServer_ != nil && !p.connectedServer_.completedJoin.Load()) {
		return nil, InProgressConnectionStatus, false
	}
	if p.connectedServer_ != nil && RegisteredServerEqual(p.connectedServer_.Server(), server) {
		return nil, AlreadyConnectedConnectionStatus, false
	}
	conn := newServerConnection(server, previousServer, p)
	if current := p.connectedServer_; current != nil && !current.failedOver {
		conn.replaces = current
	}
	p.connInFlight = conn
	p.connInFlightStart = time.Now()
	return conn, SuccessConnectionStatus, true
}

func (p *connectedPlayer) phase() phase.ClientConnectionPhase {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.connPhase
}

func (p *connectedPlayer) HasPermission(permission string) bool {
	return p.PermissionValue(permission).Bool()
}

func (p *connectedPlayer) PermissionValue(permission string) permission.TriState {
	return p.permFunc(permission)
}

func (p *connectedPlayer) Ping() time.Duration {
	return p.ping.Load()
}

func (p *connectedPlayer) OnlineMode() bool {
	return p.onlineMode
}

func (p *connectedPlayer) GameProfile() profile.GameProfile {
	return *p.profile
}

func (p *connectedPlayer) TabList() tablist.TabList { return p.tabList }

var (
	ErrNoBackendConnection = errors.New("player has no backend server connection yet")
	ErrTooLongChatMessage  = errors.New("server bound chat message can not exceed 256 characters")
)

func (p *connectedPlayer) SpoofChatInput(input string) error {
	if len(input) > chat.MaxServerBoundMessageLength {
		return ErrTooLongChatMessage
	}

	msg := &chat.Builder{
		Protocol: p.Protocol(),
		Sender:   p.ID(),
		Message:  input,
	}

	if p.Protocol().GreaterEqual(version.Minecraft_1_19) {
		if cq := p.currentChatQueue(); cq != nil {
			cq.QueuePacketWithFunction(func(chatState *ChatState) proto.Packet {
				msg.Timestamp = chatState.LastTimestamp()
				msg.LastSeenMessages = chatState.CreateLastSeen()
				return msg.ToServer()
			})
		}
		return nil
	}

	serverMc, ok := p.ensureBackendConnection()
	if !ok {
		return ErrNoBackendConnection
	}
	return serverMc.WritePacket(msg.ToServer())
}

func (p *connectedPlayer) ensureBackendConnection() (netmc.MinecraftConn, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.connectedServer_ == nil {
		// Player has no backend connection.
		return nil, false
	}
	serverMc := p.connectedServer_.conn()
	if serverMc == nil {
		// Player's backend connection is not yet connected to a server.
		return nil, false
	}
	return serverMc, true
}

// currentChatQueue returns the player's active chat queue under the player lock.
func (p *connectedPlayer) currentChatQueue() *chatQueue {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.chatQueue
}

// closeChatQueue marks the player's current chat queue closed without holding
// p.mu across the close. teardown uses it so queued writes stop immediately.
func (p *connectedPlayer) closeChatQueue() {
	p.mu.RLock()
	cq := p.chatQueue
	p.mu.RUnlock()
	if cq != nil {
		cq.close()
	}
}

// activeBackendConnection returns the player's current owned, live backend
// connection. Unlike ensureBackendConnection it rejects stale serverConnection
// values and closed connections, so late chat-queue tasks cannot write to an
// old backend after a switch or teardown.
func (p *connectedPlayer) activeBackendConnection() (netmc.MinecraftConn, bool) {
	p.mu.RLock()
	sc := p.connectedServer_
	p.mu.RUnlock()
	if sc == nil || !sc.active() {
		return nil, false
	}
	mc := sc.conn()
	if mc == nil || netmc.Closed(mc) {
		return nil, false
	}
	return mc, true
}

func (p *connectedPlayer) SendResourcePack(info ResourcePackInfo) error {
	if err := p.resourcePackHandler.CheckAlreadyAppliedPack(info.Hash); err != nil {
		return err
	}
	if !p.Protocol().GreaterEqual(version.Minecraft_1_8) {
		return nil
	}
	return p.resourcePackHandler.QueueResourcePack(&info)
}

//nolint:unused
func (p *connectedPlayer) clearResourcePacks() error {
	defer p.resourcePackHandler.ClearAppliedResourcePacks()
	if p.Protocol().GreaterEqual(version.Minecraft_1_20_3) {
		return p.WritePacket(&packet.RemoveResourcePack{})
	}
	return nil
}

//nolint:unused
func (p *connectedPlayer) removeResourcePacks(ids ...uuid.UUID) error {
	if !p.Protocol().GreaterEqual(version.Minecraft_1_20_3) {
		return nil
	}
	for _, id := range ids {
		if p.resourcePackHandler.Remove(id) {
			err := p.WritePacket(&packet.RemoveResourcePack{ID: id})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// ResourcePackInfo is resource-pack options for Player.SendResourcePack.
type ResourcePackInfo = resourcepack.Info

// ResourcePackOrigin represents the origin of the resource-pack.
type ResourcePackOrigin = resourcepack.Origin

const (
	DownstreamServerResourcePackOrigin = resourcepack.DownstreamServerOrigin
	PluginOnProxyResourcePackOrigin    = resourcepack.PluginOnProxyOrigin
)

// AppliedResourcePack returns the resource-pack that was applied and accepted by the player.
// It returns nil if there is no applied resource-pack.
func (p *connectedPlayer) AppliedResourcePack() *ResourcePackInfo {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.resourcePackHandler.FirstAppliedPack()
}

// AppliedResourcePacks returns all applied resource-packs that were applied and accepted by the player.
func (p *connectedPlayer) AppliedResourcePacks() []*ResourcePackInfo {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.resourcePackHandler.AppliedResourcePacks()
}

// PendingResourcePack returns the resource-pack that is currently being sent to the player.
// It returns nil if there is no pending resource-pack.
func (p *connectedPlayer) PendingResourcePack() *ResourcePackInfo {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.resourcePackHandler.FirstPendingPack()
}

// PendingResourcePacks returns all pending resource-packs that are currently being sent to the player.
func (p *connectedPlayer) PendingResourcePacks() []*ResourcePackInfo {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.resourcePackHandler.PendingResourcePacks()
}

func (p *connectedPlayer) VirtualHost() net.Addr {
	return p.virtualHost
}

func (p *connectedPlayer) Active() bool {
	return !netmc.Closed(p.MinecraftConn)
}

// WithMessageSender modifies the sender identity of the chat message.
func WithMessageSender(id uuid.UUID) command.MessageOption {
	return messageApplyOption(func(o any) {
		if b, ok := o.(*chat.Builder); ok {
			b.Sender = id
		}
	})
}

// MessageType is a chat message type.
type MessageType = chat.MessageType

// Chat message types.
const (
	// ChatMessageType is a standard chat message and
	// lets the chat message appear in the client's HUD.
	// These messages can be filtered out by the client's settings.
	ChatMessageType = chat.ChatMessageType
	// SystemMessageType is a system chat message.
	// e.g. client is willing to accept messages from commands,
	// but does not want general chat from other players.
	// It lets the chat message appear in the client's HUD and can't be dismissed.
	SystemMessageType = chat.SystemMessageType
	// GameInfoMessageType lets the chat message appear above the player's main HUD.
	// This text format doesn't support many component features, such as hover events.
	GameInfoMessageType = chat.GameInfoMessageType
)

// WithMessageType modifies chat message type.
func WithMessageType(t MessageType) command.MessageOption {
	return messageApplyOption(func(o any) {
		if b, ok := o.(*chat.Builder); ok {
			if t != ChatMessageType {
				t = SystemMessageType
			}
			b.Type = t
		}
	})
}

type messageApplyOption func(o any)

func (a messageApplyOption) Apply(o any) { a(o) }

func (p *connectedPlayer) SendMessage(msg component.Component, opts ...command.MessageOption) error {
	if msg == nil {
		return nil // skip nil message
	}
	b := chat.Builder{
		Protocol:  p.Protocol(),
		Type:      ChatMessageType,
		Sender:    p.ID(),
		Component: msg,
	}
	for _, o := range opts {
		o.Apply(b)
	}
	return p.WritePacket(b.ToClient())
}

var legacyJsonCodec = &legacy.Legacy{}

func (p *connectedPlayer) SendActionBar(msg component.Component) error {
	if msg == nil {
		return nil // skip nil message
	}
	protocol := p.Protocol()
	if protocol.GreaterEqual(version.Minecraft_1_11) {
		// Use the title packet instead.
		pkt, err := title.New(protocol, &title.Builder{
			Action:    title.SetActionBar,
			Component: *chat.FromComponent(msg),
		})
		if err != nil {
			return err
		}
		return p.WritePacket(pkt)
	}

	// Due to issues with action bar packets, we'll need to convert the text message into a
	// legacy message and then put the legacy text into a component... (╯°□°)╯︵ ┻━┻!
	b := new(strings.Builder)
	if err := legacyJsonCodec.Marshal(b, msg); err != nil {
		return err
	}
	m, err := json.Marshal(map[string]string{"text": b.String()})
	if err != nil {
		return err
	}
	return p.WritePacket(&chat.LegacyChat{
		Message: string(m),
		Type:    chat.GameInfoMessageType,
		Sender:  uuid.Nil,
	})
}

func (p *connectedPlayer) SendPluginMessage(identifier message.ChannelIdentifier, data []byte) error {
	return p.WritePacket(&plugin.Message{
		Channel: identifier.ID(),
		Data:    data,
	})
}

// Finds another server to attempt to log into, if we were unexpectedly disconnected from the server.
// current is the current server of the player is on, so we skip this server and not connect to it.
// current can be nil if there is no current server.
// MAY RETURN NIL if no next server available!
func (p *connectedPlayer) nextServerToTry(current RegisteredServer) RegisteredServer {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.serversToTry) == 0 {
		// Extract hostname from virtual host and convert to lowercase
		virtualHostStr := p.getVirtualHostname()
		p.serversToTry = p.config().ForcedHosts[virtualHostStr]
	}
	if len(p.serversToTry) == 0 {
		connOrder := p.config().Try
		if len(connOrder) == 0 {
			return nil
		} else {
			p.serversToTry = connOrder
		}
	}

	sameName := func(rs RegisteredServer, name string) bool {
		return rs.ServerInfo().Name() == name
	}

	for i := p.tryIndex; i < len(p.serversToTry); i++ {
		toTry := p.serversToTry[i]
		if (p.connectedServer_ != nil && sameName(p.connectedServer_.Server(), toTry)) ||
			(p.connInFlight != nil && sameName(p.connInFlight.Server(), toTry)) ||
			(current != nil && sameName(current, toTry)) {
			continue
		}

		p.tryIndex = i
		if s := p.proxy.Server(toTry); s != nil {
			return s
		}
	}
	return nil
}

// getVirtualHostname extracts the hostname from the virtual host address and converts it to lowercase.
func (p *connectedPlayer) getVirtualHostname() string {
	if p.virtualHost == nil {
		return ""
	}

	// Use Gate's existing utility functions to clean the virtual host
	// 1. Clear virtual host (removes forge separators, TCPShield separators, etc.)
	// 2. Extract hostname (removes port)
	// 3. Convert to lowercase for consistent matching
	virtualHostStr := p.virtualHost.String()
	cleanedHost := lite.ClearVirtualHost(virtualHostStr)
	hostname := netutil.HostStr(cleanedHost)

	return strings.ToLower(hostname)
}

// player's connection is closed at this point,
// now need to disconnect backend server connection, if any.
func (p *connectedPlayer) teardown() {
	p.closeChatQueue()

	p.mu.Lock()
	connInFlight := p.connInFlight
	connectedServer := p.connectedServer_
	// Clear ownership before closing the connections: handlers running during
	// disconnect must observe that this session no longer owns a backend.
	p.connInFlight = nil
	p.connInFlightStart = time.Time{}
	p.connectedServer_ = nil
	p.mu.Unlock()
	if connInFlight != nil {
		connInFlight.disconnect()
	}
	if connectedServer != nil {
		connectedServer.disconnect()
	}

	var status LoginStatus
	if p.registrar.unregisterConnection(p) {
		if p.disconnectDueToDuplicateConnection.Load() {
			status = ConflictingLoginStatus
		} else {
			status = SuccessfulLoginStatus
		}
	} else {
		if p.disconnectDueToDuplicateConnection.Load() {
			// The registration was already released by the newer connection that
			// superseded this one; the disconnect is still a conflict, not a user
			// cancelation, so status reporting stays truthful.
			status = ConflictingLoginStatus
		} else if netmc.KnownDisconnect(p) {
			status = CanceledByProxyLoginStatus
		} else {
			status = CanceledByUserLoginStatus
		}
	}
	p.eventMgr.Fire(&DisconnectEvent{
		player:      p,
		loginStatus: status,
	})
}

// may be nil!
func (p *connectedPlayer) CurrentServer() ServerConnection {
	if cs := p.connectedServer(); cs != nil {
		return cs
	}
	// We must return an explicit nil, not a (*serverConnection)(nil).
	return nil
}

func (p *connectedPlayer) connectedServer() *serverConnection {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.connectedServer_
}

func (p *connectedPlayer) Username() string { return p.profile.Name }

func (p *connectedPlayer) ID() uuid.UUID { return p.profile.ID }

func (p *connectedPlayer) Disconnect(reason component.Component) {
	p.disconnectWithBudget(reason, 0)
}

// disconnectWithBudget disconnects the player, bounding the farewell write by
// budget (0 = the connection's own write budget). A caller that cannot afford
// to wait for a client that stopped reading - a duplicate login superseding
// this session - passes a short budget.
func (p *connectedPlayer) disconnectWithBudget(reason component.Component, budget time.Duration) {
	if p.disconnecting.Load() || !p.Active() {
		return
	}
	// Only one caller owns the farewell write and close. The atomic claim must
	// happen before the write so concurrent Disconnect/DisconnectAll callers
	// cannot both send a disconnect packet.
	if !p.disconnecting.CompareAndSwap(false, true) {
		return
	}
	reason = normalizeDisconnectReason(reason)
	// disconnecting was claimed above before the farewell write: CloseWith only
	// closes the connection (and so only runs the teardown that unregisters the
	// player) after that write returns, and a client that stopped reading can
	// hold it for the whole write budget, or forever on a build without one.

	var r string
	b := new(strings.Builder)
	if (&legacy.Legacy{}).Marshal(b, reason) == nil {
		r = b.String()
	}

	if netmc.CloseWithBudget(p, packet.NewDisconnect(reason, p.Protocol(), p.State().State), budget) == nil {
		p.log.Info("player has been disconnected", "reason", r)
		return
	}
	// The close may still have completed: netmc bounds the farewell write with
	// the connection's write budget, so a client that stopped reading no longer
	// keeps the registration alive. Report that episode the same way, naming the
	// budget that ended it instead of leaving the disconnect unlogged.
	if !p.Active() {
		attrs := []any{"reason", r}
		if kind, budget, ok := netmc.DeadlineClose(p.MinecraftConn); ok {
			attrs = append(attrs, "closeKind", string(kind), "budget", budget)
		}
		p.log.Info("player has been disconnected", attrs...)
	}
}

// WriteTimeout reports the client connection's per-flush write budget, so
// netmc.CloseWith can bound a farewell write even when the underlying socket
// ignores SetWriteDeadline (a wrapped tunnel stream on the Connect edge).
func (p *connectedPlayer) WriteTimeout() time.Duration {
	if b, ok := p.MinecraftConn.(interface{ WriteTimeout() time.Duration }); ok {
		return b.WriteTimeout()
	}
	return 0
}

// The deadline-close cause has to be forwarded explicitly: connectedPlayer
// embeds the netmc.MinecraftConn *interface*, and an embedded interface
// promotes none of netmc's extra methods. Without these three, a close Gate
// performed on its write budget (the fallback close in netmc.CloseWithBudget,
// which receives this player as the connection) would be recorded on the
// wrapped connection but unreadable through the wrapper - and the player's
// "player has been disconnected" line would name no cause, making our own
// release of the registration look like the client simply going away.
var _ netmc.DeadlineCloseRecorder = (*connectedPlayer)(nil)

// RecordDeadlineClose records the first configured deadline that closed this
// player's connection.
func (p *connectedPlayer) RecordDeadlineClose(kind netmc.DeadlineKind, budget time.Duration) {
	if rec, ok := p.MinecraftConn.(netmc.DeadlineCloseRecorder); ok {
		rec.RecordDeadlineClose(kind, budget)
	}
}

// DeadlineCloseCause reports the configured deadline that closed this player's
// connection, if Gate closed it on one.
func (p *connectedPlayer) DeadlineCloseCause() (netmc.DeadlineKind, time.Duration, bool) {
	return netmc.DeadlineClose(p.MinecraftConn)
}

// FarewellBudgetExceeded forwards the budget close of the farewell write, so it
// is recorded and logged once for this player.
func (p *connectedPlayer) FarewellBudgetExceeded(budget time.Duration) {
	if rec, ok := p.MinecraftConn.(interface{ FarewellBudgetExceeded(time.Duration) }); ok {
		rec.FarewellBudgetExceeded(budget)
	}
}

func (p *connectedPlayer) String() string { return p.profile.Name }

func (p *connectedPlayer) SendLegacyForgeHandshakeResetPacket() {
	p.phase().ResetConnectionPhase(p, p)
}

func (p *connectedPlayer) SetPhase(phase phase.ClientConnectionPhase) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.connPhase = phase
}

// may return nil
func (p *connectedPlayer) ModInfo() *modinfo.ModInfo {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.modInfo
}

func (p *connectedPlayer) SetModInfo(info *modinfo.ModInfo) {
	p.mu.Lock()
	p.modInfo = info
	p.mu.Unlock()

	if info != nil {
		p.eventMgr.Fire(&PlayerModInfoEvent{
			player:  p,
			modInfo: *info,
		})
	}
}

func (p *connectedPlayer) setConnectedServer(conn *serverConnection) {
	p.mu.Lock()
	p.connectedServer_ = conn
	if conn != nil {
		// The server left behind is out of the picture now. Keeping it would chain
		// every server of a session together.
		conn.replaces = nil
	}
	p.tryIndex = 0 // reset since we got connected to a server
	if conn == p.connInFlight {
		p.connInFlight = nil
		p.connInFlightStart = time.Time{}
	}
	p.mu.Unlock()
}

func (p *connectedPlayer) setClientSettings(settings *packet.ClientSettings) {
	wrapped := player.NewSettings(settings)
	p.mu.Lock()
	p.settings = wrapped
	p.clientSettingsPacket = settings
	p.mu.Unlock()

	p.eventMgr.Fire(&PlayerSettingsChangedEvent{
		player:   p,
		settings: wrapped,
	})
}

// Settings returns the players client settings.
// If not known already, returns player.DefaultSettings.
func (p *connectedPlayer) Settings() player.Settings {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.settings != nil {
		return p.settings
	}
	return player.DefaultSettings
}

// ClientSettingsPacket returns the last known client settings packet.
// If not known already, returns nil.
func (p *connectedPlayer) ClientSettingsPacket() *packet.ClientSettings {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.clientSettingsPacket
}

func (p *connectedPlayer) config() *config.Config {
	return p.configProvider.config()
}

// switchToConfigState switches the connection of the client into config state.
// It does nothing if the client has already been asked to: the server the player
// was on can be lost before the client has answered.
func (p *connectedPlayer) switchToConfigState() {
	switch h := p.ActiveSessionHandler().(type) {
	case *clientPlaySessionHandler:
		if !h.configStarted.CompareAndSwap(false, true) {
			return
		}
	case *clientConfigSessionHandler:
		return // it has answered already
	}
	p.startConfiguration()
}

// startConfiguration asks the client in play to go back to its configuration. That
// may be done once per clientPlaySessionHandler, see configStarted.
func (p *connectedPlayer) startConfiguration() {
	if p.bundleHandler.InBundleSession() {
		p.bundleHandler.ToggleBundleSession()
		if err := p.BufferPacket(new(packet.BundleDelimiter)); err != nil {
			p.log.Error(err, "error writing bundle delimiter")
		}
	}
	if err := p.BufferPacket(new(cfgpacket.StartUpdate)); err != nil {
		p.log.Error(err, "error writing config packet")
	}

	p.pendingConfigurationSwitch.Store(true)
	p.MinecraftConn.Writer().SetState(state.Config)
	// Make sure we don't send any play packets to the player after update start
	p.MinecraftConn.EnablePlayPacketQueue()

	_ = p.Flush() // Trigger switch finally
}

func (p *connectedPlayer) ClientBrand() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.clientBrand
}

// ClientModList returns the raw minecraft:mod_list payload the client sent
// after login (26.4+), or nil if the client did not send one.
func (p *connectedPlayer) ClientModList() []byte {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.clientModList
}

// setClientModList keeps the raw minecraft:mod_list payload of the client.
func (p *connectedPlayer) setClientModList(modList []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clientModList = modList
}

// setClientBrand sets the client brand of the player.
func (p *connectedPlayer) setClientBrand(brand string) {
	p.mu.Lock()
	p.clientBrand = brand
	p.mu.Unlock()
}

var ErrTransferUnsupportedClientProtocol = errors.New("player version must be 1.20.5 to be able to transfer to another host")

func (p *connectedPlayer) TransferToHost(addr string) error {
	if strings.TrimSpace(addr) == "" {
		return errors.New("empty address")
	}
	if p.Protocol().Lower(version.Minecraft_1_20_5) {
		return fmt.Errorf("%w: but player is on %s", ErrTransferUnsupportedClientProtocol, p.Protocol())
	}

	host, port, err := net.SplitHostPort(addr)
	var portInt int
	if err != nil {
		host = addr
		portInt = 25565
	} else {
		portInt, err = strconv.Atoi(port)
		if err != nil {
			return fmt.Errorf("invalid port %s: %w", port, err)
		}
	}

	targetAddr := netutil.NewAddr(fmt.Sprintf("%s:%d", host, portInt), "tcp")
	f := future.NewChan[error]()
	event.FireParallel(p.eventMgr, newPreTransferEvent(p, targetAddr), func(e *PreTransferEvent) {
		defer f.Complete(nil)
		if e.Allowed() {
			resultedAddr := e.Addr()
			if resultedAddr != nil {
				resultedAddr = targetAddr
			}
			host, port := netutil.HostPort(resultedAddr)
			err = p.WritePacket(&packet.Transfer{
				Host: host,
				Port: int(port),
			})
			if err != nil {
				f.Complete(err)
				return
			}
			p.log.Info("transferring player to host", "host", resultedAddr)
		}
	})
	return f.Get()
}

func (p *connectedPlayer) BackendState() *states.State {
	backend, ok := p.ensureBackendConnection()
	if !ok {
		return nil
	}
	return &backend.State().State
}

func (p *connectedPlayer) BundleHandler() *resourcepack.BundleDelimiterHandler {
	return p.bundleHandler
}

func (p *connectedPlayer) BackendInFlight() proto.PacketWriter {
	if connInFlight := p.connectionInFlight(); connInFlight != nil && connInFlight == p.configuringServer() {
		if mcConn := connInFlight.conn(); mcConn != nil {
			return mcConn
		}
	}
	return nil
}

// Discards any messages still being processed by the chat queue, and creates a fresh state for future packets.
// This should be used on server switches, or whenever the client resets its own 'last seen' state.
func (p *connectedPlayer) discardChatQueue() {
	p.mu.Lock()
	oldChatQueue := p.chatQueue
	p.chatQueue = newChatQueue(p)
	p.mu.Unlock()
	if oldChatQueue != nil {
		oldChatQueue.close()
	}
}

func (p *connectedPlayer) HandshakeIntent() packet.HandshakeIntent {
	return p.handshakeIntent
}

// CurrentServerEntityID returns the entity ID of the player on their current server.
// Returns false if the player is not connected to a server.
func (p *connectedPlayer) CurrentServerEntityID() (int, bool) {
	serverConn := p.connectedServer()
	if serverConn == nil {
		return 0, false
	}
	return serverConn.getEntityID(), true
}

// CheckServerMatch checks if the other player is on the same server.
// This method is used by the sound package to verify emitters are on the same server.
func (p *connectedPlayer) CheckServerMatch(other interface{ CurrentServerEntityID() (int, bool) }) bool {
	// Simple implementation: check both have servers
	thisEntityID, thisOk := p.CurrentServerEntityID()
	otherEntityID, otherOk := other.CurrentServerEntityID()

	if !thisOk || !otherOk {
		return false
	}

	// If we can cast to connectedPlayer, do proper server name check
	if otherPlayer, ok := other.(*connectedPlayer); ok {
		thisServer := p.connectedServer()
		otherServer := otherPlayer.connectedServer()
		return ServerInfoEqual(thisServer.Server().ServerInfo(), otherServer.Server().ServerInfo())
	}

	// Fallback: just check both are connected
	return thisEntityID != 0 && otherEntityID != 0
}
