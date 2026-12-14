package proxy

import (
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-logr/logr"
	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/uuid"
)

type authTestRegistrar struct {
	unregistrations *atomic.Int32
}

func (authTestRegistrar) canRegisterConnection(*connectedPlayer) bool { return false }
func (authTestRegistrar) registerConnection(*connectedPlayer) bool    { return false }
func (r authTestRegistrar) unregisterConnection(*connectedPlayer) bool {
	if r.unregistrations != nil {
		r.unregistrations.Add(1)
	}
	return false
}

func newAuthRaceTestHandler(registrar playerRegistrar) (*authSessionHandler, *testMinecraftConn) {
	cfg := &config.Config{}
	p := &Proxy{cfg: cfg, log: logr.Discard(), event: event.New()}
	client := &testMinecraftConn{protocol: version.Minecraft_1_20_3.Protocol}
	inbound := newLoginInboundConn(&initialInbound{
		MinecraftConn: client,
		virtualHost:   &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565},
	})
	deps := &sessionHandlerDeps{
		proxy:          p,
		registrar:      registrar,
		eventMgr:       p.event,
		configProvider: fakeConfigProvider{cfg: cfg},
	}
	h := newAuthSessionHandler(
		inbound,
		&profile.GameProfile{ID: uuid.New(), Name: "AuthRace"},
		false,
		"",
		deps,
	).(*authSessionHandler)
	return h, client
}

// Activated now publishes the connected player atomically; Disconnected and
// HandlePacket must be able to race with that publication and with each other
// under -race without reading a torn plain pointer.
func TestAuthSessionHandlerConnectedPlayerConcurrentAccess(t *testing.T) {
	for i := 0; i < 20; i++ {
		h, _ := newAuthRaceTestHandler(authTestRegistrar{})
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(4)
		go func() {
			defer wg.Done()
			<-start
			h.Activated()
		}()
		go func() {
			defer wg.Done()
			<-start
			h.Disconnected()
		}()
		go func() {
			defer wg.Done()
			<-start
			h.Disconnected()
		}()
		go func() {
			defer wg.Done()
			<-start
			h.HandlePacket(&proto.PacketContext{Packet: &packet.StatusRequest{}})
		}()
		close(start)
		wg.Wait()
	}
}

func TestAuthSessionHandlerDisconnectedIsIdempotent(t *testing.T) {
	var unregistrations atomic.Int32
	h, client := newAuthRaceTestHandler(authTestRegistrar{unregistrations: &unregistrations})
	player := newConnectedPlayer(
		client,
		&profile.GameProfile{ID: uuid.New(), Name: "AuthRace"},
		&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 25565},
		0,
		false,
		nil,
		&sessionHandlerDeps{
			proxy:          h.proxy,
			registrar:      authTestRegistrar{unregistrations: &unregistrations},
			eventMgr:       h.eventMgr,
			configProvider: h.configProvider,
		},
	)
	h.connectedPlayer.Store(player)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			h.Disconnected()
		}()
	}
	close(start)
	wg.Wait()

	require.EqualValues(t, 1, unregistrations.Load(),
		"concurrent Disconnected calls must run teardown exactly once")
}

func TestAuthSessionHandlerHandlePacketUnexpectedBeforeActivatedDoesNotPanic(t *testing.T) {
	h, _ := newAuthRaceTestHandler(authTestRegistrar{})
	require.NotPanics(t, func() {
		h.HandlePacket(&proto.PacketContext{Packet: &packet.StatusRequest{}})
	})
}
