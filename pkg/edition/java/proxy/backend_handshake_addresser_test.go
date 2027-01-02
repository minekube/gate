package proxy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/forge"
	"go.minekube.com/gate/pkg/edition/java/lite"
	liteconfig "go.minekube.com/gate/pkg/edition/java/lite/config"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proxy/phase"
	"go.minekube.com/gate/pkg/util/netutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

type staticBackendHandshakeAddresser struct {
	gotDefaultHost string
	gotPlayer      Player
	gotTarget      RegisteredServer
	nextHost       string
	err            error
}

func (a *staticBackendHandshakeAddresser) BackendHandshakeAddr(defaultServerAddress string, player Player, target RegisteredServer) (string, error) {
	a.gotDefaultHost = defaultServerAddress
	a.gotPlayer = player
	a.gotTarget = target
	if a.err != nil {
		return "", a.err
	}
	return a.nextHost, nil
}

func TestHandshakeAddrUsesBackendHandshakeAddresserWithTarget(t *testing.T) {
	serverConn, player, target := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.Vanilla)
	addresser := &staticBackendHandshakeAddresser{nextHost: "play.example.org\x00encrypted-floodgate-data"}
	player.proxy.SetBackendHandshakeAddresser(addresser)

	got, err := serverConn.handshakeAddr("play.example.org", player)

	require.NoError(t, err)
	require.Equal(t, "play.example.org", addresser.gotDefaultHost)
	require.Same(t, player, addresser.gotPlayer)
	require.Same(t, target, addresser.gotTarget)
	require.Equal(t, "play.example.org\x00encrypted-floodgate-data", got)
}

func TestStartHandshakeReturnsBackendHandshakeAddresserErrorBeforeBufferingHandshake(t *testing.T) {
	serverConn, player, _ := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.Vanilla)
	wantErr := errors.New("backend floodgate encode failed")
	player.proxy.SetBackendHandshakeAddresser(&staticBackendHandshakeAddresser{err: wantErr})
	backendConn := &testMinecraftConn{}
	serverConn.connection = backendConn

	_, err := serverConn.startHandshake(context.Background(), func() {}, make(chan *connResponse, 1))

	require.ErrorIs(t, err, wantErr)
	require.Empty(t, backendConn.writtenPackets)
}

func TestHandshakeAddrPassesCleanHostToBackendAddresserForModernForge(t *testing.T) {
	serverConn, player, _ := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.ModernForge)
	player.virtualHost = netutil.NewAddr("play.example.org\x00FML3\x00:25565", "tcp")
	addresser := &staticBackendHandshakeAddresser{nextHost: "play.example.org"}
	player.proxy.SetBackendHandshakeAddresser(addresser)

	got, err := serverConn.handshakeAddr("play.example.org\x00FML3\x00", player)

	require.NoError(t, err)
	require.Equal(t, "play.example.org", addresser.gotDefaultHost)
	require.Equal(t, "play.example.org\x00FML3\x00", got)
}

// TestHandshakeAddrAppendsModernForgeTokenToHost guards the default setup without a
// BackendHandshakeAddresser: the Forge token must be appended to the host, never
// replace it, or the backend (and any proxy behind Gate) loses the virtual host.
func TestHandshakeAddrAppendsModernForgeTokenToHost(t *testing.T) {
	serverConn, player, _ := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.ModernForge)
	player.virtualHost = netutil.NewAddr("play.example.org\x00FORGE:25565", "tcp")

	got, err := serverConn.handshakeAddr("play.example.org\x00FORGE", player)

	require.NoError(t, err)
	require.Equal(t, "play.example.org\x00FORGE", got)
}

// TestHandshakeAddrKeepsModernForgeHostRoutableForLite covers the proxy-behind-proxy
// topology: the address Gate writes into the backend handshake is the virtual host
// the next proxy routes on, so dropping the host leaves Gate Lite with nothing to
// match and every Forge player is silently dropped.
func TestHandshakeAddrKeepsModernForgeHostRoutableForLite(t *testing.T) {
	serverConn, player, _ := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.ModernForge)
	player.virtualHost = netutil.NewAddr("play.example.org\x00FORGE:25565", "tcp")

	got, err := serverConn.handshakeAddr("play.example.org\x00FORGE", player)
	require.NoError(t, err)

	clearedHost := lite.ClearVirtualHost(got)
	require.Equal(t, "play.example.org", clearedHost)

	host, route := lite.FindRoute(clearedHost, liteconfig.Route{
		Host:    []string{"play.example.org"},
		Backend: []string{"127.0.0.1:25566"},
	})
	require.NotNil(t, route, "forge handshake must match the host route")
	require.Equal(t, "play.example.org", host)
}

func TestHandshakeAddrPassesCleanHostToBackendAddresserForLegacyForge(t *testing.T) {
	serverConn, player, _ := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.LegacyForge)
	player.virtualHost = netutil.NewAddr("play.example.org\x00FML\x00:25565", "tcp")
	addresser := &staticBackendHandshakeAddresser{nextHost: "play.example.org"}
	player.proxy.SetBackendHandshakeAddresser(addresser)

	got, err := serverConn.handshakeAddr("play.example.org\x00FML\x00", player)

	require.NoError(t, err)
	require.Equal(t, "play.example.org", addresser.gotDefaultHost)
	require.Equal(t, "play.example.org"+forge.HandshakeHostnameToken, got)
}

func TestHandshakeAddrPreservesLegacyForwardingWhenBackendAddresserDisabled(t *testing.T) {
	serverConn, player, _ := newHandshakeAddrTestConnection(t, config.LegacyForwardingMode, phase.ModernForge)
	player.virtualHost = netutil.NewAddr("play.example.org\x00FML3\x00:25565", "tcp")

	got, err := serverConn.handshakeAddr("play.example.org", serverConn.player)

	require.NoError(t, err)
	require.Equal(t, serverConn.createLegacyForwardingAddress(), got)
	require.Contains(t, got, `"extraData"`)
	require.False(t, strings.HasSuffix(got, "\x00FML3\x00"), "legacy forwarding already carries Forge metadata")
}

func TestStartHandshakeBuffersBackendHandshakeAddress(t *testing.T) {
	serverConn, player, _ := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.Vanilla)
	player.proxy.SetBackendHandshakeAddresser(&staticBackendHandshakeAddresser{nextHost: "play.example.org\x00encrypted-floodgate-data"})
	backendConn := &testMinecraftConn{}
	serverConn.connection = backendConn
	resultChan := make(chan *connResponse, 1)
	resultChan <- &connResponse{connectionResult: &connectionResult{}}

	_, err := serverConn.startHandshake(context.Background(), func() {}, resultChan)

	require.NoError(t, err)
	require.Len(t, backendConn.writtenPackets, 2)
	handshake, ok := backendConn.writtenPackets[0].(*packet.Handshake)
	require.True(t, ok, "first packet = %T", backendConn.writtenPackets[0])
	require.Equal(t, "play.example.org\x00encrypted-floodgate-data", handshake.ServerAddress)
}

func newHandshakeAddrTestConnection(t *testing.T, forwardingMode config.ForwardingMode, connType phase.ConnectionType) (*serverConnection, *connectedPlayer, RegisteredServer) {
	t.Helper()

	cfg := &config.Config{
		Forwarding: config.Forwarding{Mode: forwardingMode},
	}
	p := &Proxy{cfg: cfg}
	player := &connectedPlayer{
		MinecraftConn:      &testMinecraftConn{connType: connType},
		sessionHandlerDeps: &sessionHandlerDeps{proxy: p, configProvider: p},
		log:                logr.Discard(),
		profile: &profile.GameProfile{
			ID: uuid.New(),
		},
		virtualHost: netutil.NewAddr("play.example.org:25565", "tcp"),
	}
	target := newRegisteredServer(NewServerInfo("backend", netutil.NewAddr("127.0.0.1:25566", "tcp")))
	serverConn := &serverConnection{
		server: target,
		player: player,
		log:    logr.Discard(),
	}
	return serverConn, player, target
}

// staticHandshakeAddrServer is the info of a server that wants to read an address of its own.
type staticHandshakeAddrServer struct {
	ServerInfo
	addr string
}

func (s staticHandshakeAddrServer) HandshakeAddr(string, Player) string { return s.addr }

func TestHandshakeAddrOfTranslatedServers(t *testing.T) {
	info := NewServerInfo("backend", netutil.NewAddr("127.0.0.1:25566", "tcp"))
	const own = "backend.example.org\x00192.0.2.7\x005627dd98e6be3c21b8a8e92344183641\x00[]"

	t.Run("with an address of its own", func(t *testing.T) {
		serverConn, player, _ := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.Vanilla)
		serverConn.server = newRegisteredServer(newViaServerInfo(staticHandshakeAddrServer{info, own}, nil))

		got, err := serverConn.handshakeAddr("play.example.org", player)

		require.NoError(t, err)
		require.Equal(t, own, got)
	})
	t.Run("without", func(t *testing.T) {
		serverConn, player, _ := newHandshakeAddrTestConnection(t, config.NoneForwardingMode, phase.Vanilla)
		serverConn.server = newRegisteredServer(newViaServerInfo(info, nil))

		got, err := serverConn.handshakeAddr("play.example.org", player)

		require.NoError(t, err)
		require.Equal(t, "play.example.org", got)
	})
}
