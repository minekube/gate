package proxy

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/robinbraemer/event"
	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/edition/java/config"
	"go.minekube.com/gate/pkg/edition/java/netmc"
	"go.minekube.com/gate/pkg/edition/java/profile"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/edition/java/proto/version"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/configutil"
	"go.minekube.com/gate/pkg/util/uuid"
)

func newNameReservationTestProxy(change func(*config.Config)) *Proxy {
	p := newDuplicateLoginTestProxy()
	p.cfg.OnlineMode = true
	p.cfg.OfflineModeUsernameBlacklistOnlinePlayers = true
	if change != nil {
		change(p.cfg)
	}
	return p
}

func newAuthenticatedTestPlayer(p *Proxy, conn netmc.MinecraftConn, name string) *connectedPlayer {
	player := newDuplicateLoginTestPlayer(p, conn, name, uuid.New())
	player.authenticated = true
	return player
}

func newOfflineTestPlayer(p *Proxy, name string) *connectedPlayer {
	return newDuplicateLoginTestPlayer(p, newDuplicateLoginTestConn(state.Login), name, uuid.OfflinePlayerUUID(name))
}

func TestOnlinePlayerNameIsReserved(t *testing.T) {
	for name, kickExisting := range map[string]bool{"kick existing": true, "refuse duplicates": false} {
		// An authenticated player who has not reached play would otherwise be superseded.
		for _, registry := range []*state.Registry{state.Play, state.Login} {
			t.Run(name+"/"+registry.State.String(), func(t *testing.T) {
				p := newNameReservationTestProxy(func(c *config.Config) { c.OnlineModeKickExistingPlayers = kickExisting })
				owner := newAuthenticatedTestPlayer(p, newDuplicateLoginTestConn(registry), "Alice")
				require.True(t, p.registerConnection(owner))

				intruder := newOfflineTestPlayer(p, "aLICE")
				require.False(t, p.canRegisterConnection(intruder))
				require.False(t, p.registerConnection(intruder))
				require.True(t, p.nameReservedByOnlinePlayer(intruder), "decides the reason the player gets")

				require.True(t, owner.Active())
				require.Equal(t, 1, p.PlayerCount())
				require.Equal(t, Player(owner), p.PlayerByName("alice"))

				require.True(t, p.canRegisterConnection(newOfflineTestPlayer(p, "Bob")))
			})
		}
	}
}

func TestOnlinePlayerNameIsNotReservedByDefault(t *testing.T) {
	require.False(t, config.DefaultConfig.OfflineModeUsernameBlacklistOnlinePlayers)

	p := newNameReservationTestProxy(func(c *config.Config) {
		c.OfflineModeUsernameBlacklistOnlinePlayers = false
		c.OnlineModeKickExistingPlayers = true
	})
	require.True(t, p.registerConnection(newAuthenticatedTestPlayer(p, newDuplicateLoginTestConn(state.Play), "Alice")))
	require.True(t, p.canRegisterConnection(newOfflineTestPlayer(p, "Alice")))
}

func TestOnlinePlayerNameReservationEndsWithTheSession(t *testing.T) {
	for name, end := range map[string]func(*connectedPlayer){
		"closed":       func(owner *connectedPlayer) { _ = owner.Close() },
		"being kicked": func(owner *connectedPlayer) { owner.disconnecting.Store(true) },
	} {
		t.Run(name, func(t *testing.T) {
			p := newNameReservationTestProxy(nil)
			owner := newAuthenticatedTestPlayer(p, newDuplicateLoginTestConn(state.Play), "Alice")
			require.True(t, p.registerConnection(owner))
			end(owner) // the teardown has not unregistered the player yet

			next := newOfflineTestPlayer(p, "Alice")
			require.True(t, p.canRegisterConnection(next))
			require.True(t, p.registerConnection(next))
		})
	}
}

func TestOnlinePlayerNameReservationExemptions(t *testing.T) {
	kick := func(c *config.Config) { c.OnlineModeKickExistingPlayers = true }

	t.Run("an offline player reserves nothing", func(t *testing.T) {
		p := newNameReservationTestProxy(kick)
		require.True(t, p.registerConnection(newOfflineTestPlayer(p, "Alice")))
		require.True(t, p.canRegisterConnection(newAuthenticatedTestPlayer(p, newDuplicateLoginTestConn(state.Login), "Alice")))
	})
	t.Run("the authenticated player may reconnect", func(t *testing.T) {
		p := newNameReservationTestProxy(kick)
		owner := newAuthenticatedTestPlayer(p, newDuplicateLoginTestConn(state.Play), "Alice")
		require.True(t, p.registerConnection(owner))
		again := newAuthenticatedTestPlayer(p, newDuplicateLoginTestConn(state.Login), "Alice")
		again.profile.ID = owner.ID()
		require.False(t, p.nameReservedByOnlinePlayer(again))
		// The same identity through an extension's own login, e.g. a linked account.
		again.authenticated = false
		require.False(t, p.nameReservedByOnlinePlayer(again))
	})
	t.Run("scope connect leaves direct joins alone", func(t *testing.T) {
		p := newNameReservationTestProxy(func(c *config.Config) {
			c.OfflineModeUsernameBlacklistScope = config.OfflineModeUsernameBlacklistScopeConnect
		})
		require.True(t, p.registerConnection(newAuthenticatedTestPlayer(p, newDuplicateLoginTestConn(state.Play), "Alice")))
		direct := newOfflineTestPlayer(p, "Alice")
		require.False(t, p.nameReservedByOnlinePlayer(direct))

		server, client := net.Pipe()
		defer client.Close()
		tunnel, _ := netmc.NewMinecraftConn(t.Context(), &blacklistIngressConn{Conn: server}, 0, time.Second, time.Second, -1, nil)
		direct.MinecraftConn = tunnel
		require.True(t, p.nameReservedByOnlinePlayer(direct))
	})
}

// concurrentKickConn can be kicked by several logins at once, like a real connection.
type concurrentKickConn struct{ *duplicateLoginTestConn }

func (concurrentKickConn) WritePacket(proto.Packet) error { return nil }

// Whichever login registers first, an offline one must not take over the name once
// the authenticated player has it.
func TestOnlinePlayerNameReservationIsRaceFree(t *testing.T) {
	for range 50 {
		p := newNameReservationTestProxy(func(c *config.Config) { c.OnlineModeKickExistingPlayers = true })
		owner := newAuthenticatedTestPlayer(p, newDuplicateLoginTestConn(state.Login), "Alice")
		players := []*connectedPlayer{owner}
		for range 4 {
			intruder := newOfflineTestPlayer(p, "Alice")
			intruder.MinecraftConn = concurrentKickConn{newDuplicateLoginTestConn(state.Login)}
			players = append(players, intruder)
		}
		for _, player := range players {
			require.True(t, p.canRegisterConnection(player), "nobody has registered yet")
		}
		var wg sync.WaitGroup
		for _, player := range players {
			wg.Go(func() { p.registerConnection(player) })
		}
		wg.Wait()
		require.Equal(t, Player(owner), p.PlayerByName("Alice"))
	}
}

// The login path decides who is authenticated: here a Connect tunnel supplies the
// verified identity, so Gate itself did not ask Mojang and OnlineMode is false.
func TestOnlinePlayerNameReservationLoginPath(t *testing.T) {
	cfg := config.DefaultConfig
	cfg.OnlineMode = true
	cfg.OnlineModeKickExistingPlayers = true
	cfg.OfflineModeUsernameBlacklistOnlinePlayers = true
	cfg.OfflineModeUsernameBlacklistReason = &configutil.TextComponent{Content: blacklistReasonText}
	cfg.Compression.Threshold = -1
	cfg.Servers = map[string]string{"lobby": "127.0.0.1:1"}
	cfg.Try = []string{"lobby"}

	mgr := event.New()
	p, err := New(Options{Config: &cfg, EventMgr: mgr})
	require.NoError(t, err)
	require.NoError(t, p.init())
	release := make(chan struct{})
	defer close(release)
	// Keep the players online without a backend.
	event.Subscribe(mgr, 0, func(*PlayerChooseInitialServerEvent) { <-release })

	login := func(name string, id uuid.UUID) (packetID int, data []byte) {
		client, server := net.Pipe()
		t.Cleanup(func() { _ = client.Close() })
		go p.HandleConn(&blacklistIngressConn{Conn: server, gp: &profile.GameProfile{ID: id, Name: name}})
		require.NoError(t, client.SetDeadline(time.Now().Add(10*time.Second)))
		require.NoError(t, writeTunnelHandshake(client, "play.test", 25565, int(version.Minecraft_1_20.Protocol)))
		require.NoError(t, writeServerLogin(client, name))
		packetID, data, err := readPacket(client)
		require.NoError(t, err)
		return packetID, data
	}

	id, _ := login("Alice", uuid.New())
	require.Equal(t, 0x02, id, "the authenticated player logs in")
	id, data := login("alice", uuid.OfflinePlayerUUID("alice"))
	require.Equal(t, 0x00, id, "the offline player is refused")
	require.Contains(t, string(data), blacklistReasonText)
	id, _ = login("Bob", uuid.OfflinePlayerUUID("Bob"))
	require.Equal(t, 0x02, id, "other offline players still log in")
	require.False(t, p.PlayerByName("Alice").OnlineMode())
}
