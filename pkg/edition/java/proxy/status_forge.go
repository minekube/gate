package proxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"go.minekube.com/gate/pkg/edition/java/forge/modinfo"
	"go.minekube.com/gate/pkg/edition/java/internal/protoutil"
	"go.minekube.com/gate/pkg/edition/java/ping"
	"go.minekube.com/gate/pkg/edition/java/proto/codec"
	"go.minekube.com/gate/pkg/edition/java/proto/packet"
	"go.minekube.com/gate/pkg/edition/java/proto/state"
	"go.minekube.com/gate/pkg/gate/proto"
	"go.minekube.com/gate/pkg/util/netutil"
	"golang.org/x/sync/singleflight"
)

const (
	// forgeStatusTimeout bounds one backend lookup from dial to answer.
	forgeStatusTimeout = time.Second
	// forgeStatusBudget is how long a ping may spend on backends before it stops
	// asking further ones, so hanging backends cannot stall the server list.
	forgeStatusBudget = 2 * time.Second
	// forgeStatusTTL is how long an answer, or the lack of one, is reused.
	// It matches the default ping cache of Lite routes.
	forgeStatusTTL = 10 * time.Second
	// forgeStatusCapacity bounds the number of cached answers.
	forgeStatusCapacity = 1024
)

type forgeStatusMetadata struct {
	ModInfo      *modinfo.ModInfo `json:"modinfo"`
	ForgeData    json.RawMessage  `json:"forgeData"`
	NeoForgeData json.RawMessage  `json:"neoforgeData"`
}

// forgeStatusKey holds everything a backend can base its answer on, so pings
// only share an answer to the same question. No part is free client input: host
// is a configured forced host or empty, protocol is a supported version.
type forgeStatusKey struct {
	addr     string
	host     string
	protocol proto.Protocol
}

// forgeStatusCache shares backend lookups between pings. Without it every ping
// from the internet would open a connection to a backend.
type forgeStatusCache struct {
	items *ttlcache.Cache[forgeStatusKey, *forgeStatusMetadata] // nil value: no mod metadata
	group singleflight.Group
}

func newForgeStatusCache(ttl time.Duration) *forgeStatusCache {
	return &forgeStatusCache{items: ttlcache.New(
		ttlcache.WithTTL[forgeStatusKey, *forgeStatusMetadata](ttl),
		ttlcache.WithCapacity[forgeStatusKey, *forgeStatusMetadata](forgeStatusCapacity),
		ttlcache.WithDisableTouchOnHit[forgeStatusKey, *forgeStatusMetadata](),
	)}
}

// load returns the cached answer for key or runs query once for all callers
// waiting for it.
func (c *forgeStatusCache) load(key forgeStatusKey, query func() *forgeStatusMetadata) *forgeStatusMetadata {
	loader := ttlcache.LoaderFunc[forgeStatusKey, *forgeStatusMetadata](
		func(items *ttlcache.Cache[forgeStatusKey, *forgeStatusMetadata], key forgeStatusKey) *ttlcache.Item[forgeStatusKey, *forgeStatusMetadata] {
			// Another lookup may have finished after this caller missed.
			if item := items.Get(key, ttlcache.WithLoader[forgeStatusKey, *forgeStatusMetadata](nil)); item != nil {
				return item
			}
			return items.Set(key, query(), ttlcache.DefaultTTL)
		})
	return c.items.Get(key, ttlcache.WithLoader[forgeStatusKey, *forgeStatusMetadata](
		ttlcache.NewSuppressedLoader(loader, &c.group))).Value()
}

// populateForgeStatus enriches Gate's local advertisement before PingEvent.
// The servers a player joining through the same host would try are asked in that
// order; metadata from different backends must not be combined into a mod list no
// individual server runs.
func (h *statusSessionHandler) populateForgeStatus(local *ping.ServerPing) {
	cfg := h.proxy.config()
	if !cfg.AnnounceForgeEnabled() {
		return
	}
	host := virtualHostname(h.inbound.VirtualHost())
	servers, forced := serversToTry(cfg, host)
	if !forced {
		host = "" // arbitrary client input must not reach the cache key
	}

	start := time.Now()
	for _, name := range servers {
		if time.Since(start) >= forgeStatusBudget {
			return
		}
		server := h.proxy.Server(name)
		if server == nil {
			continue
		}
		// Join-only dialers need an authenticated Player, which a status
		// connection does not have. Do not bypass their custom transport.
		if _, custom := server.ServerInfo().(ServerDialer); custom {
			continue
		}
		if _, custom := server.(ServerDialer); custom {
			continue
		}
		addr := server.ServerInfo().Addr()
		key := forgeStatusKey{addr: addr.String(), host: host, protocol: local.Version.Protocol}
		metadata := h.proxy.forgeStatus.load(key, func() *forgeStatusMetadata {
			metadata, err := h.queryForgeStatus(addr, host, key.protocol, cfg.ProxyProtocolBackend)
			if err != nil {
				h.log.V(1).Info("could not query backend mod list", "server", name, "error", err)
				return nil
			}
			if metadata.ModInfo == nil && !hasStatusMetadata(metadata.ForgeData) && !hasStatusMetadata(metadata.NeoForgeData) {
				return nil
			}
			return metadata
		})
		if metadata == nil {
			continue
		}
		if metadata.ModInfo != nil {
			// PingEvent subscribers may edit the ping, so do not hand out the
			// shared answer. The list must be an array even when empty.
			local.ModInfo = &modinfo.ModInfo{
				Type: metadata.ModInfo.Type,
				Mods: append([]modinfo.Mod{}, metadata.ModInfo.Mods...),
			}
		}
		for key, data := range map[string]json.RawMessage{"forgeData": metadata.ForgeData, "neoforgeData": metadata.NeoForgeData} {
			if hasStatusMetadata(data) {
				if local.Extra == nil {
					local.Extra = make(map[string]json.RawMessage)
				}
				local.Extra[key] = bytes.Clone(data)
			}
		}
		return
	}
}

func hasStatusMetadata(data json.RawMessage) bool {
	return len(data) != 0 && string(data) != "null"
}

// queryForgeStatus asks one backend for its status. Its result is shared, so it
// is bounded by its own timeout and not by the ping that happened to start it.
func (h *statusSessionHandler) queryForgeStatus(addr net.Addr, host string, protocol proto.Protocol, proxyHeader bool) (*forgeStatusMetadata, error) {
	deadline := time.Now().Add(forgeStatusTimeout)
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.Dial("tcp", addr.String())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	if proxyHeader {
		if _, err := protoutil.ProxyHeader(h.inbound.RemoteAddr(), conn.RemoteAddr()).WriteTo(conn); err != nil {
			return nil, err
		}
	}
	if host == "" {
		host = netutil.Host(addr)
	}
	enc := codec.NewEncoder(conn, proto.ServerBound, h.log.V(2))
	enc.SetProtocol(protocol)
	if _, err := enc.WritePacket(&packet.Handshake{
		ProtocolVersion: int(protocol), ServerAddress: host,
		Port: int(netutil.Port(addr)), NextStatus: 1,
	}); err != nil {
		return nil, err
	}
	enc.SetState(state.Status)
	if _, err := enc.WritePacket(&packet.StatusRequest{}); err != nil {
		return nil, err
	}
	dec := codec.NewDecoder(conn, proto.ClientBound, h.log.V(2))
	dec.SetProtocol(protocol)
	dec.SetState(state.Status)
	pc, err := dec.Decode()
	// Some Forge mods append data to the response, which Lite tolerates as well.
	if err != nil && !errors.Is(err, proto.ErrDecoderLeftBytes) {
		return nil, err
	}
	response, ok := pc.Packet.(*packet.StatusResponse)
	if !ok {
		return nil, fmt.Errorf("expected status response, got %T", pc.Packet)
	}
	var metadata forgeStatusMetadata
	if err := json.Unmarshal([]byte(response.Status), &metadata); err != nil {
		return nil, err
	}
	return &metadata, nil
}
