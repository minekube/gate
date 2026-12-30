package proxy

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/internal/tablist"
	"go.minekube.com/gate/pkg/util/uuid"
)

// Every server may only be told that the configuration has ended once the client
// has said so, not only the first one of a player. The answers of the client to
// the keep alives of the configuration are still on their way until then. A Paper
// server forgets those keep alives when its configuration ends, and kicks the
// player with "disconnect.timeout" for an answer it no longer expects.
func TestEveryConfigurationEndsAfterTheClientFinished(t *testing.T) {
	p := newDuplicateLoginTestProxy()
	clientConn := &chunk4CountingConn{duplicateLoginTestConn: newDuplicateLoginTestConn(state.Config)}
	player := newDuplicateLoginTestPlayer(p, clientConn, "Cycles", uuid.New())
	player.resourcePackHandler = resourcepack.NewHandler(player, p.event)
	player.tabList = tablist.New(player)
	// One handler for all configurations of a player, as in the login
	configHandler := newClientConfigSessionHandler(player)

	for _, name := range []string{"first", "second", "third"} {
		clientConn.SetActiveSessionHandler(state.Config, configHandler)
		configHandler.nextCycle()

		var received []proto.Packet
		backendConn := &answeringBackendConn{
			chunk4FakeBackendConn: &chunk4FakeBackendConn{testMinecraftConn: &testMinecraftConn{}},
			answer:                func(p proto.Packet) { received = append(received, p) },
		}
		serverConn := newServerConnection(newRegisteredServer(NewServerInfo(name, chunk4Addr(25565))), nil, player)
		serverConn.connection = backendConn
		player.setInFlightConnection(serverConn)
		handler, err := newBackendConfigSessionHandler(serverConn, &connRequestCxt{
			Context:  context.Background(),
			response: make(chan *connResponse, 1),
		})
		require.NoError(t, err)
		backendConn.SetActiveSessionHandler(state.Config, handler)

		handler.HandlePacket(&proto.PacketContext{Packet: &packet.KeepAlive{RandomID: 7}, Payload: []byte{1}})
		handler.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})
		require.Empty(t, received, "the %s server was answered before the client", name)

		configHandler.HandlePacket(&proto.PacketContext{Packet: &packet.KeepAlive{RandomID: 7}})
		configHandler.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})
		require.Equal(t, []proto.Packet{&packet.KeepAlive{RandomID: 7}, &config.FinishedUpdate{}}, received,
			"answers to the %s server", name)
	}
}
