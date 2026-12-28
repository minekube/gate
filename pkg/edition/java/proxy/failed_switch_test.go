package proxy

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/util/uuid"
)

// newSwitchingPlayer returns a player who plays on "one" and has just asked for
// "two".
func newSwitchingPlayer(t *testing.T) (player *connectedPlayer, one, two *serverConnection) {
	t.Helper()
	p := newDuplicateLoginTestProxy()
	player = newDuplicateLoginTestPlayer(p, newDuplicateLoginTestConn(state.Play), "Steve", uuid.New())
	one = newServerConnection(newRegisteredServer(NewServerInfo("one", nil)), nil, player)
	one.completedJoin.Store(true)
	player.setConnectedServer(one)

	two, _, ok := player.claimInFlightConnection(newRegisteredServer(NewServerInfo("two", nil)), nil)
	require.True(t, ok)
	return player, one, two
}

// A switch to a server that isn't there fails after the claim is released. The
// player is still on the server they wanted to leave, which is not a newer
// connection: taking it for one suppressed the reason, and nothing happened.
func TestFailedSwitchIsNotSupersededByTheServerItLeaves(t *testing.T) {
	player, _, two := newSwitchingPlayer(t)
	require.False(t, player.supersededBy(two))

	require.True(t, player.clearInFlightConnectionIf(two))
	require.False(t, player.supersededBy(two), "the player would never hear why the switch failed")
}

func TestFailedSwitchIsSupersededByANewerServer(t *testing.T) {
	player, _, two := newSwitchingPlayer(t)
	require.True(t, player.clearInFlightConnectionIf(two))

	three, _, ok := player.claimInFlightConnection(newRegisteredServer(NewServerInfo("three", nil)), nil)
	require.True(t, ok)
	require.True(t, player.supersededBy(two), "another switch is on its way")

	player.setConnectedServer(three)
	require.True(t, player.supersededBy(two), "the player went to another server")
}

func TestSuccessfulSwitchForgetsTheServerItLeft(t *testing.T) {
	player, one, two := newSwitchingPlayer(t)
	require.Same(t, one, two.replaces)

	player.setConnectedServer(two)
	require.Nil(t, two.replaces, "every server of the session would stay in memory")
	require.True(t, player.supersededBy(one))
	require.False(t, player.supersededBy(two))
}
