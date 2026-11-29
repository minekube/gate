package proxy

import (
	"bytes"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/robinbraemer/event"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	configpkt "go.minekube.com/gate/pkg/edition/java/proto/packet/config"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/util/configutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

// A player reading the Code of Conduct screen is not a stalled connection:
// Paper's ServerCodeOfConductConfigurationTask blocks the backend CONFIGURATION
// task chain until the client's ServerboundAcceptCodeOfConduct arrives, and that
// arrives at human speed. Gate used to arm the same fixed idle budget (config
// readTimeout) on the player connection and on the backend connection, so a
// legitimate join was reaped while the player read: the backend leg closed at
// 30.019s, the join was reported as "could not connect player to server", and
// the initial-join failover moved the player to the next server in try: (their
// limbo). The configuration state now arms configReadTimeout on both legs.
//
// Three arms. The reported case is the first one, with the shipped budgets: the
// player reads the screen for longer than readTimeout. The second covers the
// same class with short budgets so CI does not pay 33s to exercise it. The third
// is the control that keeps the exemption honest: the configuration budget is
// still a budget, so a wait that exceeds it reaps the join (and the player is
// handed to try: next, which is the failure this change is about).
func TestCodeOfConductScreenSurvivesIdleReadTimeout(t *testing.T) {
	for _, tc := range []struct {
		name string
		// readTimeout is the state-independent idle budget.
		readTimeout time.Duration
		// configReadTimeout overrides the shipped configuration-phase budget;
		// zero keeps the shipped default.
		configReadTimeout time.Duration
		waitOnCoc         time.Duration
		wantPass          bool
	}{
		{name: "shipped_defaults", readTimeout: 30 * time.Second, waitOnCoc: 33 * time.Second, wantPass: true},
		{name: "short_budgets", readTimeout: 500 * time.Millisecond, configReadTimeout: 3 * time.Second, waitOnCoc: 2 * time.Second, wantPass: true},
		{name: "config_budget_still_reaps", readTimeout: 30 * time.Second, configReadTimeout: time.Second, waitOnCoc: 3 * time.Second, wantPass: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runCocIdleBudget(t, tc.readTimeout, tc.configReadTimeout, tc.waitOnCoc, tc.wantPass)
		})
	}
}

func runCocIdleBudget(t *testing.T, readTimeout, configReadTimeout, waitOnCoc time.Duration, wantPass bool) {
	backendA, addrA := newCocBackend(t, "main")
	backendB, addrB := newCocBackend(t, "limbo")

	cfg := config.DefaultConfig
	cfg.OnlineMode = true // tunnel-supplied profile replaces proxy-side auth
	cfg.Forwarding.Mode = config.NoneForwardingMode
	cfg.Compression.Threshold = -1
	cfg.ReadTimeout = configutil.Duration(readTimeout)
	if configReadTimeout > 0 {
		cfg.ConfigReadTimeout = configutil.Duration(configReadTimeout)
	}
	cfg.ConnectionTimeout = configutil.Duration(30 * time.Second)
	cfg.Servers = map[string]string{"main": addrA, "limbo": addrB}
	cfg.Try = []string{"main", "limbo"}

	log := funcr.New(func(prefix, args string) {
		t.Logf("PROXY: %s %s", prefix, args)
	}, funcr.Options{Verbosity: 1})

	p, err := New(Options{Config: &cfg, EventMgr: event.New()})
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
	defer clientConn.Close()
	proxySide, err := clientLn.Accept()
	clientLn.Close()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}

	playerID := uuid.New()
	go p.HandleConn(&ctTunnelConn{
		Conn: proxySide,
		gp:   &profile.GameProfile{ID: playerID, Name: "CocPlayer"},
	})

	_ = clientConn.SetDeadline(time.Now().Add(waitOnCoc + 45*time.Second))

	// Handshake + login start.
	var hs bytes.Buffer
	hw := util.PanicWriter(&hs)
	hw.VarInt(0x00)
	hw.VarInt(int(ctProtocol.Protocol))
	hw.String("coc.example.net")
	_ = util.WriteUint16(&hs, 25565)
	hw.VarInt(2)
	if err := ctWriteFrame(clientConn, hs.Bytes()); err != nil {
		t.Fatalf("client handshake: %v", err)
	}
	var ls bytes.Buffer
	lw := util.PanicWriter(&ls)
	lw.VarInt(0x00)
	lw.String("CocPlayer")
	_ = util.WriteUUID(&ls, playerID)
	if err := ctWriteFrame(clientConn, ls.Bytes()); err != nil {
		t.Fatalf("client login start: %v", err)
	}

	id, _, err := ctReadPacket(clientConn)
	if err != nil {
		t.Fatalf("client: read login response: %v", err)
	}
	if id != 0x02 {
		t.Fatalf("client: login response 0x%02x, want 0x02 ServerLoginSuccess", id)
	}
	if err := ctWriteFrame(clientConn, []byte{0x03}); err != nil {
		t.Fatalf("client LoginAcknowledged: %v", err)
	}

	// Wait for the CoC screen.
	sawCoc := false
	deadline := time.Now().Add(20 * time.Second)
	for !sawCoc {
		if time.Now().After(deadline) {
			t.Fatalf("client never received the Code of Conduct packet")
		}
		id, _, err := ctReadPacket(clientConn)
		if err != nil {
			t.Fatalf("client: read while waiting for CoC: %v", err)
		}
		if id == 0x13 { // CONFIG clientbound CodeOfConduct, protocol 773
			sawCoc = true
		}
	}

	// The player reads the text. Nothing is sent by either side while Paper's
	// configuration task chain waits for the accept.
	time.Sleep(waitOnCoc)

	// Accept.
	acceptErr := ctWriteFrame(clientConn, []byte{0x09})

	// The join must complete: backend CONFIG finished and the client received
	// FinishedUpdate, and the player must not have been handed to try: next.
	sawFinish := false
	var readErr error
	deadline = time.Now().Add(20 * time.Second)
	for !sawFinish && readErr == nil {
		if time.Now().After(deadline) {
			readErr = fmt.Errorf("no FinishedUpdate within 20s")
			break
		}
		var pid int
		pid, _, readErr = ctReadPacket(clientConn)
		if readErr == nil && pid == 0x03 { // CONFIG clientbound FinishedUpdate
			sawFinish = true
		}
	}

	passed := acceptErr == nil && sawFinish && !backendB.connected.Load() && backendA.accepted.Load()
	t.Logf("result: passed=%v acceptErr=%v readErr=%v mainAccepted=%v limboConnected=%v",
		passed, acceptErr, readErr, backendA.accepted.Load(), backendB.connected.Load())
	if passed != wantPass {
		if wantPass {
			t.Fatalf("join was reaped while the player read the CoC: readErr=%v (main accepted=%v, limbo connected=%v)",
				readErr, backendA.accepted.Load(), backendB.connected.Load())
		}
		t.Fatalf("expected the join to be reaped with readTimeout=%s, but it completed (acceptErr=%v readErr=%v)",
			readTimeout, acceptErr, readErr)
	}
	if sawFinish {
		// Ack the finish so the proxy completes the CONFIG switch.
		_ = ctWriteFrame(clientConn, []byte{0x03})
	}
}

type cocBackend struct {
	accepted  atomic.Bool
	connected atomic.Bool
}

// newCocBackend starts a Paper-shaped CONFIG peer: login success, then a Code
// of Conduct packet, then silence until the client accepts.
func newCocBackend(t *testing.T, name string) (*cocBackend, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("%s listen: %v", name, err)
	}
	t.Cleanup(func() { ln.Close() })
	b := &cocBackend{}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			b.connected.Store(true)
			go b.serve(t, name, conn)
		}
	}()
	return b, ln.Addr().String()
}

func (b *cocBackend) serve(t *testing.T, name string, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Minute))
	if _, _, err := ctReadPacket(conn); err != nil { // handshake
		return
	}
	if _, _, err := ctReadPacket(conn); err != nil { // server login
		return
	}
	if err := ctWritePacket(conn, 0x02, &packet.ServerLoginSuccess{
		UUID:     uuid.New(),
		Username: "CocPlayer",
	}); err != nil {
		return
	}
	id, _, err := ctReadPacket(conn) // login acknowledged
	if err != nil || id != 0x03 {
		return
	}
	// The Code of Conduct screen, then silence like Paper's blocked task chain.
	if err := ctWritePacket(conn, 0x13, &configpkt.CodeOfConductPacket{
		Data: []byte{0x0a, 0x03, 'c', 'o', 'c'},
	}); err != nil {
		return
	}
	for {
		id, _, err := ctReadPacket(conn)
		if err != nil {
			return
		}
		if id == 0x09 { // ServerboundAcceptCodeOfConduct
			b.accepted.Store(true)
			// Finish CONFIGURATION as Paper does once the accept lands.
			_ = ctWritePacket(conn, 0x03, &configpkt.FinishedUpdate{})
			t.Logf("backend %s: accept received, sent FinishedUpdate", name)
			return
		}
	}
}
