package proxy

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/robinbraemer/event"
	"go.minekube.com/common/minecraft/component"

	"go.minekube.com/gate/pkg/edition/java/config"
	liteconfig "go.minekube.com/gate/pkg/edition/java/lite/config"
	"go.minekube.com/gate/pkg/util/configutil"
	"go.minekube.com/gate/pkg/util/eventmgr"
	"go.minekube.com/gate/pkg/util/uuid"
)

// The handlers of a player who leaves while the proxy shuts down are the last
// chance to save something about them. Shutdown must not return before they ran,
// no matter which goroutine closes the connection.
func TestShutdownWaitsForDisconnectHandlers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave func(p *Proxy, client net.Conn)
	}{
		{"client_leaves", func(_ *Proxy, client net.Conn) { _ = client.Close() }},
		{"proxy_disconnects_player", func(p *Proxy, _ net.Conn) {
			go p.Players()[0].Disconnect(&component.Text{Content: "bye"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, stop := startShutdownTestProxy(t, eventmgr.New(), nil)
			var handled atomic.Int32
			event.Subscribe(p.Event(), 0, func(*DisconnectEvent) { handled.Add(1) })

			closing := make(chan struct{})
			client := shutdownTestLogin(t, p, "Leaving", func(c net.Conn) net.Conn {
				return &lingeringConn{Conn: c, closing: closing, delay: 300 * time.Millisecond}
			})
			tc.leave(p, client)
			<-closing // the player is leaving, but the handlers did not run yet
			stop()

			if got := handled.Load(); got != 1 {
				t.Fatalf("DisconnectEvent handlers run before the proxy stopped = %d, want 1", got)
			}
		})
	}
}

// Waiting for event handlers must not race with a player who leaves meanwhile, even
// with an event manager that counts with a sync.WaitGroup. This test fails only
// under -race.
func TestShutdownDoesNotRaceWithLeavingPlayer(t *testing.T) {
	p, stop := startShutdownTestProxy(t, event.New(), nil)

	// One player is already leaving when Shutdown disconnects the players, and their
	// event starts while it still waits for the other one.
	closing := make(chan struct{})
	leaving := shutdownTestLogin(t, p, "Leaving", func(c net.Conn) net.Conn {
		return &lingeringConn{Conn: c, closing: closing, delay: 100 * time.Millisecond}
	})
	shutdownTestLogin(t, p, "Staying", func(c net.Conn) net.Conn {
		return &lingeringConn{Conn: c, closing: make(chan struct{}), delay: 200 * time.Millisecond}
	})
	event.Subscribe(p.Event(), 0, func(*PreShutdownEvent) {
		_ = leaving.Close()
		<-closing
	})
	event.Subscribe(p.Event(), 0, func(e *DisconnectEvent) {
		if e.Player().Username() == "Leaving" {
			time.Sleep(300 * time.Millisecond) // still runs when Shutdown waits for it
		}
	})
	stop()
}

// The same for an event that no client connection starts, such as one of a plugin.
func TestShutdownDoesNotRaceWithOtherEvents(t *testing.T) {
	type otherEvent struct{}
	p, stop := startShutdownTestProxy(t, event.New(), nil)
	shutdownTestLogin(t, p, "Staying", func(c net.Conn) net.Conn {
		return &lingeringConn{Conn: c, closing: make(chan struct{}), delay: 200 * time.Millisecond}
	})
	event.Subscribe(p.Event(), 0, func(*PreShutdownEvent) {
		time.AfterFunc(100*time.Millisecond, func() { p.Event().Fire(&otherEvent{}) })
	})
	event.Subscribe(p.Event(), 0, func(*otherEvent) { time.Sleep(300 * time.Millisecond) })
	stop()
}

// Connections that are not (yet) a player end with the proxy, too, and do not hold
// it until the time limit.
func TestShutdownClosesConnectionsWithoutPlayer(t *testing.T) {
	t.Run("before_handshake", func(t *testing.T) {
		p, stop := startShutdownTestProxy(t, eventmgr.New(), nil)
		client, server := shutdownTestPipe(t)
		go p.HandleConn(server)
		time.Sleep(100 * time.Millisecond) // until the proxy reads
		assertShutdownEnds(t, stop, client)
	})
	t.Run("lite", func(t *testing.T) {
		backend, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer backend.Close()
		p, stop := startShutdownTestProxy(t, eventmgr.New(), func(cfg *config.Config) {
			cfg.Lite.Enabled = true
			cfg.Lite.Routes = []liteconfig.Route{{
				Host:    configutil.SingleOrMulti[string]{"*"},
				Backend: configutil.SingleOrMulti[string]{backend.Addr().String()},
			}}
		})
		client, server := shutdownTestPipe(t)
		go p.HandleConn(server)
		if err := writePlainHandshake(client, "localhost", 25565, int(ctProtocol.Protocol)); err != nil {
			t.Fatal(err)
		}
		piped, err := backend.Accept()
		if err != nil {
			t.Fatal(err)
		}
		defer piped.Close()
		if _, _, err := ctReadPacket(piped); err != nil {
			t.Fatalf("backend: read handshake: %v", err)
		}
		assertShutdownEnds(t, stop, client)
	})
}

// A connection handed over after the proxy stopped, such as by a tunnel, is refused.
func TestHandleConnAfterShutdown(t *testing.T) {
	p, stop := startShutdownTestProxy(t, eventmgr.New(), nil)
	stop()
	client, server := shutdownTestPipe(t)
	done := make(chan struct{})
	go func() { defer close(done); p.HandleConn(server) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the stopped proxy still handles a new connection")
	}
	assertClosed(t, client)
}

func assertShutdownEnds(t *testing.T, stop func(), client net.Conn) {
	t.Helper()
	start := time.Now()
	stop()
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("shutdown took %s", took)
	}
	assertClosed(t, client)
}

func assertClosed(t *testing.T, client net.Conn) {
	t.Helper()
	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	_, err := client.Read(make([]byte, 1))
	if ne, ok := err.(net.Error); err == nil || ok && ne.Timeout() {
		t.Errorf("the connection is still open: %v", err)
	}
}

// startShutdownTestProxy runs a proxy the way a program does. stop ends it like a
// signal does and returns once Start did.
func startShutdownTestProxy(t *testing.T, mgr event.Manager, edit func(*config.Config)) (p *Proxy, stop func()) {
	t.Helper()
	cfg := config.DefaultConfig
	cfg.Bind = "127.0.0.1:0"
	cfg.OnlineMode = false
	cfg.Forwarding.Mode = config.NoneForwardingMode
	cfg.Compression.Threshold = -1
	cfg.Servers = map[string]string{}
	cfg.Try = nil
	if edit != nil {
		edit(&cfg)
	}
	p, err := New(Options{Config: &cfg, EventMgr: mgr})
	if err != nil {
		t.Fatalf("proxy New: %v", err)
	}
	ready := make(chan struct{})
	event.Subscribe(p.Event(), 0, func(*ReadyEvent) { close(ready) })

	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- p.Start(ctx) }()
	t.Cleanup(cancel)
	select {
	case <-ready:
	case err := <-ended:
		t.Fatalf("proxy Start: %v", err)
	}
	return p, func() {
		t.Helper()
		cancel()
		select {
		case err := <-ended:
			if err != nil {
				t.Fatalf("proxy Start: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("the proxy did not stop")
		}
	}
}

// shutdownTestLogin logs a player in and returns the connection of the client.
func shutdownTestLogin(t *testing.T, p *Proxy, name string, wrap func(net.Conn) net.Conn) net.Conn {
	t.Helper()
	client, server := shutdownTestPipe(t)
	go p.HandleConn(wrap(server))
	if err := writePlainHandshake(client, "localhost", 25565, int(ctProtocol.Protocol)); err != nil {
		t.Fatalf("client handshake: %v", err)
	}
	if err := writeModernServerLogin(client, name, uuid.New()); err != nil {
		t.Fatalf("client login start: %v", err)
	}
	if id, body, err := ctReadPacket(client); err != nil || id != 0x02 {
		t.Fatalf("client: login response id = 0x%02x, want 0x02 ServerLoginSuccess: %v (%q)", id, err, body)
	}
	return client
}

// shutdownTestPipe returns both ends of a TCP connection.
func shutdownTestPipe(t *testing.T) (client, server net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if client, err = net.Dial("tcp", ln.Addr().String()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	_ = client.SetDeadline(time.Now().Add(15 * time.Second))
	if server, err = ln.Accept(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return client, server
}

// lingeringConn takes a while to close, like a tunnel that says goodbye to its
// other end.
type lingeringConn struct {
	net.Conn
	closing chan struct{}
	delay   time.Duration
	closed  atomic.Bool
}

func (c *lingeringConn) Close() error {
	if !c.closed.CompareAndSwap(false, true) {
		return net.ErrClosed
	}
	err := c.Conn.Close()
	close(c.closing)
	time.Sleep(c.delay)
	return err
}

// A connection that does not end must not keep the proxy from stopping.
func TestOpenConnectionsGiveUpAfterTimeout(t *testing.T) {
	var conns openConnections
	release := make(chan struct{})
	defer close(release)
	if conns.add(closerFunc(func() error { <-release; return nil })) == nil {
		t.Fatal("connection refused")
	}
	ended := conns.add(nil)
	ended.setCloser(closerFunc(func() error { ended.done(); return nil }))

	conns.stop()
	start := time.Now()
	if left := conns.closeAndWait(50 * time.Millisecond); left != 1 {
		t.Errorf("connections left = %d, want 1", left)
	}
	if took := time.Since(start); took < 50*time.Millisecond || took > 2*time.Second {
		t.Errorf("waited %s, want about 50ms", took)
	}
}

// A connection that gets its closer only after the others were closed is closed, too.
func TestOpenConnectionsCloseLateCloser(t *testing.T) {
	var conns openConnections
	conn := conns.add(closerFunc(func() error { return nil }))
	conns.stop()
	conns.closeAndWait(time.Millisecond)

	closed := false
	conn.setCloser(closerFunc(func() error { closed = true; return nil }))
	if !closed {
		t.Error("the connection stays open")
	}
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }
