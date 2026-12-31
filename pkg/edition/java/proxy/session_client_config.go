package proxy

import (
	"bytes"
	"context"
	"fmt"
	"sync"

	"github.com/gammazero/deque"
	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/cookie"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/plugin"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proxy/bungeecord"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/internal/future"
	connectiontelemetry "go.minekube.com/gate/pkg/telemetry/connection"
	"go.uber.org/atomic"
)

type clientConfigSessionHandler struct {
	player *connectedPlayer
	log    logr.Logger

	finishedUpdate atomic.Bool

	mu struct {
		sync.Mutex
		pluginMessages           deque.Deque[*plugin.Message]
		pluginMessagesBytes      int
		pluginMessagesOverflowed bool
		brandChannel             string
		brandForwardedServer     *serverConnection
		modListForwardedServer   *serverConnection
		readyServer              *serverConnection
		// configSwitchDone completes when the client has finished the current
		// configuration cycle.
		configSwitchDone *future.Future[any]
		// finishSent says that the client was told about the end of the current
		// configuration cycle. It is in play from then on, and still has to say so.
		finishSent bool
		// packsAskedBy are the servers whose question for the known packs the client
		// has not answered yet, in the order of its answers.
		packsAskedBy []*serverConnection
		// knownPacks holds the client's ServerboundKnownPacks reply when it
		// arrives before the backend config connection can take it. Dropping
		// that packet stalls the backend's CONFIGURATION stream forever (no
		// retry, no timeout), so it is queued like config plugin messages and
		// replayed by flushQueuedPluginMessagesTo.
		knownPacks *config.KnownPacks
	}

	nopSessionHandler
}

func newClientConfigSessionHandler(
	player *connectedPlayer,
) *clientConfigSessionHandler {
	h := &clientConfigSessionHandler{
		player: player,
		log:    player.log.WithName("clientConfigSessionHandler"),
	}
	h.mu.configSwitchDone = future.New[any]()
	return h
}

// nextCycle starts a new client configuration cycle; the same handler is
// reused across 1.20.2+ server switches, so per-cycle state must reset. It has to
// before the handler is active again: whoever finds it active would take the end
// of the last cycle for the end of this one.
func (h *clientConfigSessionHandler) nextCycle() {
	h.finishedUpdate.Store(false)
	h.mu.Lock()
	h.mu.readyServer = nil
	// With the completed one of the last cycle the next server would be told that
	// the client has finished before it has. Answers of the client that are still
	// on their way, such as to a keep alive, would then reach that server too late.
	h.mu.configSwitchDone = future.New[any]()
	h.mu.finishSent = false
	h.mu.Unlock()
}

// awaitTurn reports whether next has to wait before it may configure the client,
// and calls f when that is over: the client has answered to the end of the current
// configuration, or the server that would have ended it is lost.
func (h *clientConfigSessionHandler) awaitTurn(next *serverConnection, f func()) bool {
	h.mu.Lock()
	done, wait := h.mu.configSwitchDone, h.mu.finishSent || h.player.configuringServer() != next
	h.mu.Unlock()
	if wait {
		done.ThenAccept(func(any) { f() })
	}
	return wait
}

// serverLost hands the client to the server that waits for its turn, if any. A
// client that was told about the end still has to answer first.
func (h *clientConfigSessionHandler) serverLost() {
	h.mu.Lock()
	if h.mu.finishSent {
		h.mu.Unlock()
		return
	}
	done := h.mu.configSwitchDone
	h.mu.configSwitchDone = future.New[any]() // for the end by the next server
	h.mu.Unlock()
	done.Complete(nil)
}

// switchDone returns the future that completes when the client has finished the
// current configuration cycle.
func (h *clientConfigSessionHandler) switchDone() *future.Future[any] {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mu.configSwitchDone
}

// Disconnected is called when the player disconnects.
func (h *clientConfigSessionHandler) Disconnected() {
	// CONFIG still belongs to the initial login lifecycle. A backend reject or
	// timeout here is terminal only when the player is actually disconnected;
	// connection-request fallback remains free to continue beforehand.
	observeConfigDisconnect(h.player.Context())
	h.player.teardown()
}

func observeConfigDisconnect(ctx context.Context) {
	if observation, ok := connectiontelemetry.FromContext(ctx); ok {
		observation.Observe(ctx, connectiontelemetry.Closed, connectiontelemetry.Failed)
	}
}

func (h *clientConfigSessionHandler) HandlePacket(pc *proto.PacketContext) {
	if !pc.KnownPacket() {
		h.forwardConfigPacketToBackend(pc)
		return
	}
	switch p := pc.Packet.(type) {
	case *packet.KeepAlive:
		forwardKeepAlive(p, h.player)
	case *packet.ClientSettings:
		h.player.setClientSettings(p)
	case *packet.ResourcePackResponse:
		if !handleResourcePackResponse(p, h.player.resourcePackHandler, h.log) {
			h.forwardConfigPacketToBackend(pc)
		}
		if s := h.player.connectionInFlight(); s != nil {
			s.joinBudget.Load().settlePacks(h.player.resourcePackHandler)
		}
	case *config.CodeOfConductAcceptPacket:
		// Taken before the answer is sent, as the backend may be lost and the next one ask by then
		s := h.player.connectionInFlight()
		h.forwardConfigPacketToBackend(pc)
		if s != nil {
			s.joinBudget.Load().codeOfConductAccepted()
		}
	case *config.FinishedUpdate:
		if !h.finishedUpdate.CompareAndSwap(false, true) {
			h.log.V(1).Info("ignoring duplicate config finished update")
			return
		}
		// The play handler may start the next cycle
		done := h.switchDone()
		play := newClientPlaySessionHandler(h.player)
		play.configHandler = h
		h.player.SetActiveSessionHandler(state.Play, play)
		done.Complete(nil)
	case *plugin.Message:
		h.handlePluginMessage(p)
	case *packet.PingIdentify:
		if s := h.player.configuringServer(); s != nil {
			smc, ok := s.ensureConnected()
			if ok {
				_ = smc.WritePacket(p)
			}
		}
	case *config.KnownPacks:
		h.handleKnownPacks(p, pc)
	case *cookie.CookieResponse:
		h.handleCookieResponse(p)
	default:
		h.forwardConfigPacketToBackend(pc)
	}
}

// forwardConfigPacketToBackend writes a configuration-phase packet the proxy does
// not handle itself to the backend connection the player is configuring.
//
// It must target the in-flight connection: during the initial join no server is
// connected yet, so forwardToServer - which requires a completed play connection -
// silently drops the packet. That parks the backend's configuration task chain
// indefinitely (observed with the client's Accept Code Of Conduct never reaching
// Paper, whose ServerCodeOfConductConfigurationTask then never completes).
func (h *clientConfigSessionHandler) forwardConfigPacketToBackend(pc *proto.PacketContext) {
	serverConn := h.player.configuringServer()
	if serverConn == nil {
		return
	}
	smc, ok := serverConn.ensureConnected()
	if !ok {
		return
	}
	if pc.KnownPacket() {
		if err := smc.WritePacket(pc.Packet); err != nil {
			h.log.V(1).Error(err, "error forwarding config packet to backend server")
		}
		return
	}
	if err := smc.Write(pc.Payload); err != nil {
		h.log.V(1).Error(err, "error forwarding unknown config packet to backend server")
	}
}

// handleBackendFinishUpdate handles the backend finishing the config stage.
func (h *clientConfigSessionHandler) handleBackendFinishUpdate(serverConn *serverConnection, p *config.FinishedUpdate) *future.Future[any] {
	_, ok := serverConn.ensureConnected()
	if !ok {
		return nil
	}
	brand := serverConn.player.ClientBrand()
	if brand != "" {
		h.writeBrandPacketTo(serverConn, brand)
	}
	h.writeModListPacketTo(serverConn)

	// Taken before the client is asked, as its answer may start the next cycle
	h.mu.Lock()
	if s := h.player.configuringServer(); s != nil && s != serverConn {
		h.mu.Unlock()
		return nil // lost meanwhile, the client may belong to the next server
	}
	done := h.mu.configSwitchDone
	h.mu.finishSent = true
	h.mu.Unlock()
	if err := h.player.WritePacket(p); err != nil {
		return nil
	}
	h.player.SetOutboundState(state.Play)

	return done
}

func handleResourcePackResponse(p *packet.ResourcePackResponse, handler resourcepack.Handler, log logr.Logger) bool {
	handled, err := handler.OnResourcePackResponse(
		resourcepack.BundleForResponse(p))
	if err != nil {
		log.V(1).Error(err, "Error handling resource pack response")
		return true
	}
	return handled
}

func (h *clientConfigSessionHandler) handlePluginMessage(p *plugin.Message) {
	if plugin.McBrand(p) {
		brand := plugin.ReadBrandMessage(p.Data)
		h.player.setClientBrand(brand)
		readyServer := h.setBrandChannel(p.Channel)
		h.event().FireParallel(&PlayerClientBrandEvent{
			player: h.player,
			brand:  brand,
		})
		// Client sends `minecraft:brand` packet immediately after Login,
		// but at this time the backend server may not be ready
		if readyServer != nil {
			h.writeBrandPacketTo(readyServer, brand)
		}
		return
	} else if plugin.IsModList(p) {
		// 26.4+ clients send minecraft:mod_list once per session, right after the
		// brand. Keep it and hand it to the backend once it can take it.
		h.player.setClientModList(append([]byte(nil), p.Data...))
		if readyServer := h.readyServer(); readyServer != nil {
			h.writeModListPacketTo(readyServer)
		}
		return
	} else if bungeecord.IsBungeeCordMessage(p) {
		return
	} else if serverConn := h.player.configuringServer(); h.enqueuePluginMessage(serverConn, p) {
		return
	} else {
		if serverConn == nil {
			return
		}
		id, ok := h.player.proxy.ChannelRegistrar().FromID(p.Channel)
		if !ok {
			smc, ok := serverConn.ensureConnected()
			if ok {
				_ = smc.WritePacket(p)
			}
			return
		}

		// Handling this stuff async means that we should probably pause
		// the connection while we toss this off into another pool
		h.player.SetAutoReading(false)
		event.FireParallel(h.event(), &PluginMessageEvent{
			source:     serverConn,
			target:     h.player,
			identifier: id,
			data:       p.Data,
		}, func(pme *PluginMessageEvent) {
			if pme.Allowed() && serverConn.active() {
				smc, ok := serverConn.ensureConnected()
				if ok {
					_ = smc.WritePacket(&plugin.Message{
						Channel: p.Channel,
						Data:    pme.data,
					})
				}
			}
			if h.player.configuringServer() == serverConn {
				h.player.SetAutoReading(true)
			}
		})
	}
}

// readyServer returns the backend connection that is ready for direct config
// plugin messages, if any.
func (h *clientConfigSessionHandler) readyServer() *serverConnection {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mu.readyServer
}

// writeModListPacketTo replays the client's minecraft:mod_list payload to a
// backend, once per backend connection.
func (h *clientConfigSessionHandler) writeModListPacketTo(serverConn *serverConnection) {
	if serverConn == nil {
		return
	}
	modList := h.player.ClientModList()
	if modList == nil {
		return
	}
	h.mu.Lock()
	if h.mu.modListForwardedServer == serverConn {
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()

	smc, ok := serverConn.ensureConnected()
	if !ok {
		return
	}
	if err := smc.WritePacket(&plugin.Message{
		Channel: plugin.ModListChannel,
		Data:    modList,
	}); err != nil {
		return
	}

	h.mu.Lock()
	h.mu.modListForwardedServer = serverConn
	h.mu.Unlock()
}

func (h *clientConfigSessionHandler) setBrandChannel(channel string) *serverConnection {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.mu.brandChannel = channel
	return h.mu.readyServer
}

func (h *clientConfigSessionHandler) brandPacket(brand string) *plugin.Message {
	h.mu.Lock()
	channel := h.mu.brandChannel
	h.mu.Unlock()
	if channel == "" {
		return nil
	}
	buf := new(bytes.Buffer)
	_ = util.WriteString(buf, brand)
	return &plugin.Message{
		Channel: channel,
		Data:    buf.Bytes(),
	}
}

func (h *clientConfigSessionHandler) writeBrandPacketTo(serverConn *serverConnection, brand string) {
	h.mu.Lock()
	if h.mu.brandForwardedServer == serverConn {
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()

	brandPacket := h.brandPacket(brand)
	if brandPacket == nil {
		return
	}
	smc, ok := serverConn.ensureConnected()
	if !ok {
		return
	}
	if err := smc.WritePacket(brandPacket); err != nil {
		return
	}

	h.mu.Lock()
	h.mu.brandForwardedServer = serverConn
	h.mu.Unlock()
}

// enqueuePluginMessage returns true when the message was handled by the queue
// path, including overflow rejection. It returns false only once the backend is
// ready for direct config plugin messages.
func (h *clientConfigSessionHandler) enqueuePluginMessage(target *serverConnection, msg *plugin.Message) bool {
	h.mu.Lock()
	if target != nil && h.mu.readyServer == target {
		h.mu.Unlock()
		return false
	}
	if h.mu.pluginMessagesOverflowed {
		h.mu.Unlock()
		return true
	}
	newBytes := h.mu.pluginMessagesBytes + len(msg.Data)
	newCount := h.mu.pluginMessages.Len() + 1
	if newBytes > maxQueuedLoginPluginMessageBytes || newCount > maxQueuedLoginPluginMessages {
		h.mu.pluginMessagesOverflowed = true
		h.mu.pluginMessages.Clear()
		h.mu.pluginMessagesBytes = 0
		h.mu.Unlock()
		h.log.Info("disconnecting player: pre-backend config plugin message queue exceeded its limits",
			"messages", newCount, "bytes", newBytes)
		h.player.Disconnect(&component.Text{
			Content: "Too many plugin messages were sent before joining a server",
		})
		return true
	}
	h.mu.pluginMessages.PushBack(&plugin.Message{
		Channel: msg.Channel,
		Data:    append([]byte(nil), msg.Data...),
	})
	h.mu.pluginMessagesBytes = newBytes
	h.mu.Unlock()
	return true
}

func (h *clientConfigSessionHandler) flushQueuedPluginMessagesTo(serverConn *serverConnection) error {
	if serverConn == nil || !serverConn.owned() {
		return netmc.ErrClosedConn
	}
	smc, ok := serverConn.ensureConnected()
	if !ok {
		return netmc.ErrClosedConn
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.mu.readyServer == serverConn {
		return nil
	}

	h.mu.pluginMessagesBytes = 0
	n := h.mu.pluginMessages.Len()
	msgs := make([]*plugin.Message, 0, n)
	for h.mu.pluginMessages.Len() != 0 {
		msgs = append(msgs, h.mu.pluginMessages.PopFront())
	}
	for _, pm := range msgs {
		if err := smc.BufferPacket(pm); err != nil {
			return fmt.Errorf("error buffering queued config plugin message %q: %w", pm.Channel, err)
		}
	}
	// Replay the client's KnownPacks reply that arrived before the backend was
	// ready. Without it the backend never sends its registry data and the
	// CONFIGURATION phase stalls silently until the client times out.
	if kp := h.mu.knownPacks; kp != nil {
		h.mu.knownPacks = nil
		if err := smc.BufferPacket(kp); err != nil {
			return fmt.Errorf("error buffering queued config KnownPacks reply: %w", err)
		}
		n++
	}
	if n != 0 {
		if err := smc.Flush(); err != nil {
			return err
		}
	}
	h.mu.readyServer = serverConn
	return nil
}

// packsAsked remembers that serverConn asks the client for its known packs.
func (h *clientConfigSessionHandler) packsAsked(serverConn *serverConnection) {
	h.mu.Lock()
	h.mu.packsAskedBy = append(h.mu.packsAskedBy, serverConn)
	h.mu.Unlock()
}

// packsAnswered returns the server the next known packs of the client are for.
func (h *clientConfigSessionHandler) packsAnswered() (asker *serverConnection) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.mu.packsAskedBy) != 0 {
		asker, h.mu.packsAskedBy = h.mu.packsAskedBy[0], h.mu.packsAskedBy[1:]
	}
	return asker
}

func (h *clientConfigSessionHandler) handleKnownPacks(p *config.KnownPacks, pc *proto.PacketContext) {
	if asker := h.packsAnswered(); asker != nil {
		// Never for another server: one that is lost meanwhile needs no answer, and
		// the next one ends the connection for an answer it did not ask for.
		if smc, ok := asker.ensureConnected(); ok {
			_ = smc.WritePacket(p)
		}
		return
	}
	serverConn := h.player.configuringServer()
	if serverConn == nil {
		h.queueKnownPacks(p)
		return
	}
	smc, ok := serverConn.ensureConnected()
	wrote := false
	if ok {
		wrote = smc.WritePacket(p) == nil
	}
	if !wrote {
		// The backend config connection exists but is not usable yet. Keep the
		// reply: it is the packet that releases the backend's registry data,
		// and losing it stalls CONFIGURATION silently and indefinitely.
		h.queueKnownPacks(p)
	}
}

// queueKnownPacks remembers the client's KnownPacks reply until the backend
// config connection can take it.
func (h *clientConfigSessionHandler) queueKnownPacks(p *config.KnownPacks) {
	h.mu.Lock()
	h.mu.knownPacks = p
	h.mu.Unlock()
}

func (h *clientConfigSessionHandler) event() event.Manager {
	return h.player.proxy.Event()
}

func (h *clientConfigSessionHandler) handleCookieResponse(p *cookie.CookieResponse) {
	e := newCookieReceiveEvent(h.player, p.Key, p.Payload)
	h.event().Fire(e)
	if !e.Allowed() {
		return
	}
	smc, ok := h.player.configuringServer().ensureConnected()
	if !ok {
		return
	}
	forwardCookieReceive(e, smc)
}

func forwardCookieReceive(e *CookieReceiveEvent, conn netmc.MinecraftConn) {
	key := e.Key()
	if key == nil {
		key = e.OriginalKey()
	}
	payload := e.Payload()
	if payload == nil {
		payload = e.OriginalPayload()
	}
	_ = conn.WritePacket(&cookie.CookieResponse{
		Key:     key,
		Payload: payload,
	})
}
