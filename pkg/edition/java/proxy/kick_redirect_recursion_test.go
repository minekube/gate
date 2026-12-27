package proxy

import (
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"

	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/util/configutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

// handleKickEventStackDepth counts handleKickEvent frames currently on the
// calling goroutine's stack. Called from a KickedFromServerEvent listener it
// sees the handling depth of the event being fired.
func handleKickEventStackDepth() int32 {
	buf := make([]byte, 64<<10)
	n := runtime.Stack(buf, false)
	var depth int32
	for _, line := range strings.Split(string(buf[:n]), "\n") {
		if strings.Contains(line, "handleKickEvent(") {
			depth++
		}
	}
	return depth
}

// A listener that always answers KickedFromServerEvent with a redirect to a
// target that fails must not make Gate handle each follow-up kick from inside
// the previous handleKickEvent frame. Production hit this with a redirect
// target that stalled in CONFIG: every timeout fired another event, the
// listener redirected again, and the synchronous recursion held one in-flight
// connection's state per nested frame until the client disconnected.
//
// The chain is still followed, one event after another, but the stack depth of
// handleKickEvent stays at one and the chain can end in a normal disconnect.
func TestKickedFromServerRedirectsAreHandledIteratively(t *testing.T) {
	const (
		redirectLimit = 3
		connTimeout   = 80 * time.Millisecond
	)

	hub := newBlackHoleBackend(t)
	defer hub.close()

	cfg := config.DefaultConfig
	cfg.Bind = "127.0.0.1:0"
	cfg.OnlineMode = false
	cfg.Forwarding.Mode = config.NoneForwardingMode
	cfg.Compression.Threshold = -1
	cfg.ConnectionTimeout = configutil.Duration(connTimeout)
	cfg.ReadTimeout = configutil.Duration(10 * time.Second)
	cfg.Servers = map[string]string{
		"smp": "127.0.0.1:25565",
		"hub": hub.addr(),
	}
	cfg.Try = nil
	cfg.FailoverOnUnexpectedServerDisconnect = true

	p, err := New(Options{Config: &cfg, EventMgr: event.New()})
	require.NoError(t, err)
	logs := &logCapture{}
	p.log = funcr.New(logs.log, funcr.Options{Verbosity: 1})
	require.NoError(t, p.init())

	var (
		events   atomic.Int32
		maxDepth atomic.Int32
	)
	event.Subscribe(p.Event(), 0, func(e *KickedFromServerEvent) {
		n := events.Add(1)
		d := handleKickEventStackDepth()
		for {
			old := maxDepth.Load()
			if d <= old || maxDepth.CompareAndSwap(old, d) {
				break
			}
		}
		if n <= redirectLimit {
			e.SetResult(&RedirectPlayerKickResult{Server: p.Server("hub")})
			return
		}
		e.SetResult(&DisconnectPlayerKickResult{})
	})

	player, _ := placedPlayer(t, p, "RedirectChain", uuid.New(), 50*time.Millisecond)
	kicked := make(chan struct{})
	go func() {
		defer close(kicked)
		kickPlayerFromEndpoint(p, player)
	}()

	select {
	case <-kicked:
	case <-time.After(10 * time.Second):
		t.Fatalf("kick redirect chain did not finish: events=%d maxDepth=%d\nproxy log:\n%s",
			events.Load(), maxDepth.Load(), strings.Join(logs.snapshot(), "\n"))
	}
	waitForPlayerCountIn(t, p, 0, 5*time.Second, logs)

	require.EqualValues(t, redirectLimit+1, events.Load(),
		"each failed redirect must fire the next KickedFromServerEvent")
	require.EqualValues(t, 1, maxDepth.Load(),
		"handleKickEvent must not nest synchronously (%d frames observed on one goroutine)\nproxy log:\n%s",
		maxDepth.Load(), strings.Join(logs.snapshot(), "\n"))
}
