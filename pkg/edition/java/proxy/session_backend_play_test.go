package proxy

import (
	"context"
	"net"
	"testing"

	"github.com/go-logr/logr"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/plugin"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/edition/java/proxy/bungeecord"
	"go.minekube.com/gate/pkg/edition/java/proxy/internal/resourcepack"
	"go.minekube.com/gate/pkg/edition/java/proxy/phase"
	"go.minekube.com/gate/pkg/gate/proto"
)

func TestBackendPlayRegisterForwardsToPlayer(t *testing.T) {
	playerConn := &testMinecraftConn{}
	player := &connectedPlayer{
		MinecraftConn: playerConn,
		log:           logr.Discard(),
	}
	serverConn := &serverConnection{
		player: player,
		log:    logr.Discard(),
	}
	handler := &backendPlaySessionHandler{
		serverConn:                 serverConn,
		bungeeCordMessageResponder: bungeecord.NopMessageResponder,
		log:                        logr.Discard(),
	}

	register := &plugin.Message{
		Channel: plugin.RegisterChannel,
		Data:    []byte("axiom:hello"),
	}
	handler.handlePluginMessage(register, nil)

	if len(playerConn.writtenPackets) != 1 {
		t.Fatalf("expected register packet to be written to player once, got %d", len(playerConn.writtenPackets))
	}
	got, ok := playerConn.writtenPackets[0].(*plugin.Message)
	if !ok {
		t.Fatalf("expected plugin message, got %T", playerConn.writtenPackets[0])
	}
	if got.Channel != register.Channel {
		t.Fatalf("expected channel %q, got %q", register.Channel, got.Channel)
	}
	if string(got.Data) != string(register.Data) {
		t.Fatalf("expected payload %q, got %q", string(register.Data), string(got.Data))
	}
}

// TestBackendPlayForwardsUnknownPacketsCoalesced: forwarded backend packets
// are the bulk of a proxy's writes, so they must use the coalesced write that
// batches a tick's burst into one socket write, not a flush per packet.
func TestBackendPlayForwardsUnknownPacketsCoalesced(t *testing.T) {
	playerConn := &testMinecraftConn{}
	player := &connectedPlayer{
		MinecraftConn: playerConn,
		log:           logr.Discard(),
	}
	serverConn := &serverConnection{
		player:     player,
		log:        logr.Discard(),
		connection: &testMinecraftConn{},
	}
	player.setConnectedServer(serverConn)
	handler := &backendPlaySessionHandler{
		serverConn: serverConn,
		log:        logr.Discard(),
	}

	payloads := [][]byte{{0x40, 0x01}, {0x41, 0x02}, {0x42, 0x03}}
	for _, p := range payloads {
		handler.HandlePacket(&proto.PacketContext{Payload: p})
	}

	if len(playerConn.coalescedPayloads) != len(payloads) {
		t.Fatalf("forwarded %d packets coalesced, want %d", len(playerConn.coalescedPayloads), len(payloads))
	}
	for i, p := range payloads {
		if string(playerConn.coalescedPayloads[i]) != string(p) {
			t.Fatalf("coalesced payload %d = %x, want %x", i, playerConn.coalescedPayloads[i], p)
		}
	}
}

func TestSwitchToConfigStateClosesOpenBundle(t *testing.T) {
	playerConn := &testMinecraftConn{}
	player := &connectedPlayer{
		MinecraftConn: playerConn,
		log:           logr.Discard(),
	}
	player.bundleHandler = &resourcepack.BundleDelimiterHandler{Player: player}
	player.bundleHandler.ToggleBundleSession()

	player.switchToConfigState()

	if len(playerConn.writtenPackets) != 2 {
		t.Fatalf("expected closing delimiter and start-configuration packet, got %d packets", len(playerConn.writtenPackets))
	}
	if _, ok := playerConn.writtenPackets[0].(*packet.BundleDelimiter); !ok {
		t.Fatalf("expected first packet to be BundleDelimiter, got %T", playerConn.writtenPackets[0])
	}
	if _, ok := playerConn.writtenPackets[1].(*config.StartUpdate); !ok {
		t.Fatalf("expected second packet to be StartUpdate, got %T", playerConn.writtenPackets[1])
	}
	if player.bundleHandler.InBundleSession() {
		t.Fatal("expected bundle session to be closed")
	}
}

type testMinecraftConn struct {
	ctx            context.Context
	writtenPackets []proto.Packet
	connType       phase.ConnectionType
	activeHandler  netmc.SessionHandler
	writer         netmc.Writer
	protocol       proto.Protocol // zero value falls back to 1.20.3
	// coalescedPayloads records payloads written with WriteCoalesced.
	coalescedPayloads [][]byte
}

func (t *testMinecraftConn) Context() context.Context {
	if t.ctx != nil {
		return t.ctx
	}
	return context.Background()
}
func (t *testMinecraftConn) Close() error           { return nil }
func (t *testMinecraftConn) State() *state.Registry { return state.Play }
func (t *testMinecraftConn) Protocol() proto.Protocol {
	if t.protocol != 0 {
		return t.protocol
	}
	return version.Minecraft_1_20_3.Protocol
}
func (t *testMinecraftConn) RemoteAddr() net.Addr { return &net.TCPAddr{} }
func (t *testMinecraftConn) LocalAddr() net.Addr  { return &net.TCPAddr{} }
func (t *testMinecraftConn) Type() phase.ConnectionType {
	if t.connType != nil {
		return t.connType
	}
	return phase.Vanilla
}
func (t *testMinecraftConn) SetType(ct phase.ConnectionType)            { t.connType = ct }
func (t *testMinecraftConn) ActiveSessionHandler() netmc.SessionHandler { return t.activeHandler }
func (t *testMinecraftConn) SetActiveSessionHandler(_ *state.Registry, handler netmc.SessionHandler) {
	t.activeHandler = handler
}
func (t *testMinecraftConn) SwitchSessionHandler(*state.Registry) bool { return true }
func (t *testMinecraftConn) AddSessionHandler(*state.Registry, netmc.SessionHandler) {
}
func (t *testMinecraftConn) SetAutoReading(bool)        {}
func (t *testMinecraftConn) SetProtocol(proto.Protocol) {}
func (t *testMinecraftConn) SetState(*state.Registry)   {}
func (t *testMinecraftConn) SetOutboundState(s *state.Registry) {
	t.Writer().SetState(s)
}
func (t *testMinecraftConn) SetCompressionThreshold(int) error { return nil }
func (t *testMinecraftConn) EnableEncryption([]byte) error     { return nil }
func (t *testMinecraftConn) WritePacket(packet proto.Packet) error {
	t.writtenPackets = append(t.writtenPackets, packet)
	return nil
}
func (t *testMinecraftConn) Write([]byte) error { return nil }
func (t *testMinecraftConn) BufferPacket(packet proto.Packet) error {
	t.writtenPackets = append(t.writtenPackets, packet)
	return nil
}
func (t *testMinecraftConn) BufferPayload([]byte) error { return nil }
func (t *testMinecraftConn) WriteCoalesced(payload []byte) error {
	t.coalescedPayloads = append(t.coalescedPayloads, payload)
	return nil
}
func (t *testMinecraftConn) Flush() error         { return nil }
func (t *testMinecraftConn) Reader() netmc.Reader { return nil }
func (t *testMinecraftConn) Writer() netmc.Writer {
	if t.writer == nil {
		t.writer = &testWriter{}
	}
	return t.writer
}
func (t *testMinecraftConn) EnablePlayPacketQueue() {}

var _ netmc.MinecraftConn = (*testMinecraftConn)(nil)

type testWriter struct {
	state *state.Registry
}

func (t *testWriter) WritePacket(proto.Packet) (int, error) { return 0, nil }
func (t *testWriter) Write([]byte) (int, error)             { return 0, nil }
func (t *testWriter) Flush() error                          { return nil }
func (t *testWriter) SetProtocol(proto.Protocol)            {}
func (t *testWriter) SetState(s *state.Registry)            { t.state = s }
func (t *testWriter) SetCompressionThreshold(int) error     { return nil }
func (t *testWriter) EnableEncryption([]byte) error         { return nil }
func (t *testWriter) Direction() proto.Direction            { return proto.ClientBound }
