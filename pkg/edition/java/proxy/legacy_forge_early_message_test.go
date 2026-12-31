package proxy

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/forge"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/plugin"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proxy/phase"
	"go.minekube.com/gate/pkg/util/uuid"
)

// The client read loop runs while the first backend is still being dialed, so a
// client can send FML handshake messages before there is a backend connection.
func TestLegacyForgeMessageBeforeBackendConnection(t *testing.T) {
	player := newDuplicateLoginTestPlayer(newDuplicateLoginTestProxy(),
		newDuplicateLoginTestConn(state.Play), "EarlyForge", uuid.New())
	player.SetPhase(phase.NotStartedLegacyForgeHandshakeClientPhase)

	hello := &plugin.Message{Channel: forge.LegacyHandshakeChannel, Data: []byte{1, 2}}
	require.NotPanics(t, func() {
		require.False(t, phaseHandle(player, nil, hello))
	})
	require.Equal(t, phase.NotStartedLegacyForgeHandshakeClientPhase, player.phase(),
		"a message that reached no backend must not advance the handshake")
}
