package proxy

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	configpkt "go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/util/configutil"
	"go.minekube.com/gate/pkg/util/loopback"
	"go.minekube.com/gate/pkg/util/uuid"
)

// TestSwitchKeepsReconfigAckFromNextServer moves a player to another server, by
// a switch and by a redirect after a kick. In both cases Gate sends the client
// back to its configuration, and the client acknowledges that to Gate.
//
// The next server never asked for it. It is in its own configuration, and a
// vanilla or Paper server ends the connection when an acknowledgement
// arrives before it has finished ("Pipeline has no outbound protocol configured,
// can't process packet serverbound/minecraft:finish_configuration"). So the
// acknowledgement must stay in Gate, as it does in Velocity.
func TestSwitchKeepsReconfigAckFromNextServer(t *testing.T) {
	t.Run("switch", func(t *testing.T) { testNextServerReconfigAck(t, false) })
	t.Run("redirect after a kick", func(t *testing.T) { testNextServerReconfigAck(t, true) })
}

func testNextServerReconfigAck(t *testing.T, kick bool) {
	protocol := swProtocol.Protocol
	idCfgCBFinish := swID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	idCfgSBFinish := swServerBoundID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	idPlayCBStart := swID(t, protocol, state.Play, &configpkt.StartUpdate{})
	idPlaySBFinish := swServerBoundID(t, protocol, state.Play, &configpkt.FinishedUpdate{})
	idPlayCBJoin := swID(t, protocol, state.Play, &packet.JoinGame{})

	playerUUID := uuid.New()
	const playerName = "Sw1tcher"

	leave := make(chan struct{}) // ends the connection to the first server
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })

	first := ackBackend(t, func(conn net.Conn) error {
		if err := ackBackendLogin(conn, playerUUID, playerName); err != nil {
			return err
		}
		if err := ackBackendJoin(conn, idCfgSBFinish, 1001); err != nil {
			return err
		}
		select {
		case <-leave:
		case <-stop:
		}
		return nil
	})
	clientAcked := make(chan struct{})
	next := ackBackend(t, func(conn net.Conn) error {
		if err := ackBackendLogin(conn, playerUUID, playerName); err != nil {
			return err
		}
		// Still configuring, as a server that sends its registries. Nothing the
		// client says to Gate now may end this server's configuration.
		select {
		case <-clientAcked:
		case <-stop:
			return nil
		}
		_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		for {
			id, _, err := ctReadPacket(conn)
			if err != nil {
				break // nothing more arrived
			}
			if id == idCfgSBFinish {
				return fmt.Errorf("got the acknowledgement of a configuration it has not finished")
			}
		}
		if err := ackBackendJoin(conn, idCfgSBFinish, 1002); err != nil {
			return err
		}
		<-stop
		return nil
	})

	p, logs, clientConn := ackStartProxy(t, map[string]string{
		"smp": first.addr,
		"hub": next.addr,
	}, []string{"smp"}, 6*time.Second, playerUUID, playerName)
	fatal := func(what string, err error) {
		t.Helper()
		select {
		case backendErr := <-next.err:
			err = fmt.Errorf("%w; next server: %v", err, backendErr)
		default:
		}
		t.Fatalf("%s: %v\nPROXY LOG:\n%s", what, err, strings.Join(logs.snapshot(), "\n"))
	}

	c := swClientLogin(t, clientConn, protocol, playerUUID, playerName)
	join := func(what string, entityID int) {
		t.Helper()
		if _, err := c.readUntil(idCfgCBFinish, "config FinishedUpdate", 8*time.Second); err != nil {
			fatal(what, err)
		}
		_ = c.writeID(idCfgSBFinish)
		c.state = state.Play
		body, err := c.readUntil(idPlayCBJoin, "JoinGame", 8*time.Second)
		if err != nil {
			fatal(what, err)
		}
		if got := swEntityID(t, body); got != entityID {
			t.Fatalf("%s: JoinGame entity id = %d, want %d", what, got, entityID)
		}
	}
	join("first server", 1001)
	player, _ := p.Player(playerUUID).(*connectedPlayer)
	if player == nil {
		t.Fatal("player is not registered")
	}
	// The client has its JoinGame a moment before Gate is done with the join.
	require.Eventually(t, func() bool {
		return player.connectedServer() != nil && player.connectionInFlight() == nil
	}, 5*time.Second, time.Millisecond)

	if kick {
		close(leave)
	} else {
		go player.CreateConnectionRequest(p.Server("hub")).ConnectWithIndication(context.Background())
	}
	if _, err := c.readUntil(idPlayCBStart, "play StartUpdate", 6*time.Second); err != nil {
		fatal("Gate did not send the client to its configuration", err)
	}
	if err := c.writeID(idPlaySBFinish); err != nil {
		t.Fatal(err)
	}
	c.state = state.Config
	close(clientAcked)
	join("next server", 1002)
}

type ackServer struct {
	addr string
	err  chan error
}

// ackBackend serves one connection with script. Closing it kicks the player.
func ackBackend(t *testing.T, script func(net.Conn) error) ackServer {
	t.Helper()
	ports, err := loopback.Default()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := ports.Listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	s := ackServer{addr: ln.Addr().String(), err: make(chan error, 1)}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		if err := script(conn); err != nil {
			s.err <- err
		}
		_ = conn.Close()
	}()
	return s
}

func ackBackendLogin(conn net.Conn, id uuid.UUID, name string) error {
	_, _, _ = ctReadPacket(conn) // handshake
	_, _, _ = ctReadPacket(conn) // login start
	if err := swWriteCB(conn, swProtocol.Protocol, state.Login, &packet.ServerLoginSuccess{UUID: id, Username: name}); err != nil {
		return err
	}
	_, err := swReadBackend(conn, 5*time.Second, "LoginAcknowledged", nil, 0x03)
	return err
}

func ackBackendJoin(conn net.Conn, idFinish, entityID int) error {
	if err := swWriteCB(conn, swProtocol.Protocol, state.Config, &configpkt.FinishedUpdate{}); err != nil {
		return err
	}
	if _, err := swReadBackend(conn, 5*time.Second, "config FinishedUpdate", nil, idFinish); err != nil {
		return err
	}
	return swWriteCB(conn, swProtocol.Protocol, state.Play, swJoinGame(entityID))
}

// ackStartProxy boots a real Gate proxy with the given servers, a
// moxy-like KickedFromServerEvent listener that redirects a kicked player to
// "hub", and returns the dialled client connection handed to Gate through the
// non-passthrough Connect tunnel ingress wrapper.
func ackStartProxy(
	t *testing.T,
	servers map[string]string,
	try []string,
	connectionTimeout time.Duration,
	clientUUID uuid.UUID,
	clientName string,
) (*Proxy, *logCapture, net.Conn) {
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

	ports, err := loopback.Default()
	if err != nil {
		t.Fatal(err)
	}
	clientLn, err := ports.Listen()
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
	return p, logs, clientConn
}
