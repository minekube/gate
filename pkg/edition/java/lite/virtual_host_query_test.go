package lite

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"

	"github.com/go-logr/logr/testr"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/lite/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/gate/proto"
)

// minecraft26_4Pre2Protocol is the handshake protocol a Minecraft 26.4-pre-2
// client sends (snapshot bit 30 set, as published by Mojang and used by
// BungeeCord for that pre-release).
const minecraft26_4Pre2Protocol = 1073742174

// TestClearVirtualHostStripsQueryProperties covers Minecraft 26.4 clients,
// which may append query properties to the handshake host
// ("host?_o=original:port&_id=..."): the typed address after an SRV lookup,
// and properties a server handed over in a Transfer packet. A '?' can never be
// part of a hostname, so everything from it on is not routing input.
func TestClearVirtualHostStripsQueryProperties(t *testing.T) {
	tests := []struct {
		name string
		host string
		want string
	}{
		{name: "srv original", host: "mc.example.com?_o=play.example.com%3A25565", want: "mc.example.com"},
		{name: "srv target with trailing dot", host: "mc.example.com.?_o=play.example.com%3A25565&_id=a", want: "mc.example.com"},
		{name: "forge token after query", host: "mc.example.com?k=v\x00FML3\x00", want: "mc.example.com"},
		{name: "tcpshield after query", host: "mc.example.com?k=v///1.2.3.4:5678///1700000000", want: "mc.example.com"},
		{name: "query without host", host: "?_o=play.example.com%3A25565", want: ""},
		{name: "no query", host: "mc.example.com.", want: "mc.example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, ClearVirtualHost(tt.host))
		})
	}
}

// TestFindRouteMatchesHostWithQueryProperties is the Lite path a 26.4 client
// takes when it reached the proxy through an SRV record: the route must match
// on the host, not on the host plus its query properties.
func TestFindRouteMatchesHostWithQueryProperties(t *testing.T) {
	const backendAddr = "127.0.0.1:25566"
	routes := []config.Route{{
		Host:    []string{"mc.example.com"},
		Backend: []string{backendAddr},
	}}

	client, server := net.Pipe()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})

	_, _, route, _, nextBackend, err := findRoute(
		routes,
		testr.New(t),
		&routeTestConn{conn: client},
		&packet.Handshake{
			ServerAddress:   "mc.example.com.?_o=play.example.com%3A25565&_id=a",
			ProtocolVersion: minecraft26_4Pre2Protocol,
		},
		NewStrategyManager(),
	)
	require.NoError(t, err)
	require.NotNil(t, route)
	got, _, ok := nextBackend()
	require.True(t, ok)
	require.Equal(t, backendAddr, got)
}

// TestDialRouteModifyVirtualHostKeepsQueryProperties covers modifyVirtualHost
// for a 26.4 client: only the host is replaced with the backend host, and the
// query properties reach the backend unchanged, even when a property value
// repeats the host.
func TestDialRouteModifyVirtualHostKeepsQueryProperties(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	received := make(chan *packet.Handshake, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		rd := bufio.NewReader(conn)
		if _, err := util.ReadVarInt(rd); err != nil { // packet length
			return
		}
		if _, err := util.ReadVarInt(rd); err != nil { // packet id
			return
		}
		h := new(packet.Handshake)
		if err := h.Decode(&proto.PacketContext{Protocol: minecraft26_4Pre2Protocol}, rd); err != nil {
			return
		}
		received <- h
	}()

	handshake := &packet.Handshake{
		ProtocolVersion: minecraft26_4Pre2Protocol,
		ServerAddress:   "mc.example.com?_o=mc.example.com%3A25565&_id=a",
		Port:            25565,
		NextStatus:      2,
	}
	handshakeCtx := &proto.PacketContext{Protocol: minecraft26_4Pre2Protocol}
	update(handshakeCtx, handshake)

	conn, err := dialRoute(context.Background(), 5*time.Second,
		&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 12345},
		&config.Route{ModifyVirtualHost: true},
		ln.Addr().String(), handshake, handshakeCtx, false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	select {
	case got := <-received:
		require.Equal(t, "127.0.0.1?_o=mc.example.com%3A25565&_id=a", got.ServerAddress)
	case <-time.After(5 * time.Second):
		t.Fatal("backend did not receive the handshake")
	}
}
