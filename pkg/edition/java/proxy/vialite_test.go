//go:build !musl

package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"

	"go.minekube.com/gate/pkg/edition/java/auth"
	"go.minekube.com/gate/pkg/edition/java/config"
	liteconfig "go.minekube.com/gate/pkg/edition/java/lite/config"
	javaversion "go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	vialite "go.minekube.com/vialite"
)

func TestViaServerInfoDialUsesTranslatedBackendAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			_ = conn.Close()
			close(accepted)
		}
	}()

	info := newViaServerInfo(
		NewServerInfo("lobby", mustParseAddr("127.0.0.1:25566")),
		&viaManagedRunner{server: &fakeVialiteServer{backends: map[string]string{"lobby": ln.Addr().String()}}},
	)
	dialer, ok := info.(ServerDialer)
	if !ok {
		t.Fatalf("ServerInfo = %T, want ServerDialer", info)
	}
	conn, err := dialer.Dial(context.Background(), nil)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	_ = conn.Close()

	select {
	case <-accepted:
	case <-time.After(time.Second):
		t.Fatal("translated backend address was not dialed")
	}
}

func TestProxyInitWrapsViaConfigServer(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]string{"lobby": "127.0.0.1:25566"},
		Via: config.Via{
			Enabled: true,
		},
		Lite: liteconfig.Config{Enabled: false},
	}
	authenticator, err := auth.New(auth.Options{})
	if err != nil {
		t.Fatalf("auth.New: %v", err)
	}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		authenticator: authenticator,
		via: &viaManagedRunner{
			cfg:            cfg,
			server:         &fakeVialiteServer{backends: map[string]string{"lobby": "127.0.0.1:25590"}},
			activeBackends: map[string]struct{}{"lobby": {}},
		},
	}

	if err := p.init(); err != nil {
		t.Fatalf("init: %v", err)
	}
	server := p.Server("lobby")
	if server == nil {
		t.Fatal("lobby server was not registered")
	}
	if _, ok := server.ServerInfo().(ServerDialer); !ok {
		t.Fatalf("ServerInfo = %T, want ServerDialer", server.ServerInfo())
	}
}

func TestProxyInitDoesNotWrapViaInLiteMode(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]string{"lobby": "127.0.0.1:25566"},
		Via: config.Via{
			Enabled: true,
		},
		Lite: liteconfig.Config{
			Enabled: true,
			Routes: []liteconfig.Route{{
				Host:    []string{"example.com"},
				Backend: []string{"127.0.0.1:25566"},
			}},
		},
	}
	authenticator, err := auth.New(auth.Options{})
	if err != nil {
		t.Fatalf("auth.New: %v", err)
	}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		authenticator: authenticator,
		via: &viaManagedRunner{
			cfg:            cfg,
			server:         &fakeVialiteServer{backends: map[string]string{"lobby": "127.0.0.1:25590"}},
			activeBackends: map[string]struct{}{"lobby": {}},
		},
	}

	if err := p.init(); err != nil {
		t.Fatalf("init: %v", err)
	}
	if server := p.Server("lobby"); server != nil {
		t.Fatalf("Lite mode registered classic server: %v", server)
	}
}

func TestProxyInitDoesNotWrapViaEnabledAfterStartup(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]string{"lobby": "127.0.0.1:25566"},
		Via: config.Via{
			Enabled: true,
		},
		Lite: liteconfig.Config{Enabled: false},
	}
	authenticator, err := auth.New(auth.Options{})
	if err != nil {
		t.Fatalf("auth.New: %v", err)
	}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		authenticator: authenticator,
		via:           &viaManagedRunner{cfg: cfg},
	}

	if err := p.init(); err != nil {
		t.Fatalf("init: %v", err)
	}
	server := p.Server("lobby")
	if server == nil {
		t.Fatal("lobby server was not registered")
	}
	if _, ok := server.ServerInfo().(ServerDialer); ok {
		t.Fatalf("ServerInfo = %T, did not want ServerDialer without active vialite", server.ServerInfo())
	}
}

func TestProxyRegisterAddsDynamicViaBackend(t *testing.T) {
	cfg := &config.Config{
		Forwarding: config.Forwarding{Mode: config.VelocityForwardingMode},
		Via:        config.Via{Enabled: true},
		Lite:       liteconfig.Config{Enabled: false},
	}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		via: &viaManagedRunner{
			cfg:             cfg,
			server:          &fakeVialiteServer{backends: map[string]string{}},
			activeBackends:  map[string]struct{}{},
			dynamicBackends: map[string]*viaDynamicBackend{},
		},
	}

	server, err := p.Register(NewServerInfo("connect-session-1", mustParseAddr("127.0.0.1:25566")))
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, ok := server.ServerInfo().(ServerDialer); !ok {
		t.Fatalf("ServerInfo = %T, want ServerDialer", server.ServerInfo())
	}
	fake := p.via.server.(*fakeVialiteServer)
	added := fake.added["connect-session-1"]
	if added.Address != "127.0.0.1:25566" || added.Forwarding != vialite.ForwardingVelocity {
		t.Fatalf("unexpected added backend: %#v", added)
	}
}

func TestProxyUnregisterRemovesDynamicViaBackend(t *testing.T) {
	cfg := &config.Config{
		Via:  config.Via{Enabled: true},
		Lite: liteconfig.Config{Enabled: false},
	}
	fake := &fakeVialiteServer{backends: map[string]string{}}
	info := NewServerInfo("connect-session-1", mustParseAddr("127.0.0.1:25566"))
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		via: &viaManagedRunner{
			cfg:             cfg,
			server:          fake,
			activeBackends:  map[string]struct{}{},
			dynamicBackends: map[string]*viaDynamicBackend{},
		},
	}

	if _, err := p.Register(info); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if !p.Unregister(info) {
		t.Fatal("Unregister returned false")
	}
	if !fake.removed["connect-session-1"] {
		t.Fatalf("dynamic backend was not removed: %#v", fake.removed)
	}
	if p.via.backendEnabled("connect-session-1") {
		t.Fatal("dynamic backend remained active after unregister")
	}
}

func TestProxyRegisterDynamicViaBackendPreservesServerDialer(t *testing.T) {
	cfg := &config.Config{
		Via:  config.Via{Enabled: true},
		Lite: liteconfig.Config{Enabled: false},
	}
	viaLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer viaLn.Close()
	fakeVia := &fakeVialiteServer{backends: map[string]string{}, viaAddr: viaLn.Addr().String()}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		via: &viaManagedRunner{
			cfg:             cfg,
			server:          fakeVia,
			activeBackends:  map[string]struct{}{},
			dynamicBackends: map[string]*viaDynamicBackend{},
		},
	}
	original := &fakeDynamicDialer{
		name:        "connect-session-1",
		addr:        mustParseAddr("127.0.0.1:25566"),
		connections: make(chan net.Conn, 1),
		dialed:      make(chan Player, 1),
	}

	server, err := p.Register(original)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	added := fakeVia.added["connect-session-1"]
	if added.Address == original.Addr().String() {
		t.Fatalf("via backend address = %q, want bridge address", added.Address)
	}

	viaAccepted := make(chan struct{})
	go func() {
		viaConn, err := viaLn.Accept()
		if err != nil {
			return
		}
		defer viaConn.Close()
		bridgeConn, err := net.Dial("tcp", added.Address)
		if err != nil {
			return
		}
		defer bridgeConn.Close()
		close(viaAccepted)
		go func() { _, _ = io.Copy(bridgeConn, viaConn) }()
		_, _ = io.Copy(viaConn, bridgeConn)
	}()

	dialCtx, cancelDial := context.WithCancel(context.Background())
	dialer := server.ServerInfo().(ServerDialer)
	conn, err := dialer.Dial(dialCtx, nil)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()
	cancelDial()
	select {
	case <-viaAccepted:
	case <-time.After(time.Second):
		t.Fatal("via listener was not dialed")
	}
	var backendConn net.Conn
	select {
	case backendConn = <-original.connections:
	case <-time.After(time.Second):
		t.Fatal("original ServerDialer was not used")
	}
	defer backendConn.Close()
	if _, err := conn.Write([]byte("x")); err != nil {
		t.Fatalf("write client: %v", err)
	}
	buf := make([]byte, 1)
	if _, err := backendConn.Read(buf); err != nil {
		t.Fatalf("backend read: %v", err)
	}
	if string(buf) != "x" {
		t.Fatalf("backend read %q, want x", string(buf))
	}
	if _, err := backendConn.Write([]byte("y")); err != nil {
		t.Fatalf("backend write: %v", err)
	}
	if _, err := conn.Read(buf); err != nil {
		t.Fatalf("client read: %v", err)
	}
	if string(buf) != "y" {
		t.Fatalf("client read %q, want y", string(buf))
	}
	select {
	case <-original.dialed:
	case <-time.After(time.Second):
		t.Fatal("original ServerDialer did not receive player context")
	}
}

func TestViaServerInfoDialCloseSkipsUnclaimedRequestOnRetry(t *testing.T) {
	viaLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer viaLn.Close()

	original := &fakeDynamicDialer{
		name:        "connect-session-1",
		addr:        mustParseAddr("127.0.0.1:25566"),
		connections: make(chan net.Conn, 2),
		dialed:      make(chan Player, 2),
	}
	bridge, err := newViaBackendBridge(original, original.Name(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()

	runner := &viaManagedRunner{
		server: &fakeVialiteServer{backends: map[string]string{original.Name(): viaLn.Addr().String()}},
		dynamicBackends: map[string]*viaDynamicBackend{
			original.Name(): {bridge: bridge},
		},
	}
	dialer := newViaServerInfo(original, runner).(ServerDialer)

	accepted := make(chan net.Conn, 2)
	go func() {
		for range 2 {
			conn, err := viaLn.Accept()
			if err != nil {
				return
			}
			accepted <- conn
		}
	}()

	firstPlayer := &connectedPlayer{}
	firstCtx, cancelFirst := context.WithCancel(context.Background())
	firstFrontend, err := dialer.Dial(firstCtx, firstPlayer)
	if err != nil {
		t.Fatal(err)
	}
	firstVia := <-accepted
	cancelFirst()
	_ = firstFrontend.Close()
	_ = firstVia.Close()

	secondPlayer := &connectedPlayer{}
	secondFrontend, err := dialer.Dial(context.Background(), secondPlayer)
	if err != nil {
		t.Fatal(err)
	}
	defer secondFrontend.Close()
	secondVia := <-accepted
	defer secondVia.Close()

	bridgeFrontend, err := net.Dial("tcp", bridge.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer bridgeFrontend.Close()

	select {
	case got := <-original.dialed:
		if got != secondPlayer {
			t.Fatalf("retry bridge dial used player %p, want current retry player %p", got, secondPlayer)
		}
	case <-time.After(time.Second):
		t.Fatal("bridge did not invoke supplied ServerDialer")
	}
}

func TestViaBackendBridgeClaimSurvivesRequestContextCancellation(t *testing.T) {
	original := &fakeDynamicDialer{
		name:        "connect-session-1",
		addr:        mustParseAddr("127.0.0.1:25566"),
		connections: make(chan net.Conn, 1),
		dialed:      make(chan Player, 1),
	}
	bridge, err := newViaBackendBridge(original, original.Name(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()

	requestCtx, cancelRequest := context.WithCancel(context.Background())
	defer cancelRequest()
	cancelBridge, _, err := bridge.Prepare(requestCtx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cancelBridge()

	bridgeFrontend, err := net.Dial("tcp", bridge.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer bridgeFrontend.Close()

	var backendConn net.Conn
	select {
	case backendConn = <-original.connections:
		defer backendConn.Close()
	case <-time.After(time.Second):
		t.Fatal("bridge did not claim the request")
	}
	cancelBridge()

	if err := bridgeFrontend.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := backendConn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := bridgeFrontend.Write([]byte("x")); err != nil {
		t.Fatalf("write after request cancellation: %v", err)
	}
	buf := make([]byte, 1)
	if _, err := backendConn.Read(buf); err != nil {
		t.Fatalf("read after request cancellation: %v", err)
	}
	if string(buf) != "x" {
		t.Fatalf("backend read %q, want x", string(buf))
	}
}

func TestProxyRegisterSkipsDynamicViaBackendForMatchingClientProtocol(t *testing.T) {
	cfg := &config.Config{
		Via:  config.Via{Enabled: true},
		Lite: liteconfig.Config{Enabled: false},
	}
	fakeVia := &fakeVialiteServer{backends: map[string]string{}}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		via: &viaManagedRunner{
			cfg:             cfg,
			server:          fakeVia,
			activeBackends:  map[string]struct{}{},
			dynamicBackends: map[string]*viaDynamicBackend{},
		},
	}
	original := &fakeDynamicDialer{
		name:           "connect-session-1",
		addr:           mustParseAddr("127.0.0.1:25566"),
		connections:    make(chan net.Conn, 1),
		dialed:         make(chan Player, 1),
		backendVersion: javaversion.Minecraft_1_21_6.FirstName(),
		clientProtocol: javaversion.Minecraft_1_21_6.Protocol,
	}

	server, err := p.Register(original)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, ok := server.ServerInfo().(*viaServerInfo); ok {
		t.Fatalf("ServerInfo = %T, did not want via wrapper for matching client/backend protocol", server.ServerInfo())
	}
	if _, ok := fakeVia.added["connect-session-1"]; ok {
		t.Fatalf("matching client/backend protocol unexpectedly registered Via backend: %#v", fakeVia.added)
	}
}

func TestProxyRegisterDoesNotSkipDynamicViaBackendForMismatchedClientProtocol(t *testing.T) {
	cfg := &config.Config{
		Via:  config.Via{Enabled: true},
		Lite: liteconfig.Config{Enabled: false},
	}
	fakeVia := &fakeVialiteServer{backends: map[string]string{}}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		via: &viaManagedRunner{
			cfg:             cfg,
			server:          fakeVia,
			activeBackends:  map[string]struct{}{},
			dynamicBackends: map[string]*viaDynamicBackend{},
		},
	}
	original := &fakeDynamicDialer{
		name:           "connect-session-1",
		addr:           mustParseAddr("127.0.0.1:25566"),
		connections:    make(chan net.Conn, 1),
		dialed:         make(chan Player, 1),
		backendVersion: javaversion.Minecraft_1_21_5.FirstName(),
		clientProtocol: javaversion.Minecraft_1_21_6.Protocol,
	}

	server, err := p.Register(original)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, ok := server.ServerInfo().(*viaServerInfo); !ok {
		t.Fatalf("ServerInfo = %T, want via wrapper for mismatched client/backend protocol", server.ServerInfo())
	}
	if _, ok := fakeVia.added["connect-session-1"]; !ok {
		t.Fatalf("mismatched client/backend protocol did not register Via backend: %#v", fakeVia.added)
	}
}

func TestViaDynamicBackendUsesServerForwardingMode(t *testing.T) {
	cfg := &config.Config{
		Forwarding: config.Forwarding{Mode: config.NoneForwardingMode},
		Via:        config.Via{Enabled: true},
		Lite:       liteconfig.Config{Enabled: false},
	}
	runner := &viaManagedRunner{cfg: cfg}
	info := &fakeDynamicDialer{
		name:           "connect-session-legacy",
		addr:           mustParseAddr("127.0.0.1:25566"),
		connections:    make(chan net.Conn, 1),
		dialed:         make(chan Player, 1),
		forwardingMode: config.LegacyForwardingMode,
		backendVersion: "1.21.6",
	}

	backend, cleanup, err := runner.dynamicBackend(info)
	if err != nil {
		t.Fatalf("dynamicBackend: %v", err)
	}
	if cleanup != nil {
		defer cleanup.Close()
	}
	if backend.Forwarding != vialite.ForwardingLegacy {
		t.Fatalf("backend Forwarding = %q, want %q", backend.Forwarding, vialite.ForwardingLegacy)
	}
	if backend.Version != "1.21.6" {
		t.Fatalf("backend Version = %q, want 1.21.6", backend.Version)
	}
	if backend.Detect {
		t.Fatal("backend Detect = true, want false for explicit dynamic backend version")
	}
}

func TestViaManagedRunnerStopClosesDynamicBridge(t *testing.T) {
	cfg := &config.Config{
		Via:  config.Via{Enabled: true},
		Lite: liteconfig.Config{Enabled: false},
	}
	fakeVia := &fakeVialiteServer{backends: map[string]string{}}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		via: &viaManagedRunner{
			cfg:             cfg,
			server:          fakeVia,
			activeBackends:  map[string]struct{}{},
			dynamicBackends: map[string]*viaDynamicBackend{},
		},
	}
	original := &fakeDynamicDialer{
		name:        "connect-session-1",
		addr:        mustParseAddr("127.0.0.1:25566"),
		connections: make(chan net.Conn, 1),
		dialed:      make(chan Player, 1),
	}

	if _, err := p.Register(original); err != nil {
		t.Fatalf("Register: %v", err)
	}
	bridgeAddr := fakeVia.added["connect-session-1"].Address
	preStopConn, err := net.DialTimeout("tcp", bridgeAddr, time.Second)
	if err != nil {
		t.Fatalf("bridge not dialable before Stop: %v", err)
	}
	_ = preStopConn.Close()
	p.via.Stop()
	eventuallyDialFails(t, bridgeAddr)
}

func TestViaBackendBridgePrepareHonorsCallerCancelWhenQueueFull(t *testing.T) {
	bridge, err := newViaBackendBridge(&fakeDynamicDialer{
		name:        "connect-session-1",
		addr:        mustParseAddr("127.0.0.1:25566"),
		connections: make(chan net.Conn, 1),
		dialed:      make(chan Player, 1),
	}, "connect-session-1", 0)
	if err != nil {
		t.Fatalf("newViaBackendBridge: %v", err)
	}
	defer bridge.Close()
	for i := 0; i < cap(bridge.requests); i++ {
		cancel, _, err := bridge.Prepare(context.Background(), nil)
		if err != nil {
			t.Fatalf("fill request %d: %v", i, err)
		}
		defer cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := bridge.Prepare(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("Prepare with full queue and canceled context = %v, want context.Canceled", err)
	}
}

func eventuallyDialFails(t *testing.T, addr string) {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err != nil {
			return
		}
		_ = conn.Close()
		select {
		case <-deadline:
			t.Fatalf("address %s still dialable", addr)
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestProxyRegisterFallsBackWhenDynamicViaUnsupported(t *testing.T) {
	cfg := &config.Config{
		Via:  config.Via{Enabled: true, Mode: "embedded"},
		Lite: liteconfig.Config{Enabled: false},
	}
	info := NewServerInfo("connect-session-1", mustParseAddr("127.0.0.1:25566"))
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		via: &viaManagedRunner{
			cfg:             cfg,
			server:          &fakeVialiteServer{backends: map[string]string{}, addErr: vialite.ErrDynamicBackendsUnsupported},
			activeBackends:  map[string]struct{}{},
			dynamicBackends: map[string]*viaDynamicBackend{},
		},
	}

	server, err := p.Register(info)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, ok := server.ServerInfo().(*viaServerInfo); ok {
		t.Fatalf("ServerInfo = %T, did not want via wrapper when dynamic Via unsupported", server.ServerInfo())
	}
}

func TestViaManagedRunnerOptionsMapConfig(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]string{
			"lobby":    "127.0.0.1:25566",
			"survival": "127.0.0.1:25567",
		},
		Forwarding: config.Forwarding{Mode: config.VelocityForwardingMode},
		Via: config.Via{
			Enabled:     true,
			Mode:        "subprocess",
			Bind:        "127.0.0.1:25590",
			LibraryPath: "/opt/vialite/libvialite.so",
			BinaryPath:  "/opt/vialite/vialite",
			Version:     "v0.1.0",
			Mirror:      "https://mirror.example.com/vialite",
			Offline:     true,
		},
	}

	opts, err := newViaManagedRunner(cfg).options()
	if err != nil {
		t.Fatalf("options: %v", err)
	}
	if opts.Mode != vialite.ModeSubprocess {
		t.Fatalf("Mode = %v, want subprocess", opts.Mode)
	}
	if opts.Bind != "127.0.0.1:25590" || opts.LibraryPath != "/opt/vialite/libvialite.so" || opts.BinaryPath != "/opt/vialite/vialite" {
		t.Fatalf("unexpected paths/bind: %#v", opts)
	}
	if opts.Version != "v0.1.0" || opts.Mirror != "https://mirror.example.com/vialite" || !opts.Offline {
		t.Fatalf("unexpected release settings: %#v", opts)
	}
	if len(opts.Backends) != 2 {
		t.Fatalf("Backends len = %d, want 2", len(opts.Backends))
	}
	backendByName := map[string]vialite.Backend{}
	for _, backend := range opts.Backends {
		backendByName[backend.Name] = backend
	}
	for name, address := range cfg.Servers {
		backend, ok := backendByName[name]
		if !ok {
			t.Fatalf("missing backend %q in %#v", name, opts.Backends)
		}
		if backend.Address != address || backend.Forwarding != vialite.ForwardingVelocity {
			t.Fatalf("unexpected backend %q: %#v", name, backend)
		}
	}
}

func TestViaManagedRunnerOptionsAllowDynamicBackendsWithoutConfiguredServers(t *testing.T) {
	cfg := &config.Config{
		Via: config.Via{
			Enabled: true,
		},
	}

	opts, err := newViaManagedRunner(cfg).options()
	if err != nil {
		t.Fatalf("options: %v", err)
	}
	if !opts.AllowDynamicBackends {
		t.Fatal("AllowDynamicBackends = false")
	}
	if len(opts.Backends) != 0 {
		t.Fatalf("Backends len = %d, want 0", len(opts.Backends))
	}
}

// The ViaLite runtime's "resolved runtime" startup line (artifact version +
// provenance) only reaches the Gate console when Gate hands it a logger.
func TestViaManagedRunnerOptionsPassRuntimeLogger(t *testing.T) {
	cfg := &config.Config{
		Via: config.Via{Enabled: true},
	}

	opts, err := newViaManagedRunner(cfg).options()
	if err != nil {
		t.Fatalf("options: %v", err)
	}
	if opts.Logger == nil {
		t.Fatal("options().Logger = nil, want the Gate logger so the runtime can report the resolved version and provenance")
	}
}

func TestViaModeDefaults(t *testing.T) {
	tests := []struct {
		name        string
		mode        string
		goos        string
		libraryPath string
		want        vialite.Mode
	}{
		{name: "linux empty defaults subprocess", mode: "", goos: "linux", want: vialite.ModeSubprocess},
		{name: "linux explicit embedded", mode: "embedded", goos: "linux", want: vialite.ModeEmbedded},
		{name: "linux subprocess", mode: "subprocess", goos: "linux", want: vialite.ModeSubprocess},
		{name: "windows empty defaults subprocess", mode: "", goos: "windows", want: vialite.ModeSubprocess},
		{name: "windows explicit embedded uses subprocess", mode: "embedded", goos: "windows", want: vialite.ModeSubprocess},
		{name: "windows custom library explicit embedded", mode: "embedded", goos: "windows", libraryPath: "C:\\vialite\\libvialite.dll", want: vialite.ModeEmbedded},
		{name: "windows subprocess", mode: "subprocess", goos: "windows", want: vialite.ModeSubprocess},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := viaMode(tt.mode, tt.goos, tt.libraryPath); got != tt.want {
				t.Fatalf("viaMode(%q, %q, %q) = %v, want %v", tt.mode, tt.goos, tt.libraryPath, got, tt.want)
			}
		})
	}
}

func TestViaManagedRunnerOptionsUseConfiguredServerNames(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]string{
			"Lobby": "127.0.0.1:25566",
		},
		Via: config.Via{
			Enabled: true,
		},
	}

	opts, err := newViaManagedRunner(cfg).options()
	if err != nil {
		t.Fatalf("options: %v", err)
	}
	if len(opts.Backends) != 1 {
		t.Fatalf("Backends len = %d, want 1", len(opts.Backends))
	}
	backend := opts.Backends[0]
	if backend.Name != "Lobby" || backend.Address != "127.0.0.1:25566" {
		t.Fatalf("unexpected backend: %#v", backend)
	}
}

type fakeVialiteServer struct {
	backends map[string]string
	added    map[string]vialite.Backend
	removed  map[string]bool
	viaAddr  string
	addErr   error

	// useBackendAddress makes AddBackend report the address the runner asked to
	// register (vialite.Backend.Address) instead of viaAddr. A dynamic backend
	// backed by a ServerDialer is registered under the bridge's loopback address,
	// and a real runtime reports exactly that address back, so Gate dials the
	// bridge. Tests that drive the bridge set this.
	useBackendAddress bool

	// Runtime-death simulation: when die is set, Start blocks until die is closed
	// (or the context ends) and then returns startErr - exactly what the runtime
	// module does when the native process exits. Dead backends then report
	// vialite.ErrNotStarted, like the module does once its server is no longer
	// started.
	die      chan struct{}
	startErr error
	dead     atomic.Bool
	started  atomic.Bool
}

func (f *fakeVialiteServer) Start(ctx context.Context) error {
	if f.die == nil {
		return nil
	}
	f.started.Store(true)
	select {
	case <-f.die:
	case <-ctx.Done():
	}
	f.dead.Store(true)
	f.started.Store(false)
	if f.startErr != nil {
		return f.startErr
	}
	return ctx.Err()
}

func (f *fakeVialiteServer) WaitReady(context.Context) error { return nil }
func (f *fakeVialiteServer) Stop(context.Context) error      { return nil }
func (f *fakeVialiteServer) Healthy() bool                   { return !f.dead.Load() }

func (f *fakeVialiteServer) BackendDialAddress(name string) (string, error) {
	if f.dead.Load() {
		return "", vialite.ErrNotStarted
	}
	addr, ok := f.backends[name]
	if !ok {
		return "", errors.New("backend not found")
	}
	return addr, nil
}

func (f *fakeVialiteServer) AddBackend(ctx context.Context, backend vialite.Backend) (string, error) {
	if f.addErr != nil {
		return "", f.addErr
	}
	if f.backends == nil {
		f.backends = map[string]string{}
	}
	if f.added == nil {
		f.added = map[string]vialite.Backend{}
	}
	addr := f.viaAddr
	if addr == "" && f.useBackendAddress {
		addr = backend.Address
	}
	if addr == "" {
		addr = "127.0.0.1:25590"
	}
	f.added[backend.Name] = backend
	f.backends[backend.Name] = addr
	return addr, nil
}

func (f *fakeVialiteServer) RemoveBackend(ctx context.Context, name string) error {
	if f.removed == nil {
		f.removed = map[string]bool{}
	}
	f.removed[name] = true
	delete(f.backends, name)
	return nil
}

type fakeDynamicDialer struct {
	name           string
	addr           net.Addr
	connections    chan net.Conn
	dialed         chan Player
	forwardingMode config.ForwardingMode
	backendVersion string
	clientProtocol proto.Protocol
}

func (f *fakeDynamicDialer) Name() string   { return f.name }
func (f *fakeDynamicDialer) Addr() net.Addr { return f.addr }

func (f *fakeDynamicDialer) ForwardingMode() config.ForwardingMode {
	return f.forwardingMode
}

func (f *fakeDynamicDialer) BackendVersion() string {
	return f.backendVersion
}

func (f *fakeDynamicDialer) ClientProtocol() proto.Protocol {
	return f.clientProtocol
}

func (f *fakeDynamicDialer) Dial(ctx context.Context, player Player) (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case f.dialed <- player:
	case <-ctx.Done():
		_ = client.Close()
		_ = server.Close()
		return nil, ctx.Err()
	}
	select {
	case f.connections <- server:
		return client, nil
	case <-ctx.Done():
		_ = client.Close()
		_ = server.Close()
		return nil, ctx.Err()
	}
}

// The managed runtime used to be invisible after startup: nothing watched it, so
// a runtime that exited left Gate serving with every join failing as
// "vialite: server not started" while the backend was never contacted.
func TestViaManagedRunnerReportsDeadRuntime(t *testing.T) {
	logs := captureDefaultLogs(t)

	cfg := &config.Config{
		Servers: map[string]string{"lobby": "127.0.0.1:25566"},
		Via:     config.Via{Enabled: true},
	}
	fake := &fakeVialiteServer{
		backends: map[string]string{"lobby": "127.0.0.1:25590"},
		die:      make(chan struct{}),
		startErr: errors.New("exit status 1"),
	}
	runner := newViaManagedRunner(cfg)
	runner.newServer = func(vialite.Options) (vialiteServer, error) { return fake, nil }
	// The runtime reports its version on its startup line; Gate remembers it.
	runner.resolution.recordVersion("v0.3.7")

	if err := runner.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := runner.BackendDialAddress("lobby"); err != nil {
		t.Fatalf("BackendDialAddress before the runtime died: %v", err)
	}

	close(fake.die)

	var err error
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err = runner.BackendDialAddress("lobby"); err != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err == nil {
		t.Fatal("BackendDialAddress after the runtime died = no error, want an actionable one")
	}
	if errors.Is(err, vialite.ErrNotStarted) {
		t.Errorf("join error must not be the runtime module's %q: %v", vialite.ErrNotStarted, err)
	}
	for _, want := range []string{"exited after startup", "v0.3.7", "exit status 1", "restart Gate"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("join error %q missing %q", err, want)
		}
	}

	// Dynamic backends cannot be registered either.
	if _, err := runner.AddBackend(context.Background(), NewServerInfo("dyn", mustParseAddr("127.0.0.1:25599"))); err == nil {
		t.Error("AddBackend after the runtime died = nil error, want an actionable one")
	}

	// One error line, naming the component, the runtime version and the backends
	// it owned.
	line := logs.waitFor(t, "exited while Gate was serving", 5*time.Second)
	for _, want := range []string{"level=ERROR", "component=vialite", "version=v0.3.7", "backends=lobby", `cause="exit status 1"`} {
		if !strings.Contains(line, want) {
			t.Errorf("death diagnostic missing %q:\n%s", want, line)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if got := logs.countContaining("exited while Gate was serving"); got != 1 {
		t.Errorf("runtime death logged %d times, want exactly 1:\n%s", got, strings.Join(logs.snapshot(), "\n"))
	}
}

// A runtime that Gate stops itself is not a death and must not be reported.
func TestViaManagedRunnerStopDoesNotReportRuntimeDeath(t *testing.T) {
	logs := captureDefaultLogs(t)

	cfg := &config.Config{
		Servers: map[string]string{"lobby": "127.0.0.1:25566"},
		Via:     config.Via{Enabled: true},
	}
	fake := &fakeVialiteServer{
		backends: map[string]string{"lobby": "127.0.0.1:25590"},
		die:      make(chan struct{}),
		startErr: errors.New("exit status 1"),
	}
	runner := newViaManagedRunner(cfg)
	runner.newServer = func(vialite.Options) (vialiteServer, error) { return fake, nil }

	if err := runner.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	runner.Stop()
	time.Sleep(100 * time.Millisecond)

	if got := logs.countContaining("exited while Gate was serving"); got != 0 {
		t.Errorf("deliberate stop reported as a runtime death %d times:\n%s", got, strings.Join(logs.snapshot(), "\n"))
	}
	if err := runner.runtimeDeath(); err != nil {
		t.Fatalf("runtimeDeath after Stop = %v, want nil", err)
	}
	if _, err := runner.BackendDialAddress("lobby"); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("BackendDialAddress after Stop = %v, want a not-running error", err)
	}
}

// Gate must name the runtime artifact the runtime module reported, not only the
// configured pin (which is empty for the default "latest" setup).
func TestViaRuntimeResolutionCapturesResolvedVersion(t *testing.T) {
	resolution := &viaRuntimeResolution{}
	var out bytes.Buffer
	logger := slog.New(viaResolutionHandler{
		Handler:    slog.NewTextHandler(&out, nil),
		resolution: resolution,
	}).With("component", "vialite")

	logger.Info(viaResolvedRuntimeMessage, "kind", "binary", "source", "download", "version", "v0.3.7", "path", "/tmp/vialite-linux-amd64")
	if got := resolution.resolvedVersion(); got != "v0.3.7" {
		t.Fatalf("resolvedVersion = %q, want v0.3.7", got)
	}
	if !strings.Contains(out.String(), "resolved runtime") {
		t.Errorf("runtime log line must pass through unchanged, got %q", out.String())
	}

	// Unrelated records must not be mistaken for a resolution.
	logger.Info("some other line", "version", "v9.9.9")
	if got := resolution.resolvedVersion(); got != "v0.3.7" {
		t.Fatalf("resolvedVersion = %q, want it to stay v0.3.7", got)
	}
}

func TestViaManagedRunnerRuntimeVersionFallsBackToConfiguredPin(t *testing.T) {
	tests := []struct {
		name string
		via  config.Via
		want string
	}{
		{name: "configured pin", via: config.Via{Enabled: true, Version: "v0.3.1"}, want: "v0.3.1"},
		{name: "nothing reported", via: config.Via{Enabled: true}, want: "unreported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newViaManagedRunner(&config.Config{Via: tt.via}).runtimeVersionLocked(); got != tt.want {
				t.Fatalf("runtimeVersionLocked = %q, want %q", got, tt.want)
			}
		})
	}
}

// defaultLogCapture collects the lines Gate's own slog logger emits.
type defaultLogCapture struct {
	mu    sync.Mutex
	lines []string
}

func (c *defaultLogCapture) snapshot() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.lines...)
}

func (c *defaultLogCapture) countContaining(want string) int {
	n := 0
	for _, line := range c.snapshot() {
		if strings.Contains(line, want) {
			n++
		}
	}
	return n
}

func (c *defaultLogCapture) waitFor(t *testing.T, want string, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, line := range c.snapshot() {
			if strings.Contains(line, want) {
				return line
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no log line containing %q within %s; got:\n%s", want, timeout, strings.Join(c.snapshot(), "\n"))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// captureDefaultLogs routes Gate's slog output into a collector for the duration
// of the test.
func captureDefaultLogs(t *testing.T) *defaultLogCapture {
	t.Helper()
	capture := &defaultLogCapture{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&captureWriter{capture}, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return capture
}

type captureWriter struct{ capture *defaultLogCapture }

func (w *captureWriter) Write(p []byte) (int, error) {
	w.capture.mu.Lock()
	w.capture.lines = append(w.capture.lines, strings.TrimSpace(string(p)))
	w.capture.mu.Unlock()
	return len(p), nil
}

func TestViaManagedRunnerOptionsMapDynamicBackendBounds(t *testing.T) {
	cfg := &config.Config{
		Via: config.Via{
			Enabled:                true,
			MaxDynamicBackends:     3,
			DynamicBackendMemoryMB: 128,
		},
	}
	opts, err := newViaManagedRunner(cfg).options()
	if err != nil {
		t.Fatalf("options: %v", err)
	}
	if opts.MaxDynamicBackends != 3 {
		t.Fatalf("MaxDynamicBackends = %d, want 3", opts.MaxDynamicBackends)
	}
	if opts.DynamicBackendMemoryMB != 128 {
		t.Fatalf("DynamicBackendMemoryMB = %d, want 128", opts.DynamicBackendMemoryMB)
	}
}

// TestProxyRegisterSurfacesDynamicViaCapacityExhaustion guards that the memory
// bound is enforced at registration: when the runtime refuses a dynamic
// backend because the configured cap is in use, Register must fail with that
// error (not treat it as "translation unsupported", which would register the
// server untranslated), leave nothing registered, and log the limit.
func TestProxyRegisterSurfacesDynamicViaCapacityExhaustion(t *testing.T) {
	logs := captureDefaultLogs(t)
	cfg := &config.Config{
		Via:  config.Via{Enabled: true, Mode: "subprocess", MaxDynamicBackends: 2},
		Lite: liteconfig.Config{Enabled: false},
	}
	info := NewServerInfo("connect-session-1", mustParseAddr("127.0.0.1:25566"))
	via := &viaManagedRunner{
		cfg: cfg,
		server: &fakeVialiteServer{
			backends: map[string]string{},
			addErr: fmt.Errorf("%w: 2 of 2 dynamic backend slots in use, refusing %s",
				vialite.ErrDynamicBackendsExhausted, info.Name()),
		},
		activeBackends:  map[string]struct{}{},
		dynamicBackends: map[string]*viaDynamicBackend{},
	}
	p := &Proxy{
		log:           logr.Discard(),
		cfg:           cfg,
		event:         event.Nop,
		servers:       make(map[string]*registeredServer),
		configServers: make(map[string]bool),
		via:           via,
	}

	_, err := p.Register(info)
	if !errors.Is(err, vialite.ErrDynamicBackendsExhausted) {
		t.Fatalf("Register error = %v, want ErrDynamicBackendsExhausted", err)
	}
	if len(p.servers) != 0 {
		t.Fatalf("servers registered = %d, want 0 after a refused translation registration", len(p.servers))
	}
	if got := via.DynamicBackendCount(); got != 0 {
		t.Fatalf("DynamicBackendCount = %d, want 0", got)
	}
	if got := via.DynamicBackendLimit(); got != 2 {
		t.Fatalf("DynamicBackendLimit = %d, want 2", got)
	}
	logs.waitFor(t, "dynamic translation capacity exhausted", time.Second)
}

func TestViaManagedRunnerDynamicBackendCountTracksAddsAndRemoves(t *testing.T) {
	cfg := &config.Config{
		Via:  config.Via{Enabled: true, MaxDynamicBackends: 2},
		Lite: liteconfig.Config{Enabled: false},
	}
	via := &viaManagedRunner{
		cfg:             cfg,
		server:          &fakeVialiteServer{backends: map[string]string{}},
		activeBackends:  map[string]struct{}{},
		dynamicBackends: map[string]*viaDynamicBackend{},
	}
	if got := via.DynamicBackendCount(); got != 0 {
		t.Fatalf("initial DynamicBackendCount = %d, want 0", got)
	}
	info := NewServerInfo("connect-session-1", mustParseAddr("127.0.0.1:25566"))
	if enabled, err := via.AddBackend(context.Background(), info); err != nil || !enabled {
		t.Fatalf("AddBackend = (%v, %v), want (true, nil)", enabled, err)
	}
	if got := via.DynamicBackendCount(); got != 1 {
		t.Fatalf("DynamicBackendCount after add = %d, want 1", got)
	}
	if err := via.RemoveBackend(context.Background(), info.Name()); err != nil {
		t.Fatalf("RemoveBackend: %v", err)
	}
	if got := via.DynamicBackendCount(); got != 0 {
		t.Fatalf("DynamicBackendCount after remove = %d, want 0", got)
	}
	// A zero-value runner (no runtime) must not panic the metric callbacks.
	var nilRunner *viaManagedRunner
	if got := nilRunner.DynamicBackendCount(); got != 0 {
		t.Fatalf("nil DynamicBackendCount = %d, want 0", got)
	}
	if got := nilRunner.DynamicBackendLimit(); got != 0 {
		t.Fatalf("nil DynamicBackendLimit = %d, want 0", got)
	}
}
