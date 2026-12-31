package proxy

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/cookie"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/crypto"
	"go.minekube.com/gate/pkg/edition/java/proxy/phase"
	"go.minekube.com/gate/pkg/gate/proto"
	connectiontelemetry "go.minekube.com/gate/pkg/telemetry/connection"
	"go.minekube.com/gate/pkg/util/uuid"
)

type authSessionHandler struct {
	*sessionHandlerDeps

	log          logr.Logger
	inbound      *loginInboundConn
	profile      *profile.GameProfile
	onlineMode   bool
	serverIDHash string
	// authenticated is copied to connectedPlayer.authenticated.
	authenticated bool

	loginState *atomic.Pointer[authLoginState] // 1.20.2+

	// pendingCompressionThreshold is the threshold announced to a 26.4+ client.
	// Since 26.4 SetCompression only announces it; compression is switched on
	// when the client acknowledges the LoginSuccess that carries the option.
	pendingCompressionThreshold int

	connectedPlayer atomic.Pointer[connectedPlayer]
	disconnectOnce  sync.Once
}

type authLoginState int

var (
	startAuthLoginState        authLoginState = 0
	successSentAuthLoginState  authLoginState = 1
	acknowledgedAuthLoginState authLoginState = 2
)

type playerRegistrar interface {
	canRegisterConnection(player *connectedPlayer) bool
	registerConnection(player *connectedPlayer) bool
	unregisterConnection(player *connectedPlayer) bool
}

func newAuthSessionHandler(
	inbound *loginInboundConn,
	profile *profile.GameProfile,
	onlineMode bool,
	serverIDHash string,
	sessionHandlerDeps *sessionHandlerDeps,
) *authSessionHandler {
	var defaultState atomic.Pointer[authLoginState]
	defaultState.Store(&startAuthLoginState)
	return &authSessionHandler{
		loginState:                  &defaultState,
		pendingCompressionThreshold: -1,
		sessionHandlerDeps:          sessionHandlerDeps,
		log:                         logr.FromContextOrDiscard(inbound.Context()).WithName("authSession"),
		inbound:                     inbound,
		profile:                     profile,
		onlineMode:                  onlineMode,
		serverIDHash:                serverIDHash,
	}
}

func (a *authSessionHandler) Disconnected() {
	a.disconnectOnce.Do(func() {
		defer a.inbound.cleanup()
		observeAuthDisconnect(a.inbound.Context())
		if player := a.connectedPlayer.Load(); player != nil {
			player.teardown()
		}
	})
}

func observeAuthDisconnect(ctx context.Context) {
	if observation, ok := connectiontelemetry.FromContext(ctx); ok {
		// Until PLAY takes over, any client-side auth disconnect/reject is a
		// failed login. Session terminal de-duplication preserves a timeout if
		// the reader already recorded that more specific outcome.
		observation.Observe(ctx, connectiontelemetry.Closed, connectiontelemetry.Failed)
	}
}

func (a *authSessionHandler) Activated() {
	// Some connection types may need to alter the game profile.
	gameProfile := *a.inbound.delegate.Type().AddGameProfileTokensIfRequired(
		a.profile, a.config().Forwarding.Mode)
	profileRequest := NewGameProfileRequestEvent(a.inbound, gameProfile, a.onlineMode)
	a.eventMgr.Fire(profileRequest)
	conn := a.inbound.delegate.MinecraftConn
	if netmc.Closed(conn) {
		return // Player disconnected after authentication
	}
	gameProfile = profileRequest.GameProfile()

	// Initiate a regular connection and move over to it.
	player := newConnectedPlayer(
		conn,
		&gameProfile,
		a.inbound.VirtualHost(),
		a.inbound.HandshakeIntent(),
		a.onlineMode,
		a.inbound.IdentifiedKey(),
		a.sessionHandlerDeps,
	)
	player.authenticated = a.authenticated
	a.connectedPlayer.Store(player)
	if !a.registrar.canRegisterConnection(player) {
		a.refuseRegistration(player)
		return
	}

	a.log.Info("player has connected, completing login", "player", player, "id", player.ID())

	// Setup permissions
	permSetup := &PermissionsSetupEvent{
		subject:     player,
		defaultFunc: player.permFunc,
	}
	a.eventMgr.Fire(permSetup)
	// Set the player's permission function
	player.permFunc = permSetup.Func()

	if player.Active() {
		a.startLoginCompletion(player)
	}
}

// refuseRegistration disconnects a player whose registration was refused.
func (a *authSessionHandler) refuseRegistration(player *connectedPlayer) {
	if a.proxy != nil && a.proxy.nameReservedByOnlinePlayer(player) {
		player.Disconnect(offlineModeUsernameBlacklistReason(a.config()))
		return
	}
	player.Disconnect(alreadyConnected)
}

func (a *authSessionHandler) startLoginCompletion(player *connectedPlayer) {
	cfg := a.config()

	// Send compression threshold
	threshold := cfg.Compression.Threshold
	if threshold >= 0 && player.Protocol().GreaterEqual(version.Minecraft_1_8) {
		err := player.WritePacket(&packet.SetCompression{Threshold: threshold})
		if err != nil {
			_ = player.Close()
			return
		}
		if player.Protocol().GreaterEqual(version.Minecraft_26_4) {
			// 26.4 only announces the threshold here; LoginSuccess says whether to
			// switch it on, and the switch happens around LoginAcknowledged.
			a.pendingCompressionThreshold = threshold
		} else if err = player.SetCompressionThreshold(threshold); err != nil {
			a.log.Error(err, "Error setting compression threshold")
			_ = a.inbound.disconnect(internalServerConnectionError)
			return
		}
	}

	// Send login success
	playerID := player.ID()
	if cfg.Forwarding.Mode == config.NoneForwardingMode {
		playerID = uuid.OfflinePlayerUUID(player.Username())
	}

	if playerKey := player.IdentifiedKey(); playerKey != nil {
		if playerKey.SignatureHolder() == uuid.Nil {
			// Failsafe
			if !crypto.SetHolder(playerKey, playerID) {
				if a.onlineMode {
					_ = a.inbound.disconnect(&component.Translation{
						Key: "multiplayer.disconnect.invalid_public_key",
					})
					return
				}
				a.log.Info("key for player could not be verified", "player", player.Username())
			}
		} else {
			if playerKey.SignatureHolder() != playerID {
				a.log.Info("uuid for player mismatches, "+
					"chat/commands signatures will not work correctly for this player",
					"player", player.Username())
			}
		}
	}

	a.completeLoginProtocolPhaseAndInitialize(player)
}

func (a *authSessionHandler) completeLoginProtocolPhaseAndInitialize(player *connectedPlayer) {
	loginEvent := &LoginEvent{player: player, serverIDHash: a.serverIDHash}
	// should fire event in sync to retain unlocked decoder to update state
	a.eventMgr.Fire(loginEvent)
	if !player.Active() {
		a.eventMgr.Fire(&DisconnectEvent{
			player:      player,
			loginStatus: CanceledByUserBeforeCompleteLoginStatus,
		})
		return
	}

	if !loginEvent.Allowed() {
		player.Disconnect(loginEvent.Reason())
		return
	}

	// Re-check right before registration: a concurrent disconnect while event
	// callbacks ran must not leave an already-closed session registered.
	if !player.Active() {
		a.eventMgr.Fire(&DisconnectEvent{
			player:      player,
			loginStatus: CanceledByUserBeforeCompleteLoginStatus,
		})
		return
	}

	if !a.registrar.registerConnection(player) {
		a.refuseRegistration(player)
		return
	}

	loginSuccess := &packet.ServerLoginSuccess{
		UUID:       player.ID(),
		Username:   player.Username(),
		Properties: player.GameProfile().Properties,
	}
	if a.inbound.Protocol().GreaterEqual(version.Minecraft_26_2) {
		loginSuccess.SessionID = a.proxy.sessionID()
	}
	if a.pendingCompressionThreshold >= 0 {
		loginSuccess.Options = packet.ConnectionOptionsCompression
	}

	// For Modern Forge clients on pre-1.20.2, delay sending LoginSuccess so the
	// client remains in the LOGIN state during the backend FML handshake relay.
	// The relay will send LoginSuccess after the FML negotiation completes.
	//
	// We run connectToInitialServer in a goroutine so the client's read loop can
	// process LoginPluginResponse packets for the FML relay. The decoder's SetState
	// uses atomic pointer swaps, so switching the client to PLAY from the backend
	// goroutine (in handleServerLoginSuccess) does not block on the decoder mutex.
	if a.inbound.Protocol().Lower(version.Minecraft_1_20_2) && player.Type() == phase.ModernForge {
		a.log.Info("delaying LoginSuccess for Modern Forge FML handshake relay")
		relay := newModernForgeLoginRelay(a.inbound, player, loginSuccess)
		player.mu.Lock()
		player.forgeLoginRelay = relay
		player.mu.Unlock()

		a.inbound.clearOnAllMessagesHandled()
		a.loginState.Store(&acknowledgedAuthLoginState)

		// Connect in a goroutine so the client's read loop can process
		// LoginPluginResponse packets for the FML relay.
		go a.connectToInitialServer(player)
		return
	}

	if player.WritePacket(loginSuccess) != nil {
		return
	}

	a.loginState.Store(&successSentAuthLoginState)

	if a.inbound.Protocol().Lower(version.Minecraft_1_20_2) {
		a.loginState.Store(&acknowledgedAuthLoginState)
		player.MinecraftConn.SetActiveSessionHandler(state.Play,
			newInitialConnectSessionHandler(player))

		a.eventMgr.Fire(&PostLoginEvent{player: player})
		if player.Type() == phase.LegacyForge || player.Type() == phase.Undetermined17 {
			// Legacy FML negotiation happens in PLAY before the backend sends
			// JoinGame. Keep the client read loop free to forward its replies
			// through initialConnectSessionHandler while the request waits.
			// Forge 1.7 has no handshake token and starts as Undetermined17.
			go a.connectToInitialServer(player)
			return
		}
		a.connectToInitialServer(player)
	}
}

// connectToInitialServer connects the player to the initial server as per the player's information.
// If the player is active and not already connected to a server, the connection is initiated.
// If no initial server is found, the player is disconnected.
// This function is primarily used during the player login process.
func (a *authSessionHandler) connectToInitialServer(player *connectedPlayer) {
	initialFromConfig := player.nextServerToTry(nil)
	chooseServer := &PlayerChooseInitialServerEvent{
		player:        player,
		initialServer: initialFromConfig,
	}
	a.eventMgr.Fire(chooseServer)
	if !player.Active() || // player was disconnected
		player.CurrentServer() != nil { // player was already connected to a server
		return
	}
	if chooseServer.InitialServer() == nil {
		player.Disconnect(noAvailableServers) // Will call Disconnected() in InitialConnectSessionHandler
		return
	}
	ctx, cancel := withConnectionTimeout(player.Context(), a.config())
	defer cancel()
	player.createInitialConnectionRequest(chooseServer.InitialServer()).ConnectWithIndication(ctx)
}

func (a *authSessionHandler) Deactivated() {}

func (a *authSessionHandler) HandlePacket(pc *proto.PacketContext) {
	player := a.connectedPlayer.Load()
	switch t := pc.Packet.(type) {
	case *packet.LoginAcknowledged:
		a.handleLoginAcknowledged(player)
	case *packet.LoginPluginResponse:
		a.handleLoginPluginResponse(t)
	case *cookie.CookieResponse:
		a.handleCookieResponse(player, t)
	default:
		playerName := "<none>"
		if player != nil {
			playerName = player.String()
		}
		a.log.Info("unexpected packet during auth session",
			"packet", pc.Packet,
			"packet_id", pc.PacketID,
			"player", playerName,
		)
		_ = a.inbound.delegate.Close()
	}
}

func (a *authSessionHandler) handleLoginPluginResponse(p *packet.LoginPluginResponse) {
	if err := a.inbound.handleLoginPluginResponse(p); err != nil {
		a.log.Error(err, "error handling login plugin response during forge relay")
	}
}

func (a *authSessionHandler) config() *config.Config {
	return a.configProvider.config()
}

func (a *authSessionHandler) handleLoginAcknowledged(player *connectedPlayer) bool {
	if *a.loginState.Load() != successSentAuthLoginState || player == nil {
		_ = a.inbound.disconnect(&component.Translation{
			Key: "multiplayer.disconnect.invalid_player_data",
		})
	} else {
		a.loginState.Store(&acknowledgedAuthLoginState)
		if a.pendingCompressionThreshold >= 0 {
			// LoginAcknowledged was the last uncompressed packet in both directions;
			// the client switches compression on for everything after it.
			if err := player.MinecraftConn.SetCompressionThreshold(a.pendingCompressionThreshold); err != nil {
				a.log.Error(err, "Error setting compression threshold")
				_ = a.inbound.disconnect(internalServerConnectionError)
				return false
			}
			a.pendingCompressionThreshold = -1
		}
		player.MinecraftConn.SetActiveSessionHandler(state.Config,
			newClientConfigSessionHandler(player))

		event.FireParallel(a.eventMgr, &PostLoginEvent{player: player}, func(postLoginEvent *PostLoginEvent) {
			if !player.Active() {
				return
			}
			a.connectToInitialServer(player)
		})
	}
	return true
}

func (a *authSessionHandler) handleCookieResponse(player *connectedPlayer, p *cookie.CookieResponse) {
	if player == nil {
		return
	}
	e := newCookieReceiveEvent(player, p.Key, p.Payload)
	a.eventMgr.Fire(e)
	if e.Allowed() {
		// The received cookie must have been requested by a proxy plugin in login phase,
		// because if a backend server requests a cookie in login phase, the client is already
		// in config phase. Therefore, the only way, we receive a CookieResponsePacket from a
		// client in login phase is when a proxy plugin requested a cookie in login phase.
		a.log.Info("a cookie was requested by a proxy plugin in login phase but the response wasn't handled")
	}
}
