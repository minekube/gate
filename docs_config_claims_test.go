package main

import (
	"strings"
	"testing"
)

// The docs of Gate are in the Connect repository (.web/src/content/docs/gate there), and its
// .web/scripts/check-gate-docs.mjs checks what the pages have to say. These tests guard the other half:
// the config keys, defaults and names that the pages describe still are in the shipped templates and in
// the code. When one of them fails on purpose, the page has to change too.
//
// That Gate reads the keys is not proven here, but by the tests of pkg/edition/java/config,
// pkg/edition/java/proxy and pkg/edition/java/ping.

const (
	// The two byte-identical config templates: the repo root copy and the
	// embedded copy Gate writes with `gate config --write`.
	rootConfigTemplate     = "config.yml"
	embeddedConfigTemplate = "pkg/configs/config.yml"
)

// TestConfigTemplatesCarryDocumentedKeys fails when a template edit drops a key that the config guide
// tells operators to look for in the file they generate.
func TestConfigTemplatesCarryDocumentedKeys(t *testing.T) {
	for _, path := range []string{rootConfigTemplate, embeddedConfigTemplate} {
		template := readRepoFile(t, path)
		for _, key := range []string{
			"versionName:",                  // v0.77.0, /gate/config/#server-list-appearance
			"builtinCommandRefusedMessage:", // v0.78.0, /gate/builtin-commands#customize-the-refusal-message
			"brandSuffix:",                  // v0.82.0, /gate/config/#server-brand-debug-screen
			"engine: auto",                  // /gate/multi-version and /gate/vialite
		} {
			if !strings.Contains(template, key) {
				t.Errorf("%s no longer has %q, which the docs describe", path, key)
			}
		}
	}
}

// TestMemoryPressureProfileCaptureMatchesDocs guards the defaults, file names and log messages of the
// built-in heap capture, which /gate/troubleshooting#memory-pressure-heap-profile-captures lists.
func TestMemoryPressureProfileCaptureMatchesDocs(t *testing.T) {
	src := readRepoFile(t, "pkg/gate/memprofile.go")
	for _, needle := range []string{
		`"GATE_MEMPROFILE_DIR"`,
		`"GATE_MEMPROFILE_HEAP_BYTES"`,
		`"GATE_MEMPROFILE_INTERVAL"`,
		`"GATE_MEMPROFILE_MIN_INTERVAL"`,
		`"GATE_MEMPROFILE_MAX_DUMPS"`,
		"512 << 20",
		"30 * time.Second",
		"10 * time.Minute",
		"defaultMemProfileMaxDumps    = 4",
		`memProfileDirPrefix          = "gate-memprofile-"`,
		`"heap.pprof"`,
		`"goroutine.pprof"`,
		`"memstats.txt"`,
		`"captured memory pressure profiles"`,
		`"failed to capture memory pressure profiles"`,
	} {
		if !strings.Contains(src, needle) {
			t.Fatalf("pkg/gate/memprofile.go drifted from the documented capture contract: missing %q", needle)
		}
	}
}
