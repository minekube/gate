package proxy

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/robinbraemer/event"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	configpkt "go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/util/configutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

// TestKickRedirectForwardsClientReconfigAck reproduces the configuration-phase
// stall after a KickedFromServerEvent redirect (the Connect edge's
// hub fallback: a backend kick is answered with RedirectPlayerKickResult to a
// fresh connect-session-* server).
//
// Product shape: when Gate swaps the client to a new server it sends
// StartUpdate; the client answers with its reconfiguration acknowledgement
// (a PLAY-state FinishedUpdate). The redirect target (a proxy such as the
// browser hub / ViaLite bridge) waits for that acknowledgement before it
// continues its own CONFIGURATION exchange, so the acknowledgement MUST reach
// it.
//
// Before the fix the acknowledgement was addressed to
// player.connectedServer(), which is nil while the redirect target is only
// in-flight (handleKickEvent cleared the old server), so the ack was dropped:
// the redirect target never sent its configuration, Gate's backend reader
// stayed quiet, and the player hung until ConnectionTimeout
// ("backend server stopped sending packets", stage configuration).
func TestKickRedirectForwardsClientReconfigAck(t *testing.T) {
	protocol := swProtocol.Protocol

	idCfgCBFinish := swID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	idCfgSBFinish := swServerBoundID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	idPlayCBStart := swID(t, protocol, state.Play, &configpkt.StartUpdate{})
	idPlaySBFinish := swServerBoundID(t, protocol, state.Play, &configpkt.FinishedUpdate{})
	idPlayCBJoin := swID(t, protocol, state.Play, &packet.JoinGame{})

	playerUUID := uuid.New()
	const playerName = "Redirect1"

	smpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer smpLn.Close()
	hubLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer hubLn.Close()

	kickNow := make(chan struct{})
	hubAck := make(chan bool, 1)
	backendErr := make(chan error, 2)
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })

	// Initial server: completes CONFIG, spawns the player, then gets kicked.
	go func() {
		conn, err := smpLn.Accept()
		if err != nil {
			backendErr <- err
			return
		}
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		_, _, _ = ctReadPacket(conn)
		_, _, _ = ctReadPacket(conn)
		_ = swWriteCB(conn, protocol, state.Login, &packet.ServerLoginSuccess{UUID: playerUUID, Username: playerName})
		if _, err := swReadBackend(conn, 5*time.Second, "LoginAck", nil, 0x03); err != nil {
			backendErr <- err
			return
		}
		_ = swWriteCB(conn, protocol, state.Config, &configpkt.FinishedUpdate{})
		if _, err := swReadBackend(conn, 5*time.Second, "client cfg FinishedUpdate", nil, idCfgSBFinish); err != nil {
			backendErr <- err
			return
		}
		_ = swWriteCB(conn, protocol, state.Play, swJoinGame(1001))
		select {
		case <-kickNow:
		case <-time.After(10 * time.Second):
			backendErr <- fmt.Errorf("client never reached PLAY")
			return
		}
		_ = conn.Close() // backend drops the session -> KickedFromServerEvent
		backendErr <- nil
	}()

	// Redirect target (hub): like the production hub proxy it waits for the
	// client's reconfiguration acknowledgement before continuing its own config.
	go func() {
		conn, err := hubLn.Accept()
		if err != nil {
			backendErr <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		_, _, _ = ctReadPacket(conn)
		_, _, _ = ctReadPacket(conn)
		_ = swWriteCB(conn, protocol, state.Login, &packet.ServerLoginSuccess{UUID: playerUUID, Username: playerName})
		if _, err := swReadBackend(conn, 5*time.Second, "hub LoginAck", nil, 0x03); err != nil {
			backendErr <- err
			return
		}

		// Wait for the client's reconfiguration acknowledgement, skipping the
		// brand/settings traffic Gate replays in between.
		gotAck := false
		ackDeadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(ackDeadline) {
			_ = conn.SetReadDeadline(ackDeadline)
			id, _, err := ctReadPacket(conn)
			if err != nil {
				break
			}
			if id == idCfgSBFinish {
				gotAck = true
				break
			}
		}
		hubAck <- gotAck
		if !gotAck {
			// A hub that waits for the ack sends nothing more; hold the socket.
			<-stop
			backendErr <- nil
			return
		}
		// Ack arrived: finish configuration and join the player.
		_ = swWriteCB(conn, protocol, state.Config, &configpkt.FinishedUpdate{})
		if _, err := swReadBackend(conn, 5*time.Second, "client cfg FinishedUpdate after redirect", nil, idCfgSBFinish); err != nil {
			backendErr <- err
			return
		}
		_ = swWriteCB(conn, protocol, state.Play, swJoinGame(1002))
		<-stop
		backendErr <- nil
	}()

	logs, clientConn := kickRedirectStartProxy(t, map[string]string{
		"smp": smpLn.Addr().String(),
		"hub": hubLn.Addr().String(),
	}, []string{"smp"}, 6*time.Second, playerUUID, playerName)

	c := swClientLogin(t, clientConn, protocol, playerUUID, playerName)
	if _, err := c.readUntil(idCfgCBFinish, "initial cfg FinishedUpdate", 8*time.Second); err != nil {
		t.Fatalf("initial join: %v\nPROXY LOG:\n%s", err, strings.Join(logs.snapshot(), "\n"))
	}
	_ = c.writeID(idCfgSBFinish)
	c.state = state.Play
	join1, err := c.readUntil(idPlayCBJoin, "JoinGame #1", 8*time.Second)
	if err != nil {
		t.Fatalf("initial join: %v\nPROXY LOG:\n%s", err, strings.Join(logs.snapshot(), "\n"))
	}
	if got := swEntityID(t, join1); got != 1001 {
		t.Fatalf("JoinGame #1 entity id = %d, want 1001", got)
	}

	// Kick the player: Gate must reconfigure the client onto the redirect target.
	close(kickNow)
	if _, err := c.readUntil(idPlayCBStart, "play StartUpdate after redirect", 6*time.Second); err != nil {
		t.Fatalf("redirect did not ask the client to reconfigure: %v\nPROXY LOG:\n%s", err, strings.Join(logs.snapshot(), "\n"))
	}
	if err := c.writeID(idPlaySBFinish); err != nil {
		t.Fatal(err)
	}
	c.state = state.Config

	if got := <-hubAck; !got {
		t.Fatalf("redirect target never received the client's reconfiguration ack (config FinishedUpdate 0x%02x)\nPROXY LOG:\n%s",
			idCfgSBFinish, strings.Join(logs.snapshot(), "\n"))
	}

	// Product outcome: the redirect completes and the player is placed on the hub.
	if _, err := c.readUntil(idCfgCBFinish, "hub cfg FinishedUpdate", 4*time.Second); err != nil {
		t.Fatalf("redirect target never finished configuration: %v\nPROXY LOG:\n%s", err, strings.Join(logs.snapshot(), "\n"))
	}
	_ = c.writeID(idCfgSBFinish)
	c.state = state.Play
	join2, err := c.readUntil(idPlayCBJoin, "JoinGame #2", 4*time.Second)
	if err != nil {
		t.Fatalf("player never reached PLAY on the redirect target: %v\nPROXY LOG:\n%s", err, strings.Join(logs.snapshot(), "\n"))
	}
	if got := swEntityID(t, join2); got != 1002 {
		t.Fatalf("JoinGame #2 entity id = %d, want 1002", got)
	}
}

// kickRedirectStartProxy boots a real Gate proxy with the given servers, a
// moxy-like KickedFromServerEvent listener that redirects a kicked player to
// "hub", and returns the dialled client connection handed to Gate through the
// non-passthrough Connect tunnel ingress wrapper.
func kickRedirectStartProxy(
	t *testing.T,
	servers map[string]string,
	try []string,
	connectionTimeout time.Duration,
	clientUUID uuid.UUID,
	clientName string,
) (*logCapture, net.Conn) {
	t.Helper()

	cfg := config.DefaultConfig
	cfg.OnlineMode = true // the tunnel-supplied profile must replace proxy-side auth
	cfg.Forwarding.Mode = config.NoneForwardingMode
	cfg.Compression.Threshold = -1
	cfg.ConnectionTimeout = configutil.Duration(connectionTimeout)
	cfg.Servers = servers
	cfg.Try = try

	logs := &logCapture{}
	p, err := New(Options{Config: &cfg, EventMgr: event.New()})
	if err != nil {
		t.Fatalf("proxy New: %v", err)
	}
	p.log = funcr.New(logs.log, funcr.Options{Verbosity: 1})
	if err := p.init(); err != nil {
		t.Fatalf("proxy init: %v", err)
	}

	// moxy's listener: a kick with the default disconnect result is redirected
	// to the browser hub endpoint.
	event.Subscribe(p.Event(), 0, func(e *KickedFromServerEvent) {
		if _, ok := e.Result().(*DisconnectPlayerKickResult); ok {
			if hub := p.Server("hub"); hub != nil {
				e.SetResult(&RedirectPlayerKickResult{Server: hub})
			}
		}
	})

	clientLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("client listen: %v", err)
	}
	clientConn, err := net.Dial("tcp", clientLn.Addr().String())
	if err != nil {
		clientLn.Close()
		t.Fatalf("client dial: %v", err)
	}
	proxySide, err := clientLn.Accept()
	clientLn.Close()
	if err != nil {
		clientConn.Close()
		t.Fatalf("accept: %v", err)
	}
	go p.HandleConn(&ctTunnelConn{
		Conn: proxySide,
		gp:   &profile.GameProfile{ID: clientUUID, Name: clientName},
	})
	t.Cleanup(func() { _ = clientConn.Close() })
	return logs, clientConn
}
