package proxy

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/robinbraemer/event"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	configpkt "go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

// These tests pin Gate's behaviour for a backend connection that stays OPEN and
// performs a proxy-style server switch, the shape a Connect tunnel session has:
// the edge holds ONE backend connection to the customer's Velocity (the tunnel),
// so when a player runs /server inside Velocity the switch's configuration cycle
// and second JoinGame both arrive on that already-established connection.
//
// Wire shape scripted below (protocol 777 / MC 26.3, uncompressed frames):
//
//	initial join: LoginSuccess -> LoginAcknowledged -> config FinishedUpdate ->
//	              JoinGame #1
//	server switch: PLAY StartUpdate -> client ACK (play-state FinishedUpdate) ->
//	               config FinishedUpdate -> client config FinishedUpdate ->
//	               JoinGame #2 -> KeepAlive
//
// The product outcome asserted is what the client actually receives: the switch
// completes (client receives config FinishedUpdate, then JoinGame #2, then a
// following play packet) and the client connection stays open. Every packet the
// proxy sends to the client is also validated against the client's current
// protocol state exactly as the vanilla client's decoder does - an id unknown in
// the client's state is the real client's
// "Internal Exception: io.netty.handler.codec.DecoderException: Received
// unknown packet id N" failure.

var swProtocol = version.Minecraft_26_3 // protocol 777, the protocol in the report

// swWriteCB encodes p as a clientbound packet of the given protocol/state and
// writes it as an uncompressed frame, so the bytes on the wire are what a real
// backend server (or proxy behind Gate) sends.
func swWriteCB(w io.Writer, protocol proto.Protocol, st *state.Registry, p proto.Packet) error {
	reg := state.FromDirection(proto.ClientBound, st, protocol)
	id, ok := reg.PacketID(p)
	if !ok {
		return fmt.Errorf("no clientbound %s id for %T at protocol %d", st.State, p, protocol)
	}
	var body bytes.Buffer
	if err := p.Encode(&proto.PacketContext{
		Direction: proto.ClientBound,
		Protocol:  protocol,
	}, &body); err != nil {
		return err
	}
	var frame bytes.Buffer
	util.PanicWriter(&frame).VarInt(int(id))
	frame.Write(body.Bytes())
	return ctWriteFrame(w, frame.Bytes())
}

// swID returns the clientbound packet id of packet type p in state st.
func swID(t *testing.T, protocol proto.Protocol, st *state.Registry, p proto.Packet) int {
	t.Helper()
	reg := state.FromDirection(proto.ClientBound, st, protocol)
	id, ok := reg.PacketID(p)
	if !ok {
		t.Fatalf("no clientbound %s id for %T at protocol %d", st.State, p, protocol)
	}
	return int(id)
}

// swServerBoundID returns the serverbound packet id of packet type p in state st.
func swServerBoundID(t *testing.T, protocol proto.Protocol, st *state.Registry, p proto.Packet) int {
	t.Helper()
	reg := state.FromDirection(proto.ServerBound, st, protocol)
	id, ok := reg.PacketID(p)
	if !ok {
		t.Fatalf("no serverbound %s id for %T at protocol %d", st.State, p, protocol)
	}
	return int(id)
}

func swKnown(protocol proto.Protocol, st *state.Registry, dir proto.Direction, id int) bool {
	reg := state.FromDirection(dir, st, protocol)
	_, ok := reg.PacketIDs[proto.PacketID(id)]
	return ok
}

func swJoinGame(entityID int) *packet.JoinGame {
	levelName := "minecraft:overworld"
	return &packet.JoinGame{
		EntityID:           entityID,
		Gamemode:           1,
		PreviousGamemode:   -1,
		LevelNames:         []string{levelName},
		MaxPlayers:         20,
		ViewDistance:       8,
		SimulationDistance: 8,
		DimensionInfo:      &packet.DimensionInfo{RegistryIdentifier: levelName, LevelName: &levelName},
	}
}

// swClient is the scripted 26.3 client. It mirrors the vanilla client's state
// machine and decodes every packet the proxy sends it against the registry of
// the state the client believes it is in.
type swClient struct {
	t        *testing.T
	conn     net.Conn
	protocol proto.Protocol
	state    *state.Registry
	seq      []string
	start    time.Time
	logf     func(string, ...any)
}

func (c *swClient) writeID(id int) error {
	var frame bytes.Buffer
	util.PanicWriter(&frame).VarInt(id)
	return ctWriteFrame(c.conn, frame.Bytes())
}

// read waits for the next packet, validating it against the client's state.
func (c *swClient) read(timeout time.Duration) (int, []byte, error) {
	var id int
	var body []byte
	// The deadline is cleared afterwards so a slow phase cannot poison a later
	// read (SetReadDeadline applies to the socket, not the frame).
	_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
	id, body, err := ctReadPacket(c.conn)
	if err != nil {
		return 0, nil, err
	}
	_ = c.conn.SetReadDeadline(time.Time{})
	if c.logf != nil {
		c.logf("CLIENT t=%dms recv state=%v id=0x%02x len=%d", time.Since(c.start).Milliseconds(), c.state.State, id, len(body))
	}
	if !swKnown(c.protocol, c.state, proto.ClientBound, id) {
		c.t.Logf("client in %v received unknown clientbound packet id %d (0x%02x); previous trace: %v",
			c.state.State, id, id, c.seq)
		return id, body, fmt.Errorf("client state=%v: Received unknown packet id %d (0x%02x) (DecoderException)", c.state.State, id, id)
	}
	c.seq = append(c.seq, fmt.Sprintf("%v:0x%02x", c.state.State, id))
	return id, body, nil
}

// readUntil skips packets of other (known) ids in the client's current state
// until one with id want arrives.
func (c *swClient) readUntil(want int, what string, timeout time.Duration) ([]byte, error) {
	deadline := time.Now().Add(timeout)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			return nil, fmt.Errorf("timed out after %s waiting for %s (0x%02x) in state %v; saw %v",
				timeout, what, want, c.state.State, c.seq)
		}
		id, body, err := c.read(remain)
		if err != nil {
			return nil, fmt.Errorf("waiting for %s (0x%02x): %w; trace %v", what, want, err, c.seq)
		}
		if id == want {
			return body, nil
		}
	}
}

func swEntityID(t *testing.T, body []byte) int {
	t.Helper()
	id, err := util.ReadInt(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("decode JoinGame entity id: %v", err)
	}
	return id
}

// swReadBackend reads the backend socket until an id in wantIDs arrives. While
// waiting it tolerates any traffic the proxy initiates (keepalives, settings).
func swReadBackend(conn net.Conn, timeout time.Duration, what string, logf func(string, ...any), wantIDs ...int) (int, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	for {
		id, _, err := ctReadPacket(conn)
		if err != nil {
			return 0, fmt.Errorf("backend waiting for %s: %w", what, err)
		}
		if logf != nil {
			logf("BACKEND recv id=0x%02x (waiting for %s)", id, what)
		}
		for _, want := range wantIDs {
			if id == want {
				return id, nil
			}
		}
	}
}

// swStartProxy boots a real Gate proxy with a single backend at backendAddr and
// returns a dialled client connection that is handed to Gate through the
// non-passthrough Connect tunnel ingress wrapper.
func swStartProxy(t *testing.T, backendAddr string, playerUUID uuid.UUID, playerName string) net.Conn {
	t.Helper()

	proxyCfg := config.DefaultConfig
	proxyCfg.OnlineMode = true // the tunnel-supplied profile must replace proxy-side auth
	proxyCfg.Forwarding.Mode = config.NoneForwardingMode
	proxyCfg.Compression.Threshold = -1
	proxyCfg.Servers = map[string]string{"lobby": backendAddr}
	proxyCfg.Try = []string{"lobby"}

	var (
		logMu   sync.Mutex
		logDone bool
	)
	t.Cleanup(func() {
		logMu.Lock()
		logDone = true
		logMu.Unlock()
	})
	log := funcr.New(func(prefix, args string) {
		logMu.Lock()
		defer logMu.Unlock()
		if !logDone {
			t.Logf("PROXY: %s %s", prefix, args)
		}
	}, funcr.Options{Verbosity: 1})

	p, err := New(Options{Config: &proxyCfg, EventMgr: event.New()})
	if err != nil {
		t.Fatalf("proxy New: %v", err)
	}
	p.log = log
	if err := p.init(); err != nil {
		t.Fatalf("proxy init: %v", err)
	}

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
		gp:   &profile.GameProfile{ID: playerUUID, Name: playerName},
	})
	t.Cleanup(func() { _ = clientConn.Close() })
	return clientConn
}

func swClientLogin(t *testing.T, conn net.Conn, protocol proto.Protocol, playerUUID uuid.UUID, playerName string) *swClient {
	t.Helper()

	c := &swClient{
		t:        t,
		conn:     conn,
		protocol: protocol,
		state:    state.Login,
	}

	var hs bytes.Buffer
	hw := util.PanicWriter(&hs)
	hw.VarInt(0x00)
	hw.VarInt(int(protocol))
	hw.String("survival.example.net")
	_ = util.WriteUint16(&hs, 25565)
	hw.VarInt(2) // login intent
	if err := ctWriteFrame(conn, hs.Bytes()); err != nil {
		t.Fatalf("client handshake: %v", err)
	}

	var ls bytes.Buffer
	lw := util.PanicWriter(&ls)
	lw.VarInt(0x00) // Login.ServerBound ServerLogin
	lw.String(playerName)
	_ = util.WriteUUID(&ls, playerUUID)
	if err := ctWriteFrame(conn, ls.Bytes()); err != nil {
		t.Fatalf("client login start: %v", err)
	}

	id, _, err := c.read(5 * time.Second)
	if err != nil {
		t.Fatalf("client: read login response: %v", err)
	}
	if id != 0x02 {
		t.Fatalf("client: login response id = 0x%02x, want 0x02 ServerLoginSuccess (0x01 also means the tunnel profile was ignored)", id)
	}
	if err := c.writeID(0x03); err != nil { // LoginAcknowledged
		t.Fatalf("client LoginAcknowledged: %v", err)
	}
	c.state = state.Config
	return c
}

// TestConnectTunnelBackendSwitchCompletes is the RED/GREEN regression test for
// a proxy-style /server switch arriving on a reused Connect-tunnel backend
// connection. It fails on Gate v0.84.14 (the switch's config FinishedUpdate and
// the second JoinGame are dropped as "duplicates") and passes on v0.83.3.
func TestConnectTunnelBackendSwitchCompletes(t *testing.T) {
	protocol := swProtocol.Protocol
	const (
		playerName = "Sw1tch"
		keepAlive  = int64(0x5eed)
	)

	playerUUID := uuid.New()
	backendLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("backend listen: %v", err)
	}
	defer backendLn.Close()

	idCfgCBFinish := swID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	idCfgSBFinish := swServerBoundID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	idPlayCBStart := swID(t, protocol, state.Play, &configpkt.StartUpdate{})
	idPlaySBFinish := swServerBoundID(t, protocol, state.Play, &configpkt.FinishedUpdate{})
	idPlayCBJoin := swID(t, protocol, state.Play, &packet.JoinGame{})
	idPlayCBKeepAlive := swID(t, protocol, state.Play, &packet.KeepAlive{})
	t.Logf("protocol %d ids: cfgCBFinish=0x%02x cfgSBFinish=0x%02x playCBStart=0x%02x playSBFinish=0x%02x playCBJoin=0x%02x playCBKeepAlive=0x%02x",
		protocol, idCfgCBFinish, idCfgSBFinish, idPlayCBStart, idPlaySBFinish, idPlayCBJoin, idPlayCBKeepAlive)

	// startSwitch is closed by the client once it has received JoinGame #1, so
	// the backend's switch sequence starts from a fully established session.
	startSwitch := make(chan struct{})
	backendRes := make(chan error, 1)
	// finish keeps the scripted backend socket open until the client
	// assertions are done: closing a socket with unread inbound data (Gate sends
	// its own packets to a backend) raises a reset that can discard the last
	// written packets before the client reads them (seen on Windows CI).
	finish := make(chan struct{})
	var finishOnce sync.Once
	release := func() { finishOnce.Do(func() { close(finish) }) }
	t.Cleanup(release)
	t.Cleanup(func() {
		select {
		case err := <-backendRes:
			if err != nil {
				t.Logf("backend goroutine ended with: %v", err)
			}
		case <-time.After(200 * time.Millisecond):
		}
	})

	var (
		traceMu   sync.Mutex
		traceDone bool
	)
	t.Cleanup(func() {
		traceMu.Lock()
		traceDone = true
		traceMu.Unlock()
	})
	start := time.Now()
	logf := func(format string, args ...any) {
		traceMu.Lock()
		defer traceMu.Unlock()
		if !traceDone {
			t.Logf("t=%dms %s", time.Since(start).Milliseconds(), fmt.Sprintf(format, args...))
		}
	}

	go func() {
		conn, err := backendLn.Accept()
		if err != nil {
			backendRes <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(25 * time.Second))

		// --- initial backend login ---
		if _, _, err := ctReadPacket(conn); err != nil {
			backendRes <- fmt.Errorf("read handshake: %w", err)
			return
		}
		if _, _, err := ctReadPacket(conn); err != nil {
			backendRes <- fmt.Errorf("read server login: %w", err)
			return
		}
		if err := swWriteCB(conn, protocol, state.Login, &packet.ServerLoginSuccess{
			UUID:     playerUUID,
			Username: playerName,
		}); err != nil {
			backendRes <- fmt.Errorf("write login success: %w", err)
			return
		}
		logf("BACKEND wrote LoginSuccess")
		if id, err := swReadBackend(conn, 5*time.Second, "login acknowledged", logf, 0x03); err != nil {
			backendRes <- err
			return
		} else if id != 0x03 {
			backendRes <- fmt.Errorf("expected LoginAcknowledged 0x03, got 0x%02x", id)
			return
		}

		// --- initial configuration phase finishes ---
		if err := swWriteCB(conn, protocol, state.Config, &configpkt.FinishedUpdate{}); err != nil {
			backendRes <- fmt.Errorf("write config FinishedUpdate: %w", err)
			return
		}
		logf("BACKEND wrote config FinishedUpdate")
		if _, err := swReadBackend(conn, 5*time.Second, "initial serverbound config FinishedUpdate", logf, idCfgSBFinish); err != nil {
			backendRes <- err
			return
		}
		if err := swWriteCB(conn, protocol, state.Play, swJoinGame(1001)); err != nil {
			backendRes <- fmt.Errorf("write JoinGame #1: %w", err)
			return
		}
		logf("BACKEND wrote JoinGame #1")

		// --- wait for the client to confirm it is in PLAY ---
		select {
		case <-startSwitch:
		case <-time.After(10 * time.Second):
			backendRes <- fmt.Errorf("client never reached PLAY for the initial join")
			return
		}

		// --- Velocity-style /server switch on the SAME backend connection ---
		if err := swWriteCB(conn, protocol, state.Play, &configpkt.StartUpdate{}); err != nil {
			backendRes <- fmt.Errorf("write StartUpdate: %w", err)
			return
		}
		logf("BACKEND wrote play StartUpdate")
		// The client answers with the play-state ServerboundConfigurationAcknowledged,
		// relayed by Gate to the backend (still encoded in PLAY state).
		if _, err := swReadBackend(conn, 5*time.Second, "serverbound config acknowledged (play-state FinishedUpdate)", logf, idPlaySBFinish); err != nil {
			backendRes <- err
			return
		}
		// New server's configuration ends; the backend sends FinishConfiguration.
		if err := swWriteCB(conn, protocol, state.Config, &configpkt.FinishedUpdate{}); err != nil {
			backendRes <- fmt.Errorf("write switch config FinishedUpdate: %w", err)
			return
		}
		logf("BACKEND wrote switch config FinishedUpdate")
		// Gate must relay the client's serverbound FinishedUpdate ACK.
		if _, err := swReadBackend(conn, 5*time.Second, "switch serverbound config FinishedUpdate", logf, idCfgSBFinish); err != nil {
			backendRes <- err
			return
		}
		// The new server's JoinGame on the reused connection.
		if err := swWriteCB(conn, protocol, state.Play, swJoinGame(2002)); err != nil {
			backendRes <- fmt.Errorf("write JoinGame #2: %w", err)
			return
		}
		logf("BACKEND wrote JoinGame #2")
		// A following play packet proves the session is still fully wired.
		if err := swWriteCB(conn, protocol, state.Play, &packet.KeepAlive{RandomID: keepAlive}); err != nil {
			backendRes <- fmt.Errorf("write KeepAlive: %w", err)
			return
		}
		logf("BACKEND wrote KeepAlive")
		backendRes <- nil
		<-finish
	}()

	clientConn := swStartProxy(t, backendLn.Addr().String(), playerUUID, playerName)
	c := swClientLogin(t, clientConn, protocol, playerUUID, playerName)
	c.logf = logf
	c.start = start

	// Initial join: the client receives the config FinishConfiguration, answers
	// it and enters PLAY, then receives JoinGame #1.
	if _, err := c.readUntil(idCfgCBFinish, "initial config FinishedUpdate", 8*time.Second); err != nil {
		t.Fatalf("initial join: %v", err)
	}
	if err := c.writeID(idCfgSBFinish); err != nil {
		t.Fatalf("client config FinishedUpdate ACK: %v", err)
	}
	c.state = state.Play
	join1, err := c.readUntil(idPlayCBJoin, "JoinGame #1", 8*time.Second)
	if err != nil {
		t.Fatalf("initial join: %v", err)
	}
	if got := swEntityID(t, join1); got != 1001 {
		t.Fatalf("JoinGame #1 entity id = %d, want 1001", got)
	}
	close(startSwitch)

	// Switch: Gate switches the client into CONFIGURATION and sends StartUpdate
	// (as a play packet). The client acknowledges and enters CONFIG.
	if _, err := c.readUntil(idPlayCBStart, "play StartUpdate", 8*time.Second); err != nil {
		t.Fatalf("switch: %v", err)
	}
	if err := c.writeID(idPlaySBFinish); err != nil {
		t.Fatalf("client play-state FinishedUpdate ACK: %v", err)
	}
	c.state = state.Config
	// The switch's configuration must end for the client.
	if _, err := c.readUntil(idCfgCBFinish, "switch config FinishedUpdate", 8*time.Second); err != nil {
		t.Fatalf("switch: the backend's configuration FinishedUpdate never reached the client: %v", err)
	}
	if err := c.writeID(idCfgSBFinish); err != nil {
		t.Fatalf("client switch config FinishedUpdate ACK: %v", err)
	}
	c.state = state.Play
	// The second server's JoinGame must reach the client on the reused connection.
	join2, err := c.readUntil(idPlayCBJoin, "JoinGame #2", 8*time.Second)
	if err != nil {
		t.Fatalf("switch: the second JoinGame never reached the client: %v", err)
	}
	if got := swEntityID(t, join2); got != 2002 {
		t.Fatalf("JoinGame #2 entity id = %d, want 2002", got)
	}
	// And the session keeps carrying play traffic.
	if _, err := c.readUntil(idPlayCBKeepAlive, "keepalive after switch", 8*time.Second); err != nil {
		t.Fatalf("switch: session did not carry play traffic after the switch: %v", err)
	}

	if err := <-backendRes; err != nil {
		t.Fatalf("backend: %v", err)
	}
	release()
	t.Logf("switch completed; client trace: %v", c.seq)
}

// TestConnectTunnelBackendSpuriousJoinGameIsNotForwarded is the control arm for
// TestConnectTunnelBackendSwitchCompletes: same scripted peer and wire, one
// variable different - the backend sends a second JoinGame mid-play WITHOUT any
// reconfiguration cycle in between. That JoinGame is a duplicate (Gate's own
// ownership invariant, PR #1442) and must never reach the client, while the
// legitimate switch that follows it must still complete.
func TestConnectTunnelBackendSpuriousJoinGameIsNotForwarded(t *testing.T) {
	protocol := swProtocol.Protocol
	const (
		playerName = "Sw2tch"
		keepAlive  = int64(0xbeef)
	)
	playerUUID := uuid.New()

	backendLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("backend listen: %v", err)
	}
	defer backendLn.Close()

	idCfgCBFinish := swID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	idCfgSBFinish := swServerBoundID(t, protocol, state.Config, &configpkt.FinishedUpdate{})
	idPlayCBStart := swID(t, protocol, state.Play, &configpkt.StartUpdate{})
	idPlaySBFinish := swServerBoundID(t, protocol, state.Play, &configpkt.FinishedUpdate{})
	idPlayCBJoin := swID(t, protocol, state.Play, &packet.JoinGame{})
	idPlayCBKeepAlive := swID(t, protocol, state.Play, &packet.KeepAlive{})

	startSwitch := make(chan struct{})
	backendRes := make(chan error, 1)
	// finish keeps the scripted backend socket open until the client
	// assertions are done: closing a socket with unread inbound data (Gate sends
	// its own packets to a backend) raises a reset that can discard the last
	// written packets before the client reads them (seen on Windows CI).
	finish := make(chan struct{})
	var finishOnce sync.Once
	release := func() { finishOnce.Do(func() { close(finish) }) }
	t.Cleanup(release)

	go func() {
		conn, err := backendLn.Accept()
		if err != nil {
			backendRes <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(25 * time.Second))
		if _, _, err := ctReadPacket(conn); err != nil {
			backendRes <- fmt.Errorf("read handshake: %w", err)
			return
		}
		if _, _, err := ctReadPacket(conn); err != nil {
			backendRes <- fmt.Errorf("read server login: %w", err)
			return
		}
		if err := swWriteCB(conn, protocol, state.Login, &packet.ServerLoginSuccess{
			UUID: playerUUID, Username: playerName,
		}); err != nil {
			backendRes <- err
			return
		}
		if _, err := swReadBackend(conn, 5*time.Second, "login acknowledged", nil, 0x03); err != nil {
			backendRes <- err
			return
		}
		if err := swWriteCB(conn, protocol, state.Config, &configpkt.FinishedUpdate{}); err != nil {
			backendRes <- err
			return
		}
		if _, err := swReadBackend(conn, 5*time.Second, "initial config FinishedUpdate", nil, idCfgSBFinish); err != nil {
			backendRes <- err
			return
		}
		if err := swWriteCB(conn, protocol, state.Play, swJoinGame(1001)); err != nil {
			backendRes <- err
			return
		}
		select {
		case <-startSwitch:
		case <-time.After(10 * time.Second):
			backendRes <- fmt.Errorf("client never reached PLAY for the initial join")
			return
		}

		// The duplicate: a second JoinGame with no reconfiguration cycle.
		if err := swWriteCB(conn, protocol, state.Play, swJoinGame(5555)); err != nil {
			backendRes <- err
			return
		}
		time.Sleep(200 * time.Millisecond)

		// Then the legitimate proxy-style switch on the same connection.
		if err := swWriteCB(conn, protocol, state.Play, &configpkt.StartUpdate{}); err != nil {
			backendRes <- err
			return
		}
		if _, err := swReadBackend(conn, 5*time.Second, "play-state config acknowledged", nil, idPlaySBFinish); err != nil {
			backendRes <- err
			return
		}
		if err := swWriteCB(conn, protocol, state.Config, &configpkt.FinishedUpdate{}); err != nil {
			backendRes <- err
			return
		}
		if _, err := swReadBackend(conn, 5*time.Second, "switch config FinishedUpdate", nil, idCfgSBFinish); err != nil {
			backendRes <- err
			return
		}
		if err := swWriteCB(conn, protocol, state.Play, swJoinGame(2002)); err != nil {
			backendRes <- err
			return
		}
		if err := swWriteCB(conn, protocol, state.Play, &packet.KeepAlive{RandomID: keepAlive}); err != nil {
			backendRes <- err
			return
		}
		backendRes <- nil
		<-finish
	}()

	clientConn := swStartProxy(t, backendLn.Addr().String(), playerUUID, playerName)
	c := swClientLogin(t, clientConn, protocol, playerUUID, playerName)

	if _, err := c.readUntil(idCfgCBFinish, "initial config FinishedUpdate", 8*time.Second); err != nil {
		t.Fatalf("initial join: %v", err)
	}
	if err := c.writeID(idCfgSBFinish); err != nil {
		t.Fatalf("client config ACK: %v", err)
	}
	c.state = state.Play
	join1, err := c.readUntil(idPlayCBJoin, "JoinGame #1", 8*time.Second)
	if err != nil {
		t.Fatalf("initial join: %v", err)
	}
	if got := swEntityID(t, join1); got != 1001 {
		t.Fatalf("JoinGame #1 entity id = %d, want 1001", got)
	}
	close(startSwitch)

	// Until StartUpdate arrives no JoinGame may reach the client: the backend's
	// mid-play duplicate must have been dropped.
	deadline := time.Now().Add(8 * time.Second)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			t.Fatalf("timed out waiting for play StartUpdate; trace %v", c.seq)
		}
		id, body, err := c.read(remain)
		if err != nil {
			t.Fatalf("waiting for play StartUpdate: %v; trace %v", err, c.seq)
		}
		if id == idPlayCBJoin {
			t.Fatalf("duplicate JoinGame from backend was forwarded to the client mid-play (entity id %d)", swEntityID(t, body))
		}
		if id == idPlayCBStart {
			break
		}
	}
	if err := c.writeID(idPlaySBFinish); err != nil {
		t.Fatalf("client play-state FinishedUpdate ACK: %v", err)
	}
	c.state = state.Config
	if _, err := c.readUntil(idCfgCBFinish, "switch config FinishedUpdate", 8*time.Second); err != nil {
		t.Fatalf("switch: %v", err)
	}
	if err := c.writeID(idCfgSBFinish); err != nil {
		t.Fatalf("client switch config ACK: %v", err)
	}
	c.state = state.Play
	join2, err := c.readUntil(idPlayCBJoin, "JoinGame #2", 8*time.Second)
	if err != nil {
		t.Fatalf("switch: the switch's JoinGame never reached the client: %v", err)
	}
	if got := swEntityID(t, join2); got != 2002 {
		t.Fatalf("JoinGame #2 entity id = %d, want 2002", got)
	}
	if _, err := c.readUntil(idPlayCBKeepAlive, "keepalive after switch", 8*time.Second); err != nil {
		t.Fatalf("switch: no play traffic after the switch: %v", err)
	}
	if err := <-backendRes; err != nil {
		t.Fatalf("backend: %v", err)
	}
	release()
	t.Logf("duplicate dropped and switch completed; client trace: %v", c.seq)
}
