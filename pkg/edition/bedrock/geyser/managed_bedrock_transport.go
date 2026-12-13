//go:build !musl

package geyser

import (
	"fmt"
	"net"
	"strconv"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
)

// The transport rules themselves live in pkg/edition/bedrock/config
// (BedrockTransportBoth, ReadBedrockTransportSettings,
// EffectiveBedrockTransport) because both managed engines render them and this
// file cannot be that home: `managed` is a subpackage of this one, and on musl
// builds this whole file is compiled out while the java engine still needs the
// rules. The doc comment there explains why Gate never lets Geyser's NetherNet
// default decide the transport.
//
// This file keeps the geyserlite half: the names the rest of the package uses,
// and the sockets the managed runtime binds, which Gate probes before it spawns
// it.
const (
	// managedBedrockTransportBoth serves RakNet and NetherNet.
	managedBedrockTransportBoth = bconfig.BedrockTransportBoth
	// managedBedrockTransportNetherNet serves NetherNet only.
	managedBedrockTransportNetherNet = bconfig.BedrockTransportNetherNet
	// managedBedrockTransportRakNet is the pre-26.70 RakNet-only spelling. It is
	// kept so Gate can name it in an error instead of passing it through to a
	// migration that would quietly turn it into NetherNet.
	managedBedrockTransportRakNet = bconfig.BedrockTransportRakNet
)

// Listener roles name the socket in operator-facing bind conflicts.
const (
	managedBedrockRoleRakNet    = "RakNet"
	managedBedrockRoleWebRTC    = "NetherNet (WebRTC)"
	managedBedrockRoleSignaling = "NetherNet (built-in signaling)"
)

// managedBedrockListener is one socket the managed geyserlite runtime binds for
// Bedrock clients. Gate probes exactly these before spawning the runtime.
type managedBedrockListener struct {
	// Network is "udp" or "tcp", the two services Geyser splits the Bedrock
	// front door across.
	Network string
	// Addr is the listen address, e.g. "0.0.0.0:19133".
	Addr string
	// Role is the player-facing name of the service, used in errors.
	Role string
}

// managedBedrockSettings is the Bedrock listen shape an override map describes,
// read with Geyser's own rules for the keys that decide it.
type managedBedrockSettings = bconfig.BedrockTransportSettings

// readManagedBedrockSettings reads the Bedrock listen shape out of an override
// map. It reports false when a value is present but cannot be modelled; callers
// must then leave the decision to the runtime, exactly like
// managedBedrockListenAddr: guessing must never stop a working Gate.
func readManagedBedrockSettings(overrides map[string]any) (managedBedrockSettings, bool) {
	return bconfig.ReadBedrockTransportSettings(overrides)
}

// effectiveManagedBedrockOverrides returns a copy of the operator's overrides
// with the transport contract made explicit, so the Geyser-level default can
// never decide it. The copy matters: Gate compares ConfigOverrides across a
// config reload (pkg/edition/bedrock/proxy), so the configured map must not be
// rewritten in place.
//
// It fails closed on a value Gate can see is unusable, because the alternative
// is a runtime that starts healthy and serves no current Bedrock client.
func effectiveManagedBedrockOverrides(overrides map[string]any) (map[string]any, error) {
	effective, err := bconfig.EffectiveBedrockTransport(overrides)
	if err != nil {
		return nil, fmt.Errorf("bedrock.managed.configOverrides: %w", err)
	}
	return effective, nil
}

// managedBedrockListeners returns the sockets the managed geyserlite runtime
// binds for the effective override map. It reports false when the shape cannot
// be modelled, so the caller leaves the proof to the runtime.
//
// This is the whole point of the transport pin: the UDP port Gate has always
// probed is only the RakNet front door. With NetherNet-only it stays bound (by
// WebRTC) while RakNet players are gone, so the probe has to know which
// transport is rendered - and with `both` it has to know about the signaling
// TCP and WebRTC UDP sides too, or a NetherNet-only outage looks healthy.
func managedBedrockListeners(overrides map[string]any) ([]managedBedrockListener, bool) {
	settings, ok := readManagedBedrockSettings(overrides)
	if !ok {
		return nil, false
	}
	transport := settings.Transport
	if transport == "" {
		// The caller must pass effective overrides; an unresolved transport is
		// exactly the state this file exists to prevent, so do not guess.
		return nil, false
	}

	udp := func(port int, role string) managedBedrockListener {
		return managedBedrockListener{
			Network: "udp",
			Addr:    net.JoinHostPort(settings.Address, strconv.Itoa(port)),
			Role:    role,
		}
	}

	var listeners []managedBedrockListener
	if transport == managedBedrockTransportBoth || transport == managedBedrockTransportRakNet {
		listeners = append(listeners, udp(settings.Port, managedBedrockRoleRakNet))
	}
	if transport == managedBedrockTransportBoth || transport == managedBedrockTransportNetherNet {
		webRTCPort := settings.WebRTCPort
		if webRTCPort == 0 {
			webRTCPort = settings.Port
		}
		listeners = append(listeners, udp(webRTCPort, managedBedrockRoleWebRTC))

		// Built-in signaling owns the TCP side. It is skipped when the operator
		// moved signaling to the external service, which binds no local port.
		mode := settings.SignalingMode
		if mode == "" {
			mode = "builtin"
		}
		if mode == "builtin" || mode == "hybrid" {
			signalingPort := settings.SignalingPort
			if signalingPort == 0 {
				signalingPort = settings.Port
			}
			listeners = append(listeners, managedBedrockListener{
				Network: "tcp",
				Addr:    net.JoinHostPort(settings.Address, strconv.Itoa(signalingPort)),
				Role:    managedBedrockRoleSignaling,
			})
		}
	}

	return dedupeManagedBedrockListeners(listeners), true
}

// dedupeManagedBedrockListeners drops repeated socket/role pairs so a single
// held port is reported once, by the service that owns it first.
func dedupeManagedBedrockListeners(listeners []managedBedrockListener) []managedBedrockListener {
	seen := make(map[string]struct{}, len(listeners))
	unique := listeners[:0]
	for _, listener := range listeners {
		key := listener.Network + " " + listener.Addr
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, listener)
	}
	return unique
}
