package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/util"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/loopback"
	"go.minekube.com/gate/pkg/util/netutil"
)

const (
	forgeStatusA       = `{"version":{"name":"1.12.2","protocol":340},"modinfo":{"type":"FML","modList":[{"modid":"a","version":"1"}]}}`
	forgeStatusB       = `{"version":{"name":"1.12.2","protocol":340},"modinfo":{"type":"FML","modList":[{"modid":"b","version":"2"}]}}`
	forgeStatusVanilla = `{"version":{"name":"1.12.2","protocol":340}}`

	modInfoA     = `{"type":"FML","modList":[{"modid":"a","version":"1"}]}`
	modInfoB     = `{"type":"FML","modList":[{"modid":"b","version":"2"}]}`
	modInfoEmpty = `{"type":"FML","modList":[]}`
)

// forgeStatusBackend counts connections and answers status requests with a fixed
// status, or never if the status is empty.
type forgeStatusBackend struct {
	addr  string
	conns atomic.Int32

	mu       sync.Mutex
	hosts    []string
	protocol []int
}

func newForgeStatusBackend(t *testing.T, status string, trailing ...byte) *forgeStatusBackend {
	t.Helper()
	ports, err := loopback.Default()
	require.NoError(t, err)
	ln, err := ports.Listen()
	require.NoError(t, err)
	b := &forgeStatusBackend{addr: ln.Addr().String()}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			b.conns.Add(1)
			wg.Go(func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
				_, handshake, err := readStatusFrame(conn)
				if err != nil {
					return
				}
				r := bytes.NewReader(handshake)
				protocol, _ := util.ReadVarInt(r)
				host, _ := util.ReadString(r)
				b.mu.Lock()
				b.hosts, b.protocol = append(b.hosts, host), append(b.protocol, protocol)
				b.mu.Unlock()
				if _, _, err = readStatusFrame(conn); err != nil {
					return
				}
				if status == "" {
					_, _ = conn.Read(make([]byte, 1)) // hang until Gate gives up
					return
				}
				var payload bytes.Buffer
				pw := util.PanicWriter(&payload)
				pw.VarInt(0)
				pw.String(status)
				payload.Write(trailing)
				_ = writeStatusFrame(conn, payload.Bytes())
			})
		}
	})
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	return b
}

type forgeStatusInbound struct {
	Inbound
	host string
}

func (i *forgeStatusInbound) Active() bool             { return true }
func (i *forgeStatusInbound) Context() context.Context { return context.Background() }
func (i *forgeStatusInbound) VirtualHost() net.Addr    { return netutil.NewAddr(i.host+":25565", "tcp") }
func (i *forgeStatusInbound) RemoteAddr() net.Addr     { return netutil.NewAddr("127.0.0.1:1", "tcp") }

func newForgeStatusProxy(t *testing.T, edit func(*config.Config), try ...*forgeStatusBackend) *Proxy {
	t.Helper()
	cfg := config.DefaultConfig
	cfg.Status.AnnounceForge = true
	cfg.Servers = map[string]string{}
	cfg.Try = nil
	for i, b := range try {
		name := string(rune('a' + i))
		cfg.Servers[name] = b.addr
		cfg.Try = append(cfg.Try, name)
	}
	if edit != nil {
		edit(&cfg)
	}
	p, err := New(Options{Config: &cfg})
	require.NoError(t, err)
	require.NoError(t, p.init())
	return p
}

// forgeStatusPing returns the raw status response and its modinfo member.
func forgeStatusPing(t *testing.T, p *Proxy, events event.Manager, host string, protocol proto.Protocol) (raw, modInfo string) {
	t.Helper()
	conn := &statusCaptureConn{}
	h := &statusSessionHandler{
		sessionHandlerDeps: &sessionHandlerDeps{proxy: p, eventMgr: events},
		conn:               conn,
		inbound:            &forgeStatusInbound{host: host},
		log:                logr.Discard(),
	}
	h.handleStatusRequest(&proto.PacketContext{Protocol: protocol, Packet: &packet.StatusRequest{}})
	require.Len(t, conn.written, 1)
	raw = conn.written[0].(*packet.StatusResponse).Status
	var doc map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(raw), &doc))
	return raw, string(doc["modinfo"])
}

const forgeProtocol = proto.Protocol(340) // 1.12.2

func TestForgeStatusOffByDefault(t *testing.T) {
	require.False(t, config.DefaultConfig.AnnounceForgeEnabled())

	backend := newForgeStatusBackend(t, forgeStatusA)
	p := newForgeStatusProxy(t, func(c *config.Config) { c.Status.AnnounceForge = false }, backend)

	raw, _ := forgeStatusPing(t, p, event.Nop, "localhost", forgeProtocol)
	want, err := json.Marshal(newInitialPing(p, forgeProtocol))
	require.NoError(t, err)
	require.Equal(t, string(want), raw)
	require.NotContains(t, raw, "modinfo")
	require.Zero(t, backend.conns.Load(), "no backend may be asked")
}

func TestForgeStatusModList(t *testing.T) {
	refused := &forgeStatusBackend{addr: reserveTCPAddress(t)}
	for name, tc := range map[string]struct {
		backend *forgeStatusBackend
		want    string
	}{
		"backend with mods":         {newForgeStatusBackend(t, forgeStatusA), modInfoA},
		"data after the response":   {newForgeStatusBackend(t, forgeStatusA, 1, 2, 3), modInfoA},
		"null list becomes empty":   {newForgeStatusBackend(t, `{"modinfo":{"type":"FML","modList":null}}`), modInfoEmpty},
		"vanilla backend":           {newForgeStatusBackend(t, forgeStatusVanilla), modInfoEmpty},
		"broken backend response":   {newForgeStatusBackend(t, `{`), modInfoEmpty},
		"backend refuses to answer": {refused, modInfoEmpty},
	} {
		t.Run(name, func(t *testing.T) {
			p := newForgeStatusProxy(t, nil, tc.backend)
			_, got := forgeStatusPing(t, p, event.Nop, "localhost", forgeProtocol)
			require.Equal(t, tc.want, got)
		})
	}

	t.Run("no servers", func(t *testing.T) {
		_, got := forgeStatusPing(t, newForgeStatusProxy(t, nil), event.Nop, "localhost", forgeProtocol)
		require.Equal(t, modInfoEmpty, got)
	})

	t.Run("root level option still works", func(t *testing.T) {
		p := newForgeStatusProxy(t, func(c *config.Config) {
			c.Status.AnnounceForge = false
			c.AnnounceForge = true
		}, newForgeStatusBackend(t, forgeStatusA))
		_, got := forgeStatusPing(t, p, event.Nop, "localhost", forgeProtocol)
		require.Equal(t, modInfoA, got)
	})
}

func TestForgeStatusHangingServers(t *testing.T) {
	hanging := newForgeStatusBackend(t, "")
	healthy := newForgeStatusBackend(t, forgeStatusB)
	p := newForgeStatusProxy(t, nil, hanging, healthy)

	start := time.Now()
	_, got := forgeStatusPing(t, p, event.Nop, "localhost", forgeProtocol)
	require.Equal(t, modInfoB, got)
	require.Less(t, time.Since(start), 2*forgeStatusTimeout)

	// The failure is cached too, so the next ping does not wait again.
	start = time.Now()
	_, got = forgeStatusPing(t, p, event.Nop, "localhost", forgeProtocol)
	require.Equal(t, modInfoB, got)
	require.Less(t, time.Since(start), forgeStatusTimeout/2)
	require.EqualValues(t, 1, hanging.conns.Load())

	t.Run("overall limit", func(t *testing.T) {
		p := newForgeStatusProxy(t, nil, newForgeStatusBackend(t, ""), newForgeStatusBackend(t, ""),
			newForgeStatusBackend(t, ""), newForgeStatusBackend(t, ""))
		start := time.Now()
		_, got := forgeStatusPing(t, p, event.Nop, "localhost", forgeProtocol)
		require.Equal(t, modInfoEmpty, got)
		require.Less(t, time.Since(start), forgeStatusBudget+forgeStatusTimeout)
	})
}

func TestForgeStatusConcurrentPingsShareLookup(t *testing.T) {
	hanging := newForgeStatusBackend(t, "")
	healthy := newForgeStatusBackend(t, forgeStatusB)
	p := newForgeStatusProxy(t, nil, hanging, healthy)
	// A subscriber editing its ping must neither race with nor leak into others.
	events := event.New()
	event.Subscribe(events, 0, func(e *PingEvent) {
		e.Ping().ModInfo.Mods[0].Version += "-edited"
	})

	var wg sync.WaitGroup
	got := make([]string, 100)
	for i := range got {
		wg.Go(func() {
			// Made up hosts and versions must not cause lookups of their own.
			host := "random-" + string(rune('a'+i%26)) + ".example.com"
			protocol := proto.Protocol(1_000_000 + i)
			if i%2 == 0 {
				protocol = version.MaximumVersion.Protocol
			}
			_, got[i] = forgeStatusPing(t, p, events, host, protocol)
		})
	}
	wg.Wait()
	for _, modInfo := range got {
		require.Equal(t, `{"type":"FML","modList":[{"modid":"b","version":"2-edited"}]}`, modInfo)
	}
	require.EqualValues(t, 1, hanging.conns.Load())
	require.EqualValues(t, 1, healthy.conns.Load())
}

func TestForgeStatusCacheExpiry(t *testing.T) {
	backend := newForgeStatusBackend(t, forgeStatusA)
	p := newForgeStatusProxy(t, nil, backend)
	const ttl = 300 * time.Millisecond
	p.forgeStatus = newForgeStatusCache(ttl)

	start := time.Now()
	for time.Since(start) < ttl/3 {
		_, got := forgeStatusPing(t, p, event.Nop, "localhost", forgeProtocol)
		require.Equal(t, modInfoA, got)
	}
	require.EqualValues(t, 1, backend.conns.Load())

	time.Sleep(ttl)
	_, got := forgeStatusPing(t, p, event.Nop, "localhost", forgeProtocol)
	require.Equal(t, modInfoA, got)
	require.EqualValues(t, 2, backend.conns.Load())
}

func TestForgeStatusForcedHosts(t *testing.T) {
	a, b := newForgeStatusBackend(t, forgeStatusA), newForgeStatusBackend(t, forgeStatusB)
	p := newForgeStatusProxy(t, func(c *config.Config) {
		c.Try = []string{"a"}
		c.ForcedHosts = config.ForcedHosts{
			"b.example.com":     {"b"},
			"other.example.com": {"b"},
			"empty.example.com": {},
		}
	}, a, b)

	for host, want := range map[string]string{
		"b.example.com":                modInfoB,
		"B.Example.com":                modInfoB,
		"b.example.com\x00FML\x00":     modInfoB, // Forge client marker
		"other.example.com":            modInfoB,
		"empty.example.com":            modInfoA,
		"not-configured.example.com":   modInfoA,
		"also-unconfigured.example.co": modInfoA,
	} {
		_, got := forgeStatusPing(t, p, event.Nop, host, forgeProtocol)
		require.Equal(t, want, got, "host %q", host)
	}
	// A backend may answer by host, so forced hosts do not share an answer.
	b.mu.Lock()
	require.ElementsMatch(t, []string{"b.example.com", "other.example.com"}, b.hosts)
	b.mu.Unlock()
	a.mu.Lock()
	require.Equal(t, []string{"127.0.0.1"}, a.hosts)
	a.mu.Unlock()

	// Neither do protocol versions.
	forgeStatusPing(t, p, event.Nop, "localhost", 5)
	a.mu.Lock()
	require.Equal(t, []int{340, 5}, a.protocol)
	a.mu.Unlock()
}
