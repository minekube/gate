package geyser

import (
	"go.minekube.com/gate/pkg/edition/bedrock/geyser/floodgate"
	javaconfig "go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/proxy"
)

// AllowClientPluginMessage implements proxy.ClientPluginMessageFilter.
//
// A backend Floodgate plugin answers a message on its channels with a kick
// ("Only Floodgate players can send floodgate messages!") if it can't resolve the
// player who sent it. Geyser sends one on its own: floodgate:skin, with the skin
// it uploaded, about a second after spawn. So Gate must not deliver what the
// backend can't resolve. It takes two things to resolve a player:
//
//   - The Floodgate data in the backend handshake, which registers the session.
//     Only servers listed in an enabled backendFloodgate get it (see
//     BackendHandshakeAddr). To any other Floodgate the player is a plain Java
//     player, whatever the forwarding mode and whether they are linked or not.
//   - The UUID it was registered under. Without Velocity forwarding the backend
//     Floodgate sets it itself (SpigotDataHandler spoofs
//     FloodgatePlayer.getCorrectUniqueId when there is no proxy data). With it,
//     Gate's choice counts, and Floodgate can't know Gate's v5 XUID identity (see
//     floodgate.BedrockData.ResolvesProfileUUID).
//
// A server that doesn't get the data must not get the skin. The other channels only
// carry answers of the client, and Floodgate asks nobody it doesn't know. Whoever
// asked is another plugin that waits for the answer.
//
// No skin is lost. A Floodgate that kicks doesn't apply it, and Gate itself puts
// the Bedrock skin from the GeyserMC skin API into the profile
// (Integration.onGameProfile).
func (i *Integration) AllowClientPluginMessage(channel string, player proxy.Player, target proxy.RegisteredServer) bool {
	if i == nil || i.config == nil {
		return true
	}
	if !floodgate.IsClientChannel(channel) {
		return true
	}
	geyserConn, ok := FromContext(player.Context())
	if !ok || geyserConn == nil || geyserConn.BedrockData == nil {
		// A Java player that registers a Floodgate channel is not a session this
		// integration speaks for.
		return true
	}
	registered := i.config.BackendFloodgate.Enabled && i.backendFloodgateAllowed(target)
	if !registered && channel == floodgate.SkinChannel {
		return false
	}
	if i.proxy == nil || i.proxy.Config().Forwarding.Mode != javaconfig.VelocityForwardingMode {
		return true
	}
	if i.config.BackendFloodgate.Enabled && !registered {
		return true
	}
	// With backendFloodgate disabled Gate never promotes the profile, so the
	// forwarded UUID is Gate's XUID-derived identity for every backend and no
	// backend Floodgate can resolve it: the allowlist does not apply, and even
	// answers are withheld.
	return geyserConn.BedrockData.ResolvesProfileUUID(player.GameProfile().ID)
}
