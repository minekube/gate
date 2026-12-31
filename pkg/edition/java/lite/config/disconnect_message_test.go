package config

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"go.minekube.com/gate/pkg/util/configutil"
	"gopkg.in/yaml.v3"
)

func message(s string) *configutil.TextComponent { return &configutil.TextComponent{Content: s} }

func TestDisconnectMessagesAreOffByDefault(t *testing.T) {
	cfg := DefaultConfig
	require.Nil(t, cfg.ResolveNoRouteMessage())
	require.Nil(t, cfg.ResolveNoBackendMessage(&Route{}))
	require.Nil(t, cfg.ResolveNoBackendMessage(nil))
}

func TestResolveNoBackendMessage(t *testing.T) {
	global, route, off := message("global"), message("route"), message("")
	tests := []struct {
		name          string
		global, route *configutil.TextComponent
		want          *configutil.TextComponent
	}{
		{"route inherits", global, nil, global},
		{"route overrides", global, route, route},
		{"route only", nil, route, route},
		{"route turns it off", global, off, nil},
		{"globally empty", off, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{NoBackendMessage: tt.global}
			require.Same(t, tt.want, cfg.ResolveNoBackendMessage(&Route{NoBackendMessage: tt.route}))
		})
	}
}

// Gate deep-copies configs through JSON and writes them back as YAML, so unset,
// empty and set messages must stay distinguishable in both.
func TestDisconnectMessagesRoundTrip(t *testing.T) {
	const in = `
noRouteMessage: "§cNo route"
noBackendMessage: '{"text":"Offline","color":"gold"}'
routes:
  - {host: inherits, backend: "a:1"}
  - {host: "off", backend: "a:1", noBackendMessage: ""}
  - {host: overrides, backend: "a:1", noBackendMessage: "§6Route"}
`
	check := func(t *testing.T, cfg Config) {
		t.Helper()
		text := func(m *configutil.TextComponent) string {
			require.NotNil(t, m)
			b, err := json.Marshal(m)
			require.NoError(t, err)
			return string(b)
		}
		require.Contains(t, text(cfg.ResolveNoRouteMessage()), "No route")
		require.Len(t, cfg.Routes, 3)
		require.Nil(t, cfg.Routes[0].NoBackendMessage)
		require.JSONEq(t, `{"text":"Offline","color":"#ffaa00"}`, text(cfg.ResolveNoBackendMessage(&cfg.Routes[0])))
		require.NotNil(t, cfg.Routes[1].NoBackendMessage)
		require.Nil(t, cfg.ResolveNoBackendMessage(&cfg.Routes[1]))
		require.Contains(t, text(cfg.ResolveNoBackendMessage(&cfg.Routes[2])), "Route")
	}

	var cfg Config
	require.NoError(t, yaml.Unmarshal([]byte(in), &cfg))
	check(t, cfg)

	j, err := json.Marshal(cfg)
	require.NoError(t, err)
	var fromJSON Config
	require.NoError(t, json.Unmarshal(j, &fromJSON))
	check(t, fromJSON)

	y, err := yaml.Marshal(cfg)
	require.NoError(t, err)
	var fromYAML Config
	require.NoError(t, yaml.Unmarshal(y, &fromYAML))
	check(t, fromYAML)
}

func TestInvalidDisconnectMessageIsRejected(t *testing.T) {
	for _, in := range []string{
		`noRouteMessage: '{"text":'`,
		`noBackendMessage: '{"translate":"multiplayer.disconnect.generic"}'`,
		`routes: [{host: a, backend: "b:1", noBackendMessage: [1]}]`,
	} {
		require.Error(t, yaml.Unmarshal([]byte(in), new(Config)), in)
	}
}
