//go:build !musl

package geyser

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Geyser 26.70 makes NetherNet the default transport and removes the
// RakNet-only transport (upstream 014d8bb529 + 64bb3993b4, carried into
// geyserlite's Geyser pin together with the Bedrock 26.70 / protocol 2259
// ceiling): Transport is now nethernet|both, and a `transport: raknet` value is
// rewritten to `nethernet` wherever Geyser finds it, with an operator warning.
//
// A managed runtime that leaves bedrock.transport unset therefore inherits
// NetherNet-only, and the reported failure is silent: Gate's listener is
// healthy, the runtime is healthy, the configured Bedrock UDP port is still
// bound (NetherNet's WebRTC side takes the same port number), yet every RakNet
// client - every Bedrock client that still speaks it - can no longer join.
//
// Gate therefore never lets Geyser's default decide. For the managed geyserlite
// engine Gate renders an explicit `transport: both`, which keeps RakNet on the
// configured bedrock.port (UDP) and adds NetherNet on the TCP side of the same
// port number (built-in signaling) plus a WebRTC UDP port. `both` needs those
// two distinct UDP ports, so Gate derives bedrock.webrtc-port as
// bedrock.port + 1 unless the operator set one; Geyser itself refuses to start
// NetherNet when they collide (NetherNetServer: "RakNet and NetherNet each need
// their own UDP port"), which is the silent half of this failure Gate must not
// inherit.
//
// Every value here stays overridable through
// bedrock.managed.configOverrides.bedrock: an operator who writes transport,
// webrtc-port or signaling decides it, and Gate only fills in what is missing.
const (
	// managedBedrockTransportBoth serves RakNet and NetherNet.
	managedBedrockTransportBoth = "both"
	// managedBedrockTransportNetherNet serves NetherNet only.
	managedBedrockTransportNetherNet = "nethernet"
	// managedBedrockTransportRakNet is the pre-26.70 RakNet-only spelling. It is
	// kept so Gate can name it in an error instead of passing it through to a
	// migration that would quietly turn it into NetherNet.
	managedBedrockTransportRakNet = "raknet"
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
type managedBedrockSettings struct {
	// Address and Port are bedrock.address/bedrock.port (defaults 0.0.0.0:19132).
	Address string
	Port    int
	// Transport is bedrock.transport, "" when the override map sets none.
	Transport string
	// WebRTCPort is bedrock.webrtc-port, 0 when unset (Geyser then uses Port).
	WebRTCPort int
	// SignalingMode is bedrock.signaling.mode, "" when unset (Geyser: builtin).
	SignalingMode string
	// SignalingPort is bedrock.signaling.port, 0 when unset (Geyser: Port).
	SignalingPort int
}

// readManagedBedrockSettings reads the Bedrock listen shape out of an override
// map. It reports false when a value is present but cannot be modelled; callers
// must then leave the decision to the runtime, exactly like
// managedBedrockListenAddr: guessing must never stop a working Gate.
func readManagedBedrockSettings(overrides map[string]any) (managedBedrockSettings, bool) {
	settings := managedBedrockSettings{
		Address: managedBedrockDefaultAddress,
		Port:    managedBedrockDefaultPort,
	}

	bedrock, ok := managedBedrockMap(overrides)
	if !ok {
		return managedBedrockSettings{}, false
	}

	if raw, present := bedrock["address"]; present {
		value, ok := bedrockAddressValue(raw)
		if !ok {
			return managedBedrockSettings{}, false
		}
		if value != "" {
			settings.Address = value
		}
	}
	if raw, present := bedrock["port"]; present {
		value, ok := bedrockPortValue(raw)
		if !ok {
			return managedBedrockSettings{}, false
		}
		settings.Port = value
	}
	if raw, present := bedrock["transport"]; present {
		value, ok := raw.(string)
		if !ok {
			return managedBedrockSettings{}, false
		}
		settings.Transport = strings.ToLower(strings.TrimSpace(value))
	}
	if raw, present := bedrock["webrtc-port"]; present {
		value, ok := bedrockPortValue(raw)
		if !ok {
			return managedBedrockSettings{}, false
		}
		settings.WebRTCPort = value
	}

	signaling, _ := bedrock["signaling"].(map[string]any)
	if raw, present := signaling["mode"]; present {
		value, ok := raw.(string)
		if !ok {
			return managedBedrockSettings{}, false
		}
		settings.SignalingMode = strings.ToLower(strings.TrimSpace(value))
	}
	if raw, present := signaling["port"]; present {
		value, ok := bedrockPortValue(raw)
		if !ok {
			return managedBedrockSettings{}, false
		}
		settings.SignalingPort = value
	}

	return settings, true
}

// managedBedrockMap returns the bedrock override mapping. A missing node yields
// an empty map; a node that is present but not a mapping yields ok=false,
// because deep-merging a scalar over Geyser's bedrock section replaces it and
// there is nothing left to render a transport into.
func managedBedrockMap(overrides map[string]any) (map[string]any, bool) {
	raw, present := overrides["bedrock"]
	if !present || raw == nil {
		return map[string]any{}, true
	}
	bedrock, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}
	return bedrock, true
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
	bedrock, ok := managedBedrockMap(overrides)
	if !ok {
		return nil, fmt.Errorf("bedrock.managed.configOverrides.bedrock must be a mapping, not %T: "+
			"overriding it with a scalar replaces Geyser's whole bedrock section, so Gate cannot render the "+
			"transport contract", overrides["bedrock"])
	}
	settings, ok := readManagedBedrockSettings(overrides)
	if !ok {
		return nil, fmt.Errorf("bedrock.managed.configOverrides: cannot read the Geyser Bedrock listener; " +
			"bedrock.address, bedrock.port and bedrock.webrtc-port must be an address and port numbers")
	}

	effective := make(map[string]any, len(overrides)+1)
	for key, value := range overrides {
		effective[key] = value
	}
	rendered := make(map[string]any, len(bedrock)+2)
	for key, value := range bedrock {
		rendered[key] = value
	}

	transport := settings.Transport
	if transport == "" {
		transport = managedBedrockTransportBoth
	}
	switch transport {
	case managedBedrockTransportBoth, managedBedrockTransportNetherNet, managedBedrockTransportRakNet:
	default:
		return nil, fmt.Errorf("bedrock.managed.configOverrides.bedrock.transport = %q is not a Geyser transport; "+
			"use %q to serve RakNet and NetherNet, or %q to serve NetherNet only",
			settings.Transport, managedBedrockTransportBoth, managedBedrockTransportNetherNet)
	}
	rendered["transport"] = transport

	if transport != managedBedrockTransportRakNet {
		webRTC := settings.WebRTCPort
		if webRTC == 0 && transport == managedBedrockTransportBoth {
			// Geyser serves RakNet on bedrock.port over UDP, so `both` needs the
			// WebRTC side on a different UDP port; leaving webrtc-port unset would
			// make NetherNet refuse to start for every operator.
			webRTC = settings.Port + 1
			if webRTC > 65535 {
				return nil, fmt.Errorf("bedrock.managed.configOverrides.bedrock.port = %d leaves no room for the "+
					"NetherNet WebRTC port; set bedrock.webrtc-port to a free UDP port", settings.Port)
			}
			rendered["webrtc-port"] = webRTC
		}
		if webRTC != 0 && webRTC == settings.Port && transport == managedBedrockTransportBoth {
			return nil, fmt.Errorf("bedrock.managed.configOverrides.bedrock.webrtc-port = %d collides with bedrock.port; "+
				"Geyser serves RakNet on bedrock.port over UDP and NetherNet over WebRTC on another UDP port, "+
				"so the two must differ", webRTC)
		}
	}

	effective["bedrock"] = rendered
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
