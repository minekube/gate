package proxy

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/internal/tablist"
	"go.minekube.com/gate/pkg/util/uuid"
)

// answeringBackendConn is a backend that answers the moment a packet reaches it.
type answeringBackendConn struct {
	*chunk4FakeBackendConn
	buffered []proto.Packet
	answer   func(proto.Packet)
	switched bool // back to the handler of the play state
}

func (c *answeringBackendConn) SwitchSessionHandler(s *state.Registry) bool {
	c.switched = s == state.Play
	return true
}

func (c *answeringBackendConn) BufferPacket(p proto.Packet) error {
	c.buffered = append(c.buffered, p)
	return nil
}

func (c *answeringBackendConn) Flush() error {
	sent := c.buffered
	c.buffered = nil
	for _, p := range sent {
		c.answer(p)
	}
	return nil
}

func (c *answeringBackendConn) WritePacket(p proto.Packet) error {
	_ = c.BufferPacket(p)
	return c.Flush()
}

// The backend sends its JoinGame as soon as it has read the end of the
// configuration. By then Gate must be ready for it: the handler of the
// configuration would pass it to the client as it is, and the switch would never
// complete.
func TestBackendCanAnswerTheEndOfTheConfigurationAtOnce(t *testing.T) {
	for _, reconfigured := range []bool{false, true} {
		name := "a new server"
		if reconfigured {
			name = "a proxy that switches its own server"
		}
		t.Run(name, func(t *testing.T) {
			p := newDuplicateLoginTestProxy()
			clientConn := &chunk4CountingConn{duplicateLoginTestConn: newDuplicateLoginTestConn(state.Config)}
			player := newDuplicateLoginTestPlayer(p, clientConn, "Answer", uuid.New())
			player.resourcePackHandler = resourcepack.NewHandler(player, p.event)
			player.tabList = tablist.New(player)
			configHandler := newClientConfigSessionHandler(player)
			clientConn.SetActiveSessionHandler(state.Config, configHandler)

			backendConn := &answeringBackendConn{chunk4FakeBackendConn: &chunk4FakeBackendConn{
				testMinecraftConn: &testMinecraftConn{},
			}}
			serverConn := newServerConnection(newRegisteredServer(NewServerInfo("lobby", chunk4Addr(25565))), nil, player)
			serverConn.connection = backendConn
			if reconfigured {
				player.setConnectedServer(serverConn)
			} else {
				player.setInFlightConnection(serverConn)
			}
			handler, err := newBackendConfigSessionHandler(serverConn, &connRequestCxt{
				Context:  context.Background(),
				response: make(chan *connResponse, 1),
			})
			require.NoError(t, err)
			backendConn.SetActiveSessionHandler(state.Config, handler)

			answered := false
			backendConn.answer = func(p proto.Packet) {
				if _, ok := p.(*config.FinishedUpdate); !ok {
					return
				}
				answered = true
				if reconfigured {
					require.True(t, backendConn.switched)
					require.True(t, serverConn.switchJoinPending.Load(), "the JoinGame would be dropped as a duplicate")
				} else {
					require.IsType(t, &backendTransitionSessionHandler{}, backendConn.ActiveSessionHandler())
				}
			}
			handler.HandlePacket(&proto.PacketContext{Packet: &config.FinishedUpdate{}})
			require.False(t, answered, "the client has not finished yet")
			configHandler.configSwitchDone.Complete(nil)
			require.True(t, answered, "the backend was not told that the configuration has ended")
		})
	}
}
