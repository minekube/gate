# pkg/edition/bedrock/geyser agent notes

The managed GeyserLite engine always renders an explicit `bedrock.transport`
(`both` by default, with `webrtc-port` derived as `bedrock.port + 1`) in
`managed_bedrock_transport.go`. Geyser 26.70 made NetherNet the default and
removed RakNet-only, so a runtime that leaves the transport unset is healthy on
the UDP port the probe has always checked while refusing every RakNet client.
Do not move that decision back to Geyser's default, and extend
`managedBedrockListeners` when the rendered transport grows a socket - the probe
and the documented ports in `.web/docs/guide/bedrock.md` must keep matching what
is rendered.

Bedrock gamertags cross into Java profiles in `pkg/edition/bedrock/geyser/geyser.go`; normalize the rendered `usernameFormat` to Java's 16-character ASCII alphabet by default. Paper also accepts `.`, while vanilla accepts only `[A-Za-z0-9_]`. `bedrock.preserveDotPrefix` explicitly opts into preserving one leading dot for compatible backends; interior dots, spaces and non-ASCII characters remain normalized. Apply the same policy to linked-identity names without changing identity trust. Preserve `username_test.go` and the YAML-to-profile regression in `dot_prefix_test.go` when changing this boundary.
