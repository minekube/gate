package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestConfigReadTimeoutDefaultsAndDocumentation guards the fix for the
// configuration-phase reap (a player on Paper's Code of Conduct screen closed at
// readTimeout and handed to the next server in try:; PaperMC/Velocity#1731).
//
// Two things have to survive: the shipped configuration budget has to be more
// generous than the state-independent idle budget (otherwise the default
// installs the bug again), and both shipped templates have to document the knob
// with that default, so an operator reading config.yml can find it. The root
// config.yml and pkg/configs/config.yml are byte-identical copies (`make
// sync-configs`).
func TestConfigReadTimeoutDefaultsAndDocumentation(t *testing.T) {
	const wantDefault = 5 * time.Minute

	if got := time.Duration(DefaultConfig.ConfigReadTimeout); got != wantDefault {
		t.Fatalf("DefaultConfig.ConfigReadTimeout = %s, want %s: the shipped configuration-phase budget "+
			"must outlive a player reading a configuration screen", got, wantDefault)
	}
	if time.Duration(DefaultConfig.ConfigReadTimeout) <= time.Duration(DefaultConfig.ReadTimeout) {
		t.Fatalf("DefaultConfig.ConfigReadTimeout (%s) must be larger than DefaultConfig.ReadTimeout (%s): "+
			"a configuration-phase budget at or below the general idle budget re-arms the reap it exists to prevent",
			time.Duration(DefaultConfig.ConfigReadTimeout), time.Duration(DefaultConfig.ReadTimeout))
	}

	for _, path := range []string{
		"../../../../config.yml",      // repository root template
		"../../../configs/config.yml", // embedded copy served by `gate config`
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		if !strings.Contains(string(raw), "configReadTimeout: 5m") {
			t.Errorf("%s does not document the shipped configuration-phase budget "+
				"(expected a `configReadTimeout: 5m` entry next to readTimeout)", path)
		}
	}
}
