package main

import (
	"strings"
	"testing"
)

// Guards over the guidance for an external Geyser in the shipped config template. The guide that says the
// same at more length is in the Connect repository (.web/src/content/docs/gate/bedrock.md), and
// .web/scripts/check-gate-docs.mjs there checks its snippets.
//
// Geyser 2.0 sectioned its config: it reads the HAProxy toggle only at
// advanced.java.use-haproxy-protocol. ConfigMigrations.addVersion(5) converts the pre-2.0
// remote.use-proxy-protocol, but a config already at config-version 5 or newer is not migrated again and
// drops that key without a warning (measured with Geyser 2.12.0).

const (
	geyserConfigTemplate = "pkg/configs/config.yml"

	// geyser2HaproxyPath is the only path Geyser 2.x reads the Java-side HAProxy toggle from.
	geyser2HaproxyPath = "advanced.java.use-haproxy-protocol"
	// geyser1HaproxyKey is the pre-2.0 key. It stays documented, but only as the legacy shape.
	geyser1HaproxyKey = "remote.use-proxy-protocol"
)

func TestShippedConfigTemplateNamesGeyser2HaproxyPath(t *testing.T) {
	template := readRepoFile(t, geyserConfigTemplate)

	// The template is generated from the repo-root config.yml (`make config`,
	// go:generate), so a guidance fix has to land in both or the shipped copy drifts.
	if root := readRepoFile(t, "config.yml"); root != template {
		t.Errorf("config.yml and %s differ; %s is generated from the root copy, so both "+
			"must carry the Geyser guidance", geyserConfigTemplate, geyserConfigTemplate)
	}

	if !strings.Contains(template, geyser2HaproxyPath) {
		t.Errorf("%s does not name %s in its manual Geyser setup comment; "+
			"external-Geyser operators are then left to guess a key Geyser 2.x drops",
			geyserConfigTemplate, geyser2HaproxyPath)
	}
	// The sentence this guard replaced told operators to set a bare
	// "use-proxy-protocol: true", which a sectioned Geyser 2.x config ignores.
	if strings.Contains(template, "and use-proxy-protocol: true in Geyser config") {
		t.Errorf("%s still tells operators to set a bare use-proxy-protocol: true",
			geyserConfigTemplate)
	}
	// Version-awareness: a pre-2.0 Geyser build has no advanced.java section.
	if !strings.Contains(template, geyser1HaproxyKey) {
		t.Errorf("%s does not record the pre-2.0 key %s, so the guidance no longer tells "+
			"readers why an older Geyser config differs", geyserConfigTemplate, geyser1HaproxyKey)
	}
}

// TestShippedConfigTemplateNamesManagedBedrockTransport keeps the shipped
// config template honest about the same contract: the example's Bedrock port is
// no longer the whole story once `both` is rendered, and the template is the
// first place an operator looks.
func TestShippedConfigTemplateNamesManagedBedrockTransport(t *testing.T) {
	template := readRepoFile(t, geyserConfigTemplate)

	if root := readRepoFile(t, "config.yml"); root != template {
		t.Errorf("config.yml and %s differ; %s is generated from the root copy, so both must carry the "+
			"Bedrock transport guidance", geyserConfigTemplate, geyserConfigTemplate)
	}
	for _, want := range []string{"transport", "webrtc-port", "NetherNet", "geyserlite", "java"} {
		if !strings.Contains(template, want) {
			t.Errorf("%s does not name %q in its managed-configOverrides example; an operator copying it "+
				"opens only the RakNet port", geyserConfigTemplate, want)
		}
	}
}
