package geyser

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
	"go.minekube.com/gate/pkg/edition/bedrock/geyser/floodgate"
	jconfig "go.minekube.com/gate/pkg/edition/java/config"
	protoutil "go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proxy"
	"go.minekube.com/gate/pkg/util/configutil"
	"go.minekube.com/gate/pkg/util/loopback"

	"go.minekube.com/common/minecraft/component"
)

// A Bedrock player who plays while Gate or its Bedrock support stops has to read
// the reason. The connection used to be closed before anybody wrote it, so all
// they got was "End of stream".
func TestBedrockPlayersReadWhyTheyLeave(t *testing.T) {
	for name, stop := range map[string]func(stopGate context.CancelFunc, integration *Integration){
		"only the integration stops": func(_ context.CancelFunc, integration *Integration) { integration.Stop() },
		"all of Gate stops": func(stopGate context.CancelFunc, integration *Integration) {
			stopGate()
			integration.Stop()
		},
	} {
		t.Run(name, func(t *testing.T) {
			player := joinBedrockPlayer(t, 10*time.Second)
			read := make(chan []byte, 1)
			go func() {
				data, _ := io.ReadAll(player.client)
				read <- data
			}()
			player.logIn(t)

			stop(player.stopGate, player.integration)

			select {
			case data := <-read:
				require.Contains(t, string(data), shutdownReason)
			case <-time.After(5 * time.Second):
				t.Fatal("the connection is still open")
			}
			<-player.left
			require.Empty(t, player.integration.connections, "a connection that is closed must not be kept")
		})
	}
}

// With writeTimeout off nothing but Stop itself ends the farewell to a Geyser
// that no longer reads.
func TestStopDoesNotWaitForGeyserThatStopsReading(t *testing.T) {
	player := joinBedrockPlayer(t, 0)
	// It reads until the player is in, and then never again.
	read := make(chan struct{})
	go func() {
		defer close(read)
		_, _ = player.client.Read(make([]byte, 4096))
	}()
	player.logIn(t)
	<-read

	stopped := make(chan struct{})
	go func() { defer close(stopped); player.integration.Stop() }()
	select {
	case <-stopped:
	case <-time.After(farewellBudget + 5*time.Second):
		t.Fatal("Stop still waits")
	}
	<-player.left
	require.Empty(t, player.integration.connections)
}

// The listener hands a connection over in a goroutine, which can come after Stop.
func TestConnectionAfterStopIsClosed(t *testing.T) {
	player := joinBedrockPlayer(t, 10*time.Second)
	go func() { _, _ = io.Copy(io.Discard, player.client) }()
	player.logIn(t)
	player.integration.Stop()
	<-player.left

	geyser, client := net.Pipe()
	t.Cleanup(func() { _ = client.Close() })
	left := make(chan struct{})
	go func() {
		defer close(left)
		player.integration.handleConnection(addrConn{Conn: geyser, remote: geyser.RemoteAddr()})
	}()
	require.NoError(t, client.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, err := client.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF, "nobody closed it")
	<-left
	require.Empty(t, player.integration.connections)
}

const shutdownReason = "Back in a minute"

// bedrockPlayer is a connection from Geyser to a Gate with one server.
type bedrockPlayer struct {
	client      net.Conn // the side of Geyser
	left        chan struct{}
	stopGate    context.CancelFunc
	integration *Integration
	javaProxy   *proxy.Proxy
	key         []byte
}

func (p *bedrockPlayer) logIn(t *testing.T) {
	t.Helper()
	logIn(t, p.client, p.key)
	require.Eventually(t, func() bool { return len(p.javaProxy.Players()) == 1 }, 5*time.Second, time.Millisecond)
}

// joinBedrockPlayer connects a player, who has not sent anything yet.
func joinBedrockPlayer(t *testing.T, writeTimeout time.Duration) *bedrockPlayer {
	t.Helper()
	ctx, stopGate := context.WithCancel(context.Background())
	t.Cleanup(stopGate)

	// The server takes the player, but never lets them in.
	ports, err := loopback.Default()
	require.NoError(t, err)
	server, err := ports.Listen()
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Close() })

	cfg := jconfig.DefaultConfig
	cfg.Bind = "127.0.0.1:0"
	cfg.Servers = map[string]string{"server": server.Addr().String()}
	cfg.Try = []string{"server"}
	cfg.Compression.Threshold = -1
	cfg.WriteTimeout = configutil.Duration(writeTimeout)
	cfg.ShutdownReason = (*configutil.TextComponent)(&component.Text{Content: shutdownReason})
	javaProxy, err := proxy.New(proxy.Options{Config: &cfg, EventMgr: event.New()})
	require.NoError(t, err)
	javaStopped := make(chan struct{})
	go func() { defer close(javaStopped); _ = javaProxy.Start(ctx) }()
	t.Cleanup(func() { stopGate(); <-javaStopped })
	require.Eventually(t, func() bool { return javaProxy.Server("server") != nil }, 5*time.Second, time.Millisecond)

	key := bytes.Repeat([]byte{7}, 16)
	keyPath := filepath.Join(t.TempDir(), "floodgate.pem")
	require.NoError(t, os.WriteFile(keyPath, key, 0o600))
	integration, err := NewIntegration(ctx, javaProxy, &bconfig.Config{
		GeyserListenAddr: "127.0.0.1:0",
		UsernameFormat:   "_%s",
		FloodgateKeyPath: keyPath,
	})
	require.NoError(t, err)
	integration.profileManager.client.Transport = failingRoundTripper{}
	t.Cleanup(event.Subscribe(javaProxy.Event(), 0, integration.onPreLogin))
	t.Cleanup(event.Subscribe(javaProxy.Event(), 0, integration.onGameProfile))

	geyser, client := net.Pipe()
	t.Cleanup(func() { _ = client.Close() })
	left := make(chan struct{})
	go func() {
		defer close(left)
		integration.handleConnection(addrConn{Conn: geyser, remote: server.Addr()})
	}()
	return &bedrockPlayer{client, left, stopGate, integration, javaProxy, key}
}

// logIn sends what Geyser does for a player, in the oldest protocol of the proxy
// that has names and UUIDs, as it needs only these two packets.
func logIn(t *testing.T, client io.Writer, key []byte) {
	t.Helper()
	fg, err := floodgate.NewFloodgate(key)
	require.NoError(t, err)
	host, err := fg.WriteHostname("localhost", &floodgate.BedrockData{
		Version: "2.0", Username: "Steve", Xuid: 2535400000000001, Language: "en_US", IP: "203.0.113.7",
	})
	require.NoError(t, err)

	const protocol, loginIntent = 47, 2
	handshake := new(bytes.Buffer)
	require.NoError(t, protoutil.WriteVarInt(handshake, 0))
	require.NoError(t, protoutil.WriteVarInt(handshake, protocol))
	require.NoError(t, protoutil.WriteString(handshake, host))
	handshake.Write([]byte{0x63, 0xdd})
	require.NoError(t, protoutil.WriteVarInt(handshake, loginIntent))
	login := new(bytes.Buffer)
	require.NoError(t, protoutil.WriteVarInt(login, 0))
	require.NoError(t, protoutil.WriteString(login, "Steve"))
	for _, packet := range []*bytes.Buffer{handshake, login} {
		frame := new(bytes.Buffer)
		require.NoError(t, protoutil.WriteVarInt(frame, packet.Len()))
		frame.Write(packet.Bytes())
		_, err := client.Write(frame.Bytes())
		require.NoError(t, err)
	}
}
