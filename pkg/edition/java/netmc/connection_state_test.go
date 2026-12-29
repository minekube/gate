package netmc

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"
	"go.minekube.com/common/minecraft/component"
	"go.minekube.com/gate/pkg/edition/java/proto/codec"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/packet/chat"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
)

func TestSetOutboundStateReleasesPlayPacketQueue(t *testing.T) {
	base := &recordingConn{}
	conn, _ := NewMinecraftConn(
		context.Background(),
		base,
		proto.ServerBound,
		time.Second,
		time.Second,
		-1,
		nil,
	)
	conn.SetProtocol(version.Minecraft_1_21_6.Protocol)
	conn.SetState(state.Config)

	err := conn.BufferPacket(&packet.HeaderAndFooter{
		Header: *chat.FromComponent(new(component.Text)),
		Footer: *chat.FromComponent(new(component.Text)),
	})
	if err != nil {
		t.Fatalf("buffer play packet in config state: %v", err)
	}
	if base.Len() != 0 {
		t.Fatalf("play packet was written before outbound play state, wrote %d bytes", base.Len())
	}

	conn.SetOutboundState(state.Play)

	if base.Len() == 0 {
		t.Fatal("queued play packet was not released when outbound state switched to play")
	}
	if conn.State() != state.Config {
		t.Fatalf("SetOutboundState changed inbound state: got %v, want %v", conn.State(), state.Config)
	}
}

func TestMinecraftConnWritePacketInState(t *testing.T) {
	for _, tt := range []struct {
		name                        string
		current, outbound, expected *state.Registry
		wantWritten                 bool
	}{
		{"ConfigMatch", state.Config, state.Config, state.Config, true},
		{"PlayMatch", state.Play, state.Play, state.Play, true},
		{"ConfigToPlay", state.Play, state.Play, state.Config, false},
		{"PlayToConfig", state.Config, state.Config, state.Play, false},
		{"OutboundMismatch", state.Config, state.Play, state.Config, false},
		{"OutboundMatch", state.Config, state.Play, state.Play, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			base := &recordingConn{}
			conn, _ := NewMinecraftConn(context.Background(), base, proto.ClientBound, time.Second, time.Second, -1, nil)
			t.Cleanup(func() { _ = conn.Close() })
			mc := conn.(*minecraftConn)
			protocol := version.Minecraft_1_21_11.Protocol
			mc.SetProtocol(protocol)
			mc.SetState(tt.current)
			if tt.outbound != tt.current {
				mc.SetOutboundState(tt.outbound)
			}

			p := &packet.KeepAlive{RandomID: 42}
			written, err := mc.WritePacketInState(tt.expected, p)
			require.NoError(t, err)
			require.Equal(t, tt.wantWritten, written)
			require.False(t, Closed(mc))

			if !tt.wantWritten {
				require.Empty(t, base.Bytes())
				require.NoError(t, mc.Flush())
				require.Empty(t, base.Bytes(), "dropped packet must not be buffered")
				return
			}

			dec := codec.NewDecoder(&base.Buffer, proto.ServerBound, logr.Discard())
			dec.SetProtocol(protocol)
			dec.SetState(tt.expected)
			pc, err := dec.Decode()
			require.NoError(t, err)
			require.Equal(t, p, pc.Packet)
			require.Empty(t, base.Bytes(), "expected exactly one flushed packet")
		})
	}
}

type recordingConn struct {
	bytes.Buffer
}

func (c *recordingConn) Read([]byte) (int, error)         { select {} }
func (c *recordingConn) Close() error                     { return nil }
func (c *recordingConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *recordingConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *recordingConn) SetDeadline(time.Time) error      { return nil }
func (c *recordingConn) SetReadDeadline(time.Time) error  { return nil }
func (c *recordingConn) SetWriteDeadline(time.Time) error { return nil }
