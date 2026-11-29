package geyser

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
	"go.minekube.com/gate/pkg/edition/bedrock/geyser/floodgate"
	jconfig "go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/util/uuid"
)

// The class this option exists for: a backend Floodgate keys an unlinked
// session by new UUID(0, xuid) and resolves nothing else, while Gate's default
// backend identity is the XUID-derived UUIDv5 - so FloodgateApi#getPlayer(uuid)
// and every third-party plugin built on it miss. See minekube/gate#1389.

func unlinkedIdentityIntegration(
	t *testing.T,
	mode jconfig.ForwardingMode,
	enabled bool,
	identity string,
) *Integration {
	t.Helper()
	log, _ := capturingLogger()
	pm := NewProfileManager()
	pm.client = &http.Client{Transport: failingRoundTripper{}}
	return &Integration{
		log:   log,
		proxy: filterTestProxy(t, mode),
		config: &bconfig.Config{
			UsernameFormat: "_%s",
			BackendFloodgate: bconfig.BackendFloodgate{
				Enabled:          enabled,
				AllowedServers:   []string{"lobby"},
				UnlinkedIdentity: identity,
			},
		},
		profileManager: pm,
	}
}

func unlinkedBedrockData(xuid int64, link string) *floodgate.BedrockData {
	return &floodgate.BedrockData{
		Username:     "BedrockGuy",
		Xuid:         xuid,
		LinkedPlayer: link,
	}
}

func appliedProfileID(t *testing.T, i *Integration, data *floodgate.BedrockData) uuid.UUID {
	t.Helper()
	e := linkedGameProfileEvent(t, data)
	i.onGameProfile(e)
	return e.GameProfile().ID
}

// The default must stay byte-identical to today: an unlinked player keeps the
// XUID-derived UUIDv5 that Connect derives for the same XUID.
func TestUnlinkedIdentityDefaultKeepsXUIDDerivedUUIDv5(t *testing.T) {
	data := unlinkedBedrockData(555000111, "null")
	i := unlinkedIdentityIntegration(t, jconfig.VelocityForwardingMode, true, "")

	want := xuidIdentity(t, data)
	require.Equal(t, want, appliedProfileID(t, i, data))
	require.NotEqual(t, data.FloodgateJavaUuid(), want)
}

// The opt-in: an unlinked player is handed Floodgate's own new UUID(0, xuid),
// the key the backend Floodgate registers the session under.
func TestUnlinkedIdentityFloodgateResolvesForBackendFloodgate(t *testing.T) {
	data := unlinkedBedrockData(555000111, "null")
	i := unlinkedIdentityIntegration(t, jconfig.VelocityForwardingMode, true,
		bconfig.UnlinkedIdentityFloodgate)

	require.Equal(t, data.FloodgateJavaUuid(), appliedProfileID(t, i, data))

	// Side effect that proves the fix lands where it matters: the session is now
	// resolvable, so Gate must stop withholding the Floodgate client messages
	// that the backend answers by kicking.
	player := bedrockFilterPlayer(t, jconfig.VelocityForwardingMode, data, data.FloodgateJavaUuid())
	for _, channel := range []string{
		floodgate.SkinChannel,
		floodgate.FormChannel,
		floodgate.TransferChannel,
		floodgate.PacketChannel,
	} {
		require.True(t, i.AllowClientPluginMessage(channel, player, testBackendTarget("lobby")),
			"channel %q must keep flowing once the backend Floodgate can resolve the session", channel)
	}
}

// Without proxy-supplied identity the backend Floodgate assigns the UUID
// itself, so the opt-in stays inert instead of splitting UUID-keyed data.
func TestUnlinkedIdentityFloodgateInertWithoutVelocityForwarding(t *testing.T) {
	data := unlinkedBedrockData(555000111, "null")
	i := unlinkedIdentityIntegration(t, jconfig.NoneForwardingMode, true,
		bconfig.UnlinkedIdentityFloodgate)

	require.Equal(t, xuidIdentity(t, data), appliedProfileID(t, i, data))
}

// The identity only matters to a backend Floodgate Gate explicitly feeds, so a
// disabled backendFloodgate leaves the profile untouched.
func TestUnlinkedIdentityFloodgateInertWhenBackendFloodgateDisabled(t *testing.T) {
	data := unlinkedBedrockData(555000111, "null")
	i := unlinkedIdentityIntegration(t, jconfig.VelocityForwardingMode, false,
		bconfig.UnlinkedIdentityFloodgate)

	require.Equal(t, xuidIdentity(t, data), appliedProfileID(t, i, data))
}

// A linked player is unaffected by the option: the linked Java identity still
// wins, because that is the identity the backend Floodgate resolves for them.
func TestUnlinkedIdentityFloodgateLeavesLinkedPlayerOnLinkedIdentity(t *testing.T) {
	link := linkedJavaUsername + ";" + linkedJavaUUIDStr + ";" + linkedBedrockUUID().String()
	data := linkedBedrockData(link)
	i := unlinkedIdentityIntegration(t, jconfig.VelocityForwardingMode, true,
		bconfig.UnlinkedIdentityFloodgate)

	require.Equal(t, linkedJavaUUID(t), appliedProfileID(t, i, data))
}
