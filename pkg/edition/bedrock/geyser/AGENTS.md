# pkg/edition/bedrock/geyser agent notes

The managed Geyser transport rules live in `pkg/edition/bedrock/config`
(`EffectiveBedrockTransport`), and **every** managed engine renders them:
geyserlite through `ConfigOverrides`, and the java and geyserite engines through
the config.yml they write. They cannot live in either engine package - `managed` is a
subpackage of `geyser`, and the geyserlite half is compiled out on musl builds
while the other engines still run there. The rendered transport is `both` by
default, with `webrtc-port` derived as `bedrock.port + 1`. Geyser 26.70 made
NetherNet the default and removed RakNet-only, so a runtime that leaves the
transport unset is healthy on the UDP port the probe has always checked while
refusing every RakNet client. Do not move that decision back to Geyser's
default, and extend `managedBedrockListeners` when the rendered transport grows a
socket - the probe and the documented ports in `.web/src/content/docs/gate/bedrock.md` of the Connect repository must
keep matching what is rendered.

Bedrock gamertags cross into Java profiles in `pkg/edition/bedrock/geyser/geyser.go`; normalize the rendered `usernameFormat` to Java's 16-character ASCII alphabet by default. Paper also accepts `.`, while vanilla accepts only `[A-Za-z0-9_]`. `bedrock.preserveDotPrefix` explicitly opts into preserving one leading dot for compatible backends; interior dots, spaces and non-ASCII characters remain normalized. Apply the same policy to linked-identity names without changing identity trust. Preserve `username_test.go` and the YAML-to-profile regression in `dot_prefix_test.go` when changing this boundary.
