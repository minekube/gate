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

	"go.minekube.com/common/minecraft/component"
)

// A Bedrock player who plays while Gate or its Bedrock support stops has to read
// the reason. The connection used to be closed before anybody wrote it, so all
// they got was "End of stream".
func TestBedrockPlayersReadWhyTheyLeave(t *testing.T) {
	const reason = "Back in a minute"

	for name, stop := range map[string]func(stopGate context.CancelFunc, integration *Integration){
		"only the integration stops": func(_ context.CancelFunc, integration *Integration) { integration.Stop() },
		"all of Gate stops": func(stopGate context.CancelFunc, integration *Integration) {
			stopGate()
			integration.Stop()
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, stopGate := context.WithCancel(context.Background())
			t.Cleanup(stopGate)

			// The server takes the player, but never lets them in.
			server, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			t.Cleanup(func() { _ = server.Close() })

			cfg := jconfig.DefaultConfig
			cfg.Bind = "127.0.0.1:0"
			cfg.Servers = map[string]string{"server": server.Addr().String()}
			cfg.Try = []string{"server"}
			cfg.Compression.Threshold = -1
			cfg.ShutdownReason = (*configutil.TextComponent)(&component.Text{Content: reason})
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
			read := make(chan []byte, 1)
			go func() {
				data, _ := io.ReadAll(client)
				read <- data
			}()
			logIn(t, client, key)
			require.Eventually(t, func() bool { return len(javaProxy.Players()) == 1 }, 5*time.Second, time.Millisecond)

			stop(stopGate, integration)

			select {
			case data := <-read:
				require.Contains(t, string(data), reason)
			case <-time.After(5 * time.Second):
				t.Fatal("the connection is still open")
			}
			<-left
			require.Empty(t, integration.connections, "a connection that is closed must not be kept")
		})
	}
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
