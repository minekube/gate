package config

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Geyser 26.70 makes NetherNet the default transport and removes the
// RakNet-only transport (upstream 014d8bb529 + 64bb3993b4): Transport is now
// nethernet|both, and a `transport: raknet` value is rewritten to `nethernet`
// wherever Geyser finds it, with an operator warning.
//
// A managed runtime that leaves bedrock.transport unset therefore inherits
// NetherNet-only, and the reported failure is silent: Gate's listener is
// healthy, the runtime is healthy, the configured Bedrock UDP port is still
// bound (NetherNet's WebRTC side takes the same port number), yet every RakNet
// client - every Bedrock client that still speaks it - can no longer join.
//
// Gate therefore never lets Geyser's default decide, on either managed engine:
// the geyserlite engine renders these values through
// bedrock.managed.configOverrides, and the java engine renders them into the
// config.yml template it writes before spawning the jar. Both call
// EffectiveBedrockTransport, which is why the rules live here instead of in
// either engine: `managed` is a subpackage of `geyser`, and on musl builds the
// geyserlite half does not exist at all while the java engine still does.
//
// Gate renders an explicit `transport: both`, which keeps RakNet on the
// configured bedrock.port (UDP) and adds NetherNet on the TCP side of the same
// port number (built-in signaling) plus a WebRTC UDP port. `both` needs those
// two distinct UDP ports, so Gate derives bedrock.webrtc-port as
// bedrock.port + 1 unless the operator set one; Geyser itself refuses to start
// NetherNet when they collide (NetherNetServer: "RakNet and NetherNet each need
// their own UDP port"), which is the silent half of this failure Gate must not
// inherit.
//
// Every value stays overridable: an operator who writes transport, webrtc-port
// or signaling decides it, and Gate only fills in what is missing.
const (
	// BedrockTransportBoth serves RakNet and NetherNet.
	BedrockTransportBoth = "both"
	// BedrockTransportNetherNet serves NetherNet only.
	BedrockTransportNetherNet = "nethernet"
	// BedrockTransportRakNet is the pre-26.70 RakNet-only spelling. It is kept
	// so Gate can name it in an error or a warning instead of passing it
	// through to a migration that would quietly turn it into NetherNet.
	BedrockTransportRakNet = "raknet"

	// DefaultBedrockAddress is the interface Geyser binds when the config names
	// none.
	DefaultBedrockAddress = "0.0.0.0"
	// DefaultBedrockPort is the Bedrock UDP port Geyser binds when the config
	// names none.
	DefaultBedrockPort = 19132
)

// BedrockTransportSettings is the Bedrock listen shape a Geyser config describes,
// read with Geyser's own rules for the keys that decide it.
type BedrockTransportSettings struct {
	// Address and Port are bedrock.address/bedrock.port (defaults 0.0.0.0:19132).
	Address string
	Port    int
	// Transport is bedrock.transport, "" when the config sets none.
	Transport string
	// WebRTCPort is bedrock.webrtc-port, 0 when unset (Geyser then uses Port).
	WebRTCPort int
	// SignalingMode is bedrock.signaling.mode, "" when unset (Geyser: builtin).
	SignalingMode string
	// SignalingPort is bedrock.signaling.port, 0 when unset (Geyser: Port).
	SignalingPort int
}

// ReadBedrockTransportSettings reads the Bedrock listen shape out of a Geyser
// config map. It reports false when a value is present but cannot be modelled;
// callers must then leave the decision to the runtime, exactly like a listener
// probe: guessing must never stop a working Gate.
func ReadBedrockTransportSettings(configMap map[string]any) (BedrockTransportSettings, bool) {
	settings := BedrockTransportSettings{
		Address: DefaultBedrockAddress,
		Port:    DefaultBedrockPort,
	}

	bedrock, ok := bedrockMap(configMap)
	if !ok {
		return BedrockTransportSettings{}, false
	}

	if raw, present := bedrock["address"]; present {
		value, ok := ParseBedrockAddress(raw)
		if !ok {
			return BedrockTransportSettings{}, false
		}
		if value != "" {
			settings.Address = value
		}
	}
	if raw, present := bedrock["port"]; present {
		value, ok := ParseBedrockPort(raw)
		if !ok {
			return BedrockTransportSettings{}, false
		}
		settings.Port = value
	}
	if raw, present := bedrock["transport"]; present {
		value, ok := raw.(string)
		if !ok {
			return BedrockTransportSettings{}, false
		}
		settings.Transport = strings.ToLower(strings.TrimSpace(value))
	}
	if raw, present := bedrock["webrtc-port"]; present {
		value, ok := ParseBedrockPort(raw)
		if !ok {
			return BedrockTransportSettings{}, false
		}
		settings.WebRTCPort = value
	}

	signaling, _ := bedrock["signaling"].(map[string]any)
	if raw, present := signaling["mode"]; present {
		value, ok := raw.(string)
		if !ok {
			return BedrockTransportSettings{}, false
		}
		settings.SignalingMode = strings.ToLower(strings.TrimSpace(value))
	}
	if raw, present := signaling["port"]; present {
		value, ok := ParseBedrockPort(raw)
		if !ok {
			return BedrockTransportSettings{}, false
		}
		settings.SignalingPort = value
	}

	return settings, true
}

// BedrockSection returns the bedrock mapping of a Geyser config map. A missing
// node yields an empty map; a node that is present but not a mapping yields
// ok=false, because deep-merging a scalar over Geyser's bedrock section replaces
// it and there is nothing left to render a transport into.
func BedrockSection(configMap map[string]any) (map[string]any, bool) {
	return bedrockMap(configMap)
}

func bedrockMap(configMap map[string]any) (map[string]any, bool) {
	raw, present := configMap["bedrock"]
	if !present || raw == nil {
		return map[string]any{}, true
	}
	bedrock, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}
	return bedrock, true
}

// ParseBedrockAddress coerces a bedrock.address value.
func ParseBedrockAddress(raw any) (string, bool) {
	value, ok := raw.(string)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(value), true
}

// ParseBedrockPort coerces a bedrock port value, accepting the integer types a
// YAML or JSON decode can produce plus a numeric string, and rejecting anything
// outside the port range. json.Number is kept because Gate's HTTP config API
// decodes JSON with UseNumber, so a merge patch carries ports that way.
func ParseBedrockPort(raw any) (int, bool) {
	var text string
	switch value := raw.(type) {
	case int:
		text = strconv.Itoa(value)
	case int64:
		text = strconv.FormatInt(value, 10)
	case uint64:
		text = strconv.FormatUint(value, 10)
	case float64:
		if value != math.Trunc(value) {
			return 0, false
		}
		text = strconv.FormatFloat(value, 'f', -1, 64)
	case json.Number:
		text = value.String()
	case string:
		text = strings.TrimSpace(value)
	default:
		return 0, false
	}

	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		return 0, false
	}
	return port, true
}

// EffectiveBedrockTransport returns a copy of a Geyser config map with the
// transport contract made explicit, so the Geyser-level default can never
// decide it. The copy matters: Gate compares ConfigOverrides across a config
// reload (pkg/edition/bedrock/proxy), so the configured map must not be
// rewritten in place.
//
// It fails closed on a value Gate can see is unusable, because the alternative
// is a runtime that starts healthy and serves no current Bedrock client.
func EffectiveBedrockTransport(configMap map[string]any) (map[string]any, error) {
	bedrock, ok := bedrockMap(configMap)
	if !ok {
		return nil, fmt.Errorf("bedrock must be a mapping, not %T: overriding it with a scalar replaces "+
			"Geyser's whole bedrock section, so Gate cannot render the transport contract", configMap["bedrock"])
	}
	settings, ok := ReadBedrockTransportSettings(configMap)
	if !ok {
		return nil, fmt.Errorf("cannot read the Geyser Bedrock listener; bedrock.address, bedrock.port " +
			"and bedrock.webrtc-port must be an address and port numbers")
	}

	effective := make(map[string]any, len(configMap))
	for key, value := range configMap {
		effective[key] = value
	}
	rendered := make(map[string]any, len(bedrock)+2)
	for key, value := range bedrock {
		rendered[key] = value
	}

	transport := settings.Transport
	if transport == "" {
		transport = BedrockTransportBoth
	}
	switch transport {
	case BedrockTransportBoth, BedrockTransportNetherNet, BedrockTransportRakNet:
	default:
		return nil, fmt.Errorf("bedrock.transport = %q is not a Geyser transport; "+
			"use %q to serve RakNet and NetherNet, or %q to serve NetherNet only",
			settings.Transport, BedrockTransportBoth, BedrockTransportNetherNet)
	}
	rendered["transport"] = transport

	if transport != BedrockTransportRakNet {
		webRTC := settings.WebRTCPort
		if webRTC == 0 && transport == BedrockTransportBoth {
			// Geyser serves RakNet on bedrock.port over UDP, so `both` needs the
			// WebRTC side on a different UDP port; leaving webrtc-port unset would
			// make NetherNet refuse to start for every operator.
			webRTC = settings.Port + 1
			if webRTC > 65535 {
				return nil, fmt.Errorf("bedrock.port = %d leaves no room for the NetherNet WebRTC port; "+
					"set bedrock.webrtc-port to a free UDP port", settings.Port)
			}
			rendered["webrtc-port"] = webRTC
		}
		if webRTC != 0 && webRTC == settings.Port && transport == BedrockTransportBoth {
			return nil, fmt.Errorf("bedrock.webrtc-port = %d collides with bedrock.port; "+
				"Geyser serves RakNet on bedrock.port over UDP and NetherNet over WebRTC on another UDP port, "+
				"so the two must differ", webRTC)
		}
	}

	effective["bedrock"] = rendered
	return effective, nil
}
