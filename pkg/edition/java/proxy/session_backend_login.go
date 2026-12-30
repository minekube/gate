package proxy

import (
	"errors"
	"reflect"
	"sync"
	"time"

	"go.minekube.com/gate/pkg/edition/java/internal/velocity"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/chat"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/cookie"

	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/message"
	"go.uber.org/atomic"

	"github.com/go-logr/logr"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/errs"
	"go.minekube.com/gate/pkg/util/netutil"
)

type backendLoginSessionHandler struct {
	*sessionHandlerDeps

	serverConn *serverConnection
	requestCtx *connRequestCxt
	listenDone backendListenDone
	log        logr.Logger

	informationForwarded atomic.Bool
	// finished claims the login phase's terminal transition (success or
	// failure) so the context-cancellation watcher cannot later disconnect a
	// login that has already completed or moved on.
	finished atomic.Bool

	// pendingCompressionThreshold is the threshold the 26.4+ backend announced in
	// SetCompression. Since 26.4 that packet only announces it; the backend's
	// LoginSuccess or ApplyOptions says when to switch compression on.
	pendingCompressionThreshold int
}

var _ netmc.SessionHandler = (*backendLoginSessionHandler)(nil)

func newBackendLoginSessionHandler(
	serverConn *serverConnection,
	requestCtx *connRequestCxt,
	sessionHandlerDeps *sessionHandlerDeps,
) netmc.SessionHandler {
	return &backendLoginSessionHandler{
		pendingCompressionThreshold: -1,
		serverConn:                  serverConn,
		requestCtx:                  requestCtx,
		log:                         serverConn.log.WithName("backendLoginSession"),
		sessionHandlerDeps:          sessionHandlerDeps,
	}
}

func (b *backendLoginSessionHandler) Activated() {
	done := b.listenDone.start()
	if done == nil {
		return // deactivated before this late activation ran
	}
	go func() {
		select {
		case <-done:
		case <-b.requestCtx.Done():
			// We must check again since request context
			// may be canceled before Deactivated() was run.
			select {
			case <-done:
				return
			default:
			}
			if !b.finishLogin() {
				return // login already completed or failed
			}
			b.requestCtx.result(nil, errors.New(
				"context deadline exceeded while logging into backend server"))
			b.serverConn.disconnect()
		}
	}()
}

func (b *backendLoginSessionHandler) Deactivated() {
	b.listenDone.stop()
}

// finishLogin atomically claims the login phase's terminal transition. It
// reports false when another path already claimed it, making late watcher and
// success transitions no-ops against each other.
func (b *backendLoginSessionHandler) finishLogin() bool {
	return b.finished.CompareAndSwap(false, true)
}

// failLogin claims the terminal transition, fails the waiting connection
// request and closes the backend connection. It is a no-op if login already
// finished through another path.
func (b *backendLoginSessionHandler) failLogin(err error) {
	if !b.finishLogin() {
		return
	}
	b.requestCtx.result(nil, err)
	b.serverConn.disconnect()
}

func (b *backendLoginSessionHandler) HandlePacket(pc *proto.PacketContext) {
	if !pc.KnownPacket() {
		return // ignore unknown
	}

	switch p := pc.Packet.(type) {
	case *packet.LoginPluginMessage:
		b.handleLoginPluginMessage(p)
	case *packet.Disconnect:
		b.handleDisconnect(p)
	case *packet.EncryptionRequest:
		b.handleEncryptionRequest()
	case *packet.SetCompression:
		b.handleSetCompression(p)
	case *packet.ApplyOptions:
		b.handleApplyOptions(p)
	case *packet.ServerLoginSuccess:
		b.handleServerLoginSuccess(p)
	case *cookie.CookieStore:
		b.log.Info("can only store cookie in CONFIGURATION or PLAY protocol")
	default:
		b.log.V(1).Info("Received unexpected packet from backend server while logging in",
			"packetType", reflect.TypeOf(p))
	}
}

// ErrServerOnlineMode indicates error in a ConnectionRequest when the backend server is in online mode.
var ErrServerOnlineMode = errors.New("backend server is online mode, but should be offline")

func (b *backendLoginSessionHandler) handleEncryptionRequest() {
	// If we get an encryption request we know that the server is online mode or does not support tunneling!
	// Server should be offline mode.
	b.requestCtx.result(nil, ErrServerOnlineMode)
}

func (b *backendLoginSessionHandler) handleLoginPluginMessage(p *packet.LoginPluginMessage) {
	mc, ok := b.serverConn.ensureConnected()
	if !ok {
		return
	}
	cfg := b.config()
	if cfg.Forwarding.Mode == config.VelocityForwardingMode && p.Channel == velocity.IpForwardingChannel {

		requestedForwardingVersion := velocity.DefaultForwardingVersion
		// Check version
		if len(p.Data) == 1 {
			requestedForwardingVersion = int(p.Data[0])
		}

		forwardingData, err := velocity.CreateForwardingData(
			[]byte(cfg.Forwarding.VelocitySecret),
			netutil.Host(b.serverConn.Player().RemoteAddr()),
			b.serverConn.player, requestedForwardingVersion,
		)
		if err != nil {
			b.log.Error(err, "error creating velocity forwarding data")
			b.serverConn.disconnect()
			return
		}
		if err := mc.WritePacket(&packet.LoginPluginResponse{
			ID:      p.ID,
			Success: true,
			Data:    forwardingData,
		}); err != nil {
			b.failLogin(err)
			return
		}
		b.informationForwarded.Store(true)
		return
	}

	// Modern Forge FML relay: forward fml:loginwrapper messages to the client
	// during initial connection, or replay cached responses during server switch.
	if p.Channel == ForgeLoginWrapperChannel {
		// Initial connection: relay to client (client still in LOGIN state)
		b.serverConn.player.mu.RLock()
		relay := b.serverConn.player.forgeLoginRelay
		replayRelay := b.serverConn.player.forgeReplayRelay
		b.serverConn.player.mu.RUnlock()

		if relay != nil {
			b.log.V(1).Info("relaying FML LoginPluginMessage to client",
				"channel", p.Channel, "backendMsgID", p.ID, "dataLen", len(p.Data))
			if err := relay.relayToClient(mc, p); err != nil {
				b.log.Error(err, "error relaying forge login plugin message to client")
				b.serverConn.disconnect()
			}
			return
		}

		// Server switch: replay cached response
		if replayRelay != nil {
			b.log.V(1).Info("replaying cached FML response to backend",
				"channel", p.Channel, "backendMsgID", p.ID)
			if err := replayRelay.replayResponse(p.ID, mc); err != nil {
				b.log.Error(err, "error replaying forge login response")
				b.serverConn.disconnect()
			}
			return
		}
	}

	// Don't understand, fire event if we have subscribers
	if !b.eventMgr.HasSubscriber(&ServerLoginPluginMessageEvent{}) {
		if err := mc.WritePacket(&packet.LoginPluginResponse{
			ID:      p.ID,
			Success: false,
		}); err != nil {
			b.failLogin(err)
		}
		return
	}

	identifier, err := message.ChannelIdentifierFrom(p.Channel)
	if err != nil {
		b.log.V(1).Error(err, "could not parse channel from LoginPluginResponse")
		return
	}
	e := &ServerLoginPluginMessageEvent{
		id:         identifier,
		contents:   p.Data,
		sequenceID: p.ID,
		serverConn: b.serverConn,
	}
	b.eventMgr.Fire(e)
	if e.Result().Allowed() {
		if err := mc.WritePacket(&packet.LoginPluginResponse{
			ID:      p.ID,
			Success: true,
			Data:    e.Result().Response,
		}); err != nil {
			b.failLogin(err)
		}
		return
	}
	if err := mc.WritePacket(&packet.LoginPluginResponse{
		ID:      p.ID,
		Success: false,
	}); err != nil {
		b.failLogin(err)
	}
}

func (b *backendLoginSessionHandler) handleDisconnect(p *packet.Disconnect) {
	result := disconnectResultForPacket(b.log.V(1), p, b.serverConn.player.Protocol(), b.serverConn.server, true)
	b.requestCtx.result(result, nil)
	b.serverConn.disconnect()
}

func (b *backendLoginSessionHandler) handleSetCompression(setCompression *packet.SetCompression) {
	conn, ok := b.serverConn.ensureConnected()
	if !ok {
		return
	}
	if conn.Protocol().GreaterEqual(version.Minecraft_26_4) {
		// 26.4 only announces the threshold here; LoginSuccess or ApplyOptions says
		// whether and when to switch compression on.
		b.pendingCompressionThreshold = setCompression.Threshold
		return
	}
	if err := conn.SetCompressionThreshold(setCompression.Threshold); err != nil {
		b.requestCtx.result(nil, err)
		b.serverConn.disconnect()
	}
}

// handleApplyOptions answers a 26.4+ backend that asks for connection options,
// which vanilla only does for encryption (an online-mode backend, which Gate
// cannot proxy) and compression.
func (b *backendLoginSessionHandler) handleApplyOptions(applyOptions *packet.ApplyOptions) {
	if packet.IsEncryptionOption(applyOptions.Options) {
		b.requestCtx.result(nil, ErrServerOnlineMode)
		b.serverConn.disconnect()
		return
	}
	conn, ok := b.serverConn.ensureConnected()
	if !ok {
		return
	}
	if err := conn.WritePacket(&packet.OptionsApplied{}); err != nil {
		b.requestCtx.result(nil, err)
		b.serverConn.disconnect()
		return
	}
	if !packet.IsCompressionOption(applyOptions.Options) {
		return
	}
	if b.pendingCompressionThreshold < 0 {
		b.requestCtx.result(nil, errors.New("backend asked for compression without announcing a threshold"))
		b.serverConn.disconnect()
		return
	}
	if err := conn.SetCompressionThreshold(b.pendingCompressionThreshold); err != nil {
		b.requestCtx.result(nil, err)
		b.serverConn.disconnect()
	}
}

var errClientNotReady = errors.New("the last server did not end the configuration of the player in time")

var velocityIpForwardingFailure = &component.Text{
	Content: "Your server did not send a forwarding request to the proxy. Is velocity forwarding set up correctly?",
}

func (b *backendLoginSessionHandler) handleServerLoginSuccess(success *packet.ServerLoginSuccess) {
	if !b.finishLogin() {
		return
	}
	successOptions := success.Options
	if b.config().Forwarding.Mode == config.VelocityForwardingMode && !b.informationForwarded.Load() {
		b.requestCtx.result(disconnectResult(velocityIpForwardingFailure, b.serverConn.server, true), nil)
		b.serverConn.disconnect()
		return
	}

	// Complete Modern Forge login relay if active.
	// This sends the delayed ServerLoginSuccess to the client, transitioning
	// it from LOGIN to PLAY state, and caches the FML exchanges for server switch.
	b.serverConn.player.mu.Lock()
	relay := b.serverConn.player.forgeLoginRelay
	b.serverConn.player.forgeLoginRelay = nil
	b.serverConn.player.forgeReplayRelay = nil
	b.serverConn.player.mu.Unlock()

	if relay != nil {
		b.log.Info("completing Modern Forge login relay, sending LoginSuccess to client")
		if err := relay.complete(); err != nil {
			b.log.Error(err, "error completing forge login relay")
			b.requestCtx.result(nil, err)
			b.serverConn.disconnect()
			return
		}

		// Cache the FML exchanges for future server switches.
		exchanges := relay.exchanges()
		b.serverConn.player.mu.Lock()
		b.serverConn.player.forgeLoginCache = exchanges
		b.serverConn.player.mu.Unlock()

		// Switch client from LOGIN to PLAY state.
		// The decoder's SetState uses atomic pointers, so this does not block
		// even though the client's read loop may be in Decode waiting for data.
		b.serverConn.player.MinecraftConn.SetActiveSessionHandler(state.Play,
			newInitialConnectSessionHandler(b.serverConn.player))

		b.eventMgr.Fire(&PostLoginEvent{player: b.serverConn.player})
	}

	// The player has been logged on to the backend server, but we're not done yet. There could be
	// other problems that could arise before we get a JoinGame packet from the server.

	// Move into the PLAY phase.
	serverMc, ok := b.serverConn.ensureConnected()
	if !ok {
		return
	}

	if serverMc.Protocol().Lower(version.Minecraft_1_20_2) {
		b.serverConn.setBackendStage(backendStagePlay)
		serverMc.SetActiveSessionHandler(state.Play,
			newBackendTransitionSessionHandler(b.serverConn, b.requestCtx, b.proxy))
	} else {
		b.serverConn.setBackendStage(backendStageConfiguration)
		fail := func(err error) {
			b.log.V(1).Error(err, "error transitioning to backend config state")
			b.requestCtx.result(nil, err)
			b.serverConn.disconnect()
		}
		err := serverMc.WritePacket(&packet.LoginAcknowledged{})
		if err != nil {
			fail(err)
			return
		}
		sh, err := newBackendConfigSessionHandler(b.serverConn, b.requestCtx)
		if err != nil {
			fail(err)
			return
		}
		if serverMc.Protocol().GreaterEqual(version.Minecraft_26_4) &&
			packet.IsCompressionOption(successOptions) {
			if b.pendingCompressionThreshold < 0 {
				fail(errors.New("backend asked for compression in LoginSuccess without announcing a threshold"))
				return
			}
			// LoginAcknowledged above was the last uncompressed packet; the backend
			// only answers once it has it, so both directions switch over here.
			if err := serverMc.SetCompressionThreshold(b.pendingCompressionThreshold); err != nil {
				fail(err)
				return
			}
		}
		serverMc.SetActiveSessionHandler(state.Config, sh)
		player := b.serverConn.player
		if pkt := player.ClientSettingsPacket(); pkt != nil {
			err = serverMc.WritePacket(pkt)
			if err != nil {
				fail(err)
				return
			}
		}

		// Nothing of this configuration may reach the client before it is in its
		// configuration as well.
		serverMc.SetAutoReading(false)
		var start func()
		// The client may still belong to the last server, or has to answer to the end of
		// its configuration. It is in play then, so it has to be sent back.
		waits := func(csh *clientConfigSessionHandler) bool {
			var once sync.Once
			if !csh.awaitTurn(b.serverConn, func() {
				once.Do(func() {
					if b.serverConn.active() {
						start()
					}
				})
			}) {
				return false
			}
			// The last server may never end it, and the request may have no deadline.
			// Nothing is read from this server meanwhile, not even that it is gone.
			time.AfterFunc(time.Duration(b.config().ConnectionTimeout), func() {
				once.Do(func() { fail(errClientNotReady) })
			})
			return true
		}
		start = func() {
			switch csh := player.ActiveSessionHandler().(type) {
			case *clientConfigSessionHandler:
				if waits(csh) {
					return
				}
				if err := csh.flushQueuedPluginMessagesTo(b.serverConn); err != nil {
					fail(err)
					return
				}
			case *clientPlaySessionHandler:
				csh.doSwitch().ThenAccept(func(any) {
					// The last server may have ended its configuration just before it was left
					switch now := player.ActiveSessionHandler().(type) {
					case *clientConfigSessionHandler:
						if waits(now) {
							return
						}
					case *clientPlaySessionHandler:
						if now != csh && b.serverConn.active() {
							start()
							return
						}
					}
					serverMc.SetAutoReading(true)
				})
				return
			}
			serverMc.SetAutoReading(true)
		}
		start()
	}
}

func (b *backendLoginSessionHandler) Disconnected() {
	// A backend that accepted the connection and never answered otherwise ends
	// here as a generic, silent disconnect; name it instead.
	b.serverConn.reportStalledBackend(b.log)
	// A dynamic backend behind the translation bridge never answered because the
	// bridge could not reach it: report what the bridge saw (backend, bridge
	// address, stage) instead of the generic closed-connection message.
	if failure := b.serverConn.bridgeDialFailed(); failure != nil {
		b.requestCtx.result(nil, errs.WrapSilent(failure))
		return
	}
	if b.config().Forwarding.Mode == config.LegacyForwardingMode || b.config().Forwarding.Mode == config.BungeeGuardForwardingMode {
		b.requestCtx.result(nil, errs.NewSilentErr(`The connection to the remote server was unexpectedly closed.
This is usually because the remote server does not have BungeeCord IP forwarding correctly enabled.`))
	} else {
		b.requestCtx.result(nil, errs.NewSilentErr("The connection to the remote server was unexpectedly closed."))
	}
}

func disconnectResultForPacket(
	errLog logr.Logger,
	p *packet.Disconnect,
	protocol proto.Protocol,
	server RegisteredServer,
	safe bool,
) *connectionResult {
	var reason *chat.ComponentHolder
	if p != nil && p.Reason != nil {
		reason = p.Reason
	}
	return disconnectResult(reason.AsComponentOrNil(), server, safe)
}
func disconnectResult(reason component.Component, server RegisteredServer, safe bool) *connectionResult {
	return &connectionResult{
		status:        ServerDisconnectedConnectionStatus,
		reason:        reason,
		safe:          safe,
		attemptedConn: server,
	}
}

func (b *backendLoginSessionHandler) config() *config.Config {
	return b.configProvider.config()
}
