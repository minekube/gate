package proxy

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/edition/java/config"
	liteconfig "go.minekube.com/gate/pkg/edition/java/lite/config"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/configutil"
	"go.minekube.com/gate/pkg/util/loopback"
)

func newLiteMessageProxy(t *testing.T, change func(*config.Config)) *Proxy {
	t.Helper()
	parse := func(s string) *configutil.TextComponent {
		m := new(configutil.TextComponent)
		require.NoError(t, m.UnmarshalJSON([]byte(s)))
		return m
	}
	cfg := config.DefaultConfig
	cfg.Lite = liteconfig.Config{
		Enabled:          true,
		NoRouteMessage:   parse("§cno-route"),
		NoBackendMessage: parse("§cglobal-offline"),
		Routes: []liteconfig.Route{
			{Host: []string{"offline.test"}, Backend: []string{"127.0.0.1:1"}},
			{Host: []string{"override.test"}, Backend: []string{"127.0.0.1:1"}, NoBackendMessage: parse(`{"text":"route-offline","color":"red"}`)},
			{Host: []string{"off.test"}, Backend: []string{"127.0.0.1:1"}, NoBackendMessage: parse("")},
		},
	}
	if change != nil {
		change(&cfg)
	}
	p, err := New(Options{Config: &cfg})
	require.NoError(t, err)
	return p
}

// dialLiteProxy connects over real TCP, because only that shows whether the close
// resets the connection.
func dialLiteProxy(t *testing.T, p *Proxy) net.Conn {
	t.Helper()
	ports, err := loopback.Default()
	require.NoError(t, err)
	ln, err := ports.Listen()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		if conn, err := ln.Accept(); err == nil {
			p.HandleConn(conn)
		}
	}()
	client, err := net.Dial("tcp", ln.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	require.NoError(t, client.SetDeadline(time.Now().Add(10*time.Second)))
	return client
}

func TestLiteDisconnectMessage(t *testing.T) {
	protocols := []proto.Protocol{
		version.Minecraft_1_7_2.Protocol,
		version.Minecraft_1_8.Protocol,
		version.Minecraft_1_15.Protocol,
		version.Minecraft_1_20_3.Protocol,
		version.MaximumVersion.Protocol,
		version.MaximumVersion.Protocol + 1000, // newer than Gate knows
	}
	for host, want := range map[string]string{
		"unknown.test":  "no-route",
		"offline.test":  "global-offline",
		"override.test": "route-offline",
		"off.test":      "",
	} {
		for _, protocol := range protocols {
			t.Run(host+"/"+protocol.String(), func(t *testing.T) {
				client := dialLiteProxy(t, newLiteMessageProxy(t, nil))
				require.NoError(t, writeTunnelHandshake(client, host, 25565, int(protocol)))
				// The login packet is in flight while Gate already looks for a backend.
				time.Sleep(20 * time.Millisecond)
				require.NoError(t, writeServerLogin(client, "Player"))

				if want == "" {
					n, _ := client.Read(make([]byte, 1))
					require.Zero(t, n, "the route turned the message off")
					return
				}
				id, data, err := readPacket(client)
				require.NoError(t, err)
				require.Zero(t, id, "login disconnect")
				require.Contains(t, string(data), want)
				color := `"#ff5555"`
				if protocol.Lower(version.Minecraft_1_16) {
					color = `"red"` // older clients do not know hex colors
				}
				require.Contains(t, string(data), color)

				_, err = client.Read(make([]byte, 1))
				require.ErrorIs(t, err, io.EOF, "a reset can discard the message before the client reads it")
			})
		}
	}
}

func TestLiteWithoutDisconnectMessageClosesSilently(t *testing.T) {
	p := newLiteMessageProxy(t, func(c *config.Config) {
		c.Lite.NoRouteMessage, c.Lite.NoBackendMessage = nil, nil
	})
	for _, host := range []string{"unknown.test", "offline.test"} {
		client := dialLiteProxy(t, p)
		require.NoError(t, writeTunnelHandshake(client, host, 25565, int(version.Minecraft_1_20.Protocol)))
		n, err := client.Read(make([]byte, 1))
		require.Zero(t, n)
		require.ErrorIs(t, err, io.EOF, "Gate must not wait for a login packet it does not answer")
	}
}

func TestLiteDisconnectMessageNeedsLoginPacket(t *testing.T) {
	client := dialLiteProxy(t, newLiteMessageProxy(t, nil))
	require.NoError(t, writeTunnelHandshake(client, "unknown.test", 25565, int(version.Minecraft_1_20.Protocol)))

	require.NoError(t, client.SetReadDeadline(time.Now().Add(200*time.Millisecond)))
	n, err := client.Read(make([]byte, 1))
	require.Zero(t, n, "a handshake alone must not be answered")
	var netErr net.Error
	require.ErrorAs(t, err, &netErr)
	require.True(t, netErr.Timeout())

	require.NoError(t, client.SetReadDeadline(time.Now().Add(5*time.Second)))
	require.NoError(t, writeServerLogin(client, "Player"))
	_, data, err := readPacket(client)
	require.NoError(t, err)
	require.True(t, bytes.Contains(data, []byte("no-route")))
}

// net.Pipe has no buffer, so the write of the message blocks until the client reads.
func TestLiteDisconnectMessageDoesNotWaitForClientThatNeverReads(t *testing.T) {
	p := newLiteMessageProxy(t, func(c *config.Config) {
		c.WriteTimeout = configutil.Duration(200 * time.Millisecond)
	})
	client, server := net.Pipe()
	defer client.Close()
	done := make(chan struct{})
	go func() { defer close(done); p.HandleConn(server) }()

	require.NoError(t, writeTunnelHandshake(client, "unknown.test", 25565, int(version.Minecraft_1_20.Protocol)))
	require.NoError(t, writeServerLogin(client, "Player"))
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection is held by a client that does not read")
	}
}
