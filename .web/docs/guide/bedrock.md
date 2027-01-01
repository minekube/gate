---
title: "Gate Bedrock Edition Support - Cross-Platform Gaming"
description: "Enable Minecraft Bedrock Edition support with Gate proxy. Connect Java and Bedrock players on the same network."
---

# Bedrock Edition Support

Enable cross-play between Java and Bedrock players on your Minecraft servers with **zero backend plugins required**.

::: tip Joining through Minekube Connect
For `<endpoint>.play.minekube.net` or a Connect custom domain, use the normal
[Connect integration](/guide/connect#bedrock-players-through-connect). Connect handles translation and Gate
automatically verifies the managed identity. The `bedrock: true` setup below enables a direct local listener.
:::

## Quick Start (30 Seconds)

Get Bedrock support running instantly with managed mode:

:::: code-group

```yaml [config.yml]
config:
  bind: 0.0.0.0:25565
  onlineMode: true
  servers:
    server1: localhost:25566
  try:
    - server1

  # Enable managed Bedrock support - that's it.
  bedrock: true # [!code focus]
```

::::

```bash
# Start Gate - everything else is automatic!
gate --config config.yml
```

**Connection Info:**

- **Java Players**: `localhost:25565`
- **Bedrock Players**: `localhost:19132` (default, customizable via config overrides)

::: tip Zero Configuration Required
Gate automatically generates encryption keys, downloads Geyser, creates optimized configs, and manages everything for you. The `bedrock: true` shorthand enables both Bedrock support and managed mode in one line.
:::

Managed Bedrock support is powered by [Geyserite](#the-geyserite-engine), a port of
Geyser to Rust, or by [GeyserLite](/geyserlite/), Geyser as a native program.
[Gate picks the one that is up to date](#which-engine-runs).

## How It Works

Gate's Bedrock support uses a **proxy-in-front-of-proxy** architecture with built-in Floodgate protocol support:

[![](https://mermaid.ink/img/pako:eNpVks-O0zAQxl_FMheQ0hI3btJEaKVNWlZCLKooEhKEgxtPU2tdu3Kc1War3rggIXHgj7hx4gG48Ty8ADwCbpIuxSfb3_y-GY9nhwvNASe4NGy7Rk-f5wq5df46x3--ffyBUuBGF1doLlkDpnq0NA_P7l_qpZDgoUyrSh82L4Ui_oMcv0GDwRlKW_jTW3QBTQUGLSxTnEmtoMPnRltdaIleGKYqyazQ6gB3qdPWI2s93r9DF8wCcsRN08FpLaQdCIUeS6156dR_aNai0xb98v33zw8oZcUVKI4WYK7vyn-m0VbWpVAVUgAceOfQecwc_evrZ_SEXbP_Xz3PussZF8eKu1KPaGUbCegcrYSUyT2fR0EUnSpprxDK_Mn4VMl6ZRXEBRmdKtNemQCljJ8qs14JaDzhS-zhDZgNE9z95e4Ql2O7hg3kOHFbKcq1zXGu9i6Q1VYvGlXgxJoaPGx0Xa5xsmKycqd6y11Tp4K5idjc3W6ZeqX15oiU5pCox12DwWS6VhYnJA7aYJzs8A1ORsGQhDSMRjQgMY1pFHm4cVEkGvpjOvbJOAhHkR_SvYdvW39_OBmFk3EYxSSOAkKoh8E1XJvLbk7bcd3_Bcao3Os?type=png)](https://mermaid.live/edit#pako:eNpVks-O0zAQxl_FMheQ0hI3btJEaKVNWlZCLKooEhKEgxtPU2tdu3Kc1War3rggIXHgj7hx4gG48Ty8ADwCbpIuxSfb3_y-GY9nhwvNASe4NGy7Rk-f5wq5df46x3--ffyBUuBGF1doLlkDpnq0NA_P7l_qpZDgoUyrSh82L4Ui_oMcv0GDwRlKW_jTW3QBTQUGLSxTnEmtoMPnRltdaIleGKYqyazQ6gB3qdPWI2s93r9DF8wCcsRN08FpLaQdCIUeS6156dR_aNai0xb98v33zw8oZcUVKI4WYK7vyn-m0VbWpVAVUgAceOfQecwc_evrZ_SEXbP_Xz3PussZF8eKu1KPaGUbCegcrYSUyT2fR0EUnSpprxDK_Mn4VMl6ZRXEBRmdKtNemQCljJ8qs14JaDzhS-zhDZgNE9z95e4Ql2O7hg3kOHFbKcq1zXGu9i6Q1VYvGlXgxJoaPGx0Xa5xsmKycqd6y11Tp4K5idjc3W6ZeqX15oiU5pCox12DwWS6VhYnJA7aYJzs8A1ORsGQhDSMRjQgMY1pFHm4cVEkGvpjOvbJOAhHkR_SvYdvW39_OBmFk3EYxSSOAkKoh8E1XJvLbk7bcd3_Bcao3Os)

### The Flow

1. **Bedrock Players** connect to Geyser on UDP port 19132 (default, customizable)
2. **Geyser** translates Bedrock protocol to Java Edition and forwards to Gate
3. **Gate** receives translated connections, handles Floodgate authentication internally, and presents them as regular Java players to backend servers by default
4. **Backend servers** see normal Java Edition connections - no plugins required unless you explicitly enable backend Floodgate compatibility for specific servers

If [multi-version support](/guide/multi-version) is enabled, it runs behind Gate after Geyser has
already translated Bedrock traffic to Java protocol. That can help with Java
backend version differences, but it does not replace Geyser's Bedrock protocol
support.

### Key Benefits

- **No backend plugins** - Gate handles all Bedrock logic internally
- **Zero configuration** - Managed mode handles everything automatically
- **Cross-platform** - Supports all Bedrock platforms (mobile, console, Windows)
- **Secure** - Uses AES-128 encryption for player authentication



## Configuration Guide

### Basic Configuration

For most users, managed mode provides the perfect balance of simplicity and control:

:::: code-group

```yaml [Minimal Setup]
bedrock: true
```

```yaml [With Customization]
bedrock:
  # Custom username format to avoid conflicts
  usernameFormat: '_%s' # _Steve instead of Steve

  # Custom listen address for Geyser connections (localhost for security)
  geyserListenAddr: 'localhost:25567'

  # Custom key path (optional - auto-generated if not specified)
  floodgateKeyPath: '/path/to/key.pem'

  managed:
    enabled: true
    autoUpdate: true # Keep Geyser up-to-date automatically
```

```yaml [Alternative Shorthand]
bedrock:
  managed: true # Use this object form when setting other Bedrock fields.
  usernameFormat: '.%s'
  geyserListenAddr: 'localhost:25567'
```

::::

### Configuration Options

| Option             | Description                                                 | Default              |
| ------------------ | ----------------------------------------------------------- | -------------------- |
| `usernameFormat`   | Format string for Bedrock usernames (use `%s` for username) | `"_%s"`              |
| `preserveDotPrefix` | Keep a leading `.` when the backend accepts it (e.g. Paper) | `false` |
| `geyserListenAddr` | Address where Gate listens for Geyser connections           | `localhost:25567`    |
| `floodgateKeyPath` | Path to Floodgate encryption key                            | `floodgate.pem`      |
| `backendFloodgate` | Optional allowlist for backend Floodgate plugin compatibility | disabled             |

::: info Java-safe username normalization

Gate renders the name through `usernameFormat` and then normalizes it to Java's `[A-Za-z0-9_]` alphabet, capped at 16
characters, before login. The delivered username can therefore differ from the format string: a `.` prefix is delivered
as `_`, and so is every space or non-ASCII character in the gamertag. The normalization is deliberate rather than a
constraint of Java itself: the backend server validates the login name, Paper's own check also accepts `.`, but
vanilla's check is only the narrower `[A-Za-z0-9_]` alphabet, and Gate cannot know which implementation a backend runs.

For a Paper backend that accepts a leading dot, opt in explicitly:

```yaml
bedrock:
  managed: true
  usernameFormat: '.%s'
  preserveDotPrefix: true
```

This delivers `.Steve` rather than `_Steve`. It preserves only the first dot: spaces, non-ASCII characters and
interior dots still become underscores, and the 16-character limit and empty-name fallback remain unchanged.
Leave this disabled for vanilla backends. The option also applies when a linked identity supplies the name;
it does not change which identity sources are trusted.

:::

::: tip geyserListenAddr Network Configuration

**Default `localhost:25567`** works for most setups where Geyser runs on the same machine.

**Use `0.0.0.0:25567` for:**

- Docker Compose with separate containers
- Remote Geyser on different server
- Kubernetes pod-to-pod communication

Note: All connections are authenticated via Floodgate keys regardless of the binding address.

:::

### Bedrock transport and ports (NetherNet and RakNet)

Bedrock Edition is moving from RakNet to NetherNet, and Geyser 26.70 made
NetherNet the default transport while removing the RakNet-only one. Gate does not
leave that choice to Geyser's default: **every** [managed engine](#which-engine-runs) is rendered an explicit `transport: both`, so a managed Gate keeps serving RakNet
clients *and* accepts current NetherNet clients.

`both` means one Bedrock port number serves three sockets. With the default
`bedrock.port: 19132`:

| Socket      | Port        | Carries                                                    |
| ----------- | ----------- | ---------------------------------------------------------- |
| UDP         | `19132`     | RakNet - Bedrock clients that still connect that way       |
| UDP         | `19133`     | NetherNet WebRTC (`bedrock.webrtc-port`, default `port + 1`) |
| TCP         | `19132`     | NetherNet built-in signaling (the port players typed)      |

Open all three (UDP `19132`, UDP `19133`, TCP `19132`) in the host firewall or
container port mapping; a Bedrock client that cannot fetch its connect info over
TCP on the Bedrock port number never reaches the UDP side.

Every value stays overridable. Gate fills in only what your config leaves out:

```yaml
bedrock:
  enabled: true
  managed:
    enabled: true
    configOverrides:
      bedrock:
        # both (default, RakNet + NetherNet) or nethernet (NetherNet only).
        # "raknet" was removed upstream: Geyser migrates it to nethernet.
        transport: both
        port: 19132
        # NetherNet WebRTC must not share the RakNet UDP port.
        webrtc-port: 19133
        signaling:
          # builtin (default) runs signaling in Geyser on TCP; nxs uses the
          # external signaling service and binds no local TCP port.
          mode: builtin
          # builtin.advertise-addresses: the addresses handed to players when
          # this machine sits behind NAT, e.g. ["203.0.113.10:19133"]. Empty
          # means every local address, which is what a directly reachable host
          # should advertise.
```

The sockets are the same for every managed engine, because Gate renders the
transport for all of them. What differs is how a held port is reported. The
pre-flight probe described below applies to the GeyserLite and Geyserite engines. The `java` engine starts
Geyser Standalone as a child process, so a port another process holds surfaces as
that process's own bind error and then as Gate's startup timeout rather than as a
named Gate error. The `java` engine is also the engine most exposed to this
class: it downloads `download.geysermc.org/.../latest` with `autoUpdate: true`,
so the jar it runs is whatever Geyser released last - which is why it must not
inherit Geyser's default transport either.

For the GeyserLite and Geyserite engines, Gate probes these sockets before it starts the runtime
and refuses to start with a named error (`RakNet`, `NetherNet (WebRTC)`,
`NetherNet (built-in signaling)`) when another process already holds one, instead
of coming up healthy while half the Bedrock clients are refused.

The `java` engine writes its own `config.yml` into `bedrock.managed.dataDir`
(default `.geyser`) and rewrites it at every start, so change its behaviour with
`configOverrides` rather than by editing that file. It keeps the pre-2.0 layout
(`config-version: 4` with a `remote:` section) and lets Geyser migrate the file
on startup - the rendered `bedrock.transport` and `bedrock.webrtc-port` survive
that migration, which is checked against a current Geyser Standalone jar and not
just assumed.

### Which engine runs

`bedrock.managed.engine` says which program translates Bedrock:

| Engine       | What it is                                                                                      |
| ------------ | ----------------------------------------------------------------------------------------------- |
| `auto`       | The default. Geyserite, or GeyserLite while only that already supports the newest Bedrock        |
| `geyserite`  | [Geyserite](#the-geyserite-engine), a port of Geyser to Rust that needs a fraction of the memory |
| `geyserlite` | [GeyserLite](/geyserlite/), the Java code of Geyser as a native program. It is retired           |
| `java`       | The jar of Geyser Standalone, which needs [Java](#managed-mode-options)                          |

With `auto`, Gate looks at each start which Bedrock versions the newest releases of
Geyserite and GeyserLite support, and downloads the one it takes. Its checksum has to
be the one of the release. If both support the same, that is Geyserite. Without the
internet, Gate starts what it has downloaded before. The log says what it took:

```
chose the engine for bedrock players engine=geyserite version=0.2.0 newestBedrock=26.71
```

- A config without `engine` that says which GeyserLite to run, for example with
  `binaryPath` or `version`, keeps GeyserLite.
- A Gate that is built for Alpine Linux can not run GeyserLite, so it always takes Geyserite.
- The programs are kept in `gate/bedrock` of the cache folder of the user, which is
  `/var/cache/gate` in the Docker images. Keep that as a volume, so that Gate also starts
  without the internet.

### The Geyserite engine

[Geyserite](https://connect.minekube.com/geyserite/) is Geyser Standalone, ported
directly from its source to a single native program: no Java, no JVM options, and
[a fraction of the memory](https://github.com/minekube/geyserite#100-players-in-40-mb).
Every packet players get is
[compared with those of Geyser](https://github.com/minekube/geyserite/blob/main/docs/how-it-works.md#the-same-as-geyser-how-we-check).
Gate runs it as a child process. Nothing has to be set for that, but you can:

```yaml
bedrock:
  enabled: true
  managed:
    enabled: true
    engine: geyserite # [!code focus]
    geyserite:
      dataDir: /var/lib/geyserite
      memoryLimit: 512m
```

| Option        | Description                                                                     | Default      |
| ------------- | ------------------------------------------------------------------------------- | ------------ |
| `binaryPath`  | A program that you installed yourself, as a path or a name from `PATH`. Gate then downloads none | `""` |
| `version`     | The [release](https://github.com/minekube/geyserite/releases) to download, such as `0.2.0`. Empty means the newest one | `""` |
| `dataDir`     | Directory for its config, NetherNet identity, caches and logs. If the default can not be written, Gate puts it next to the downloaded programs | `.geyserite` |
| `memoryLimit` | The most memory it may use. Empty means the limit of the container or the machine | `""`         |
| `extraArgs`   | Additional arguments                                                            | `[]`         |

With the engine `geyserite` and neither of the first two, Gate takes `geyserite` from
`PATH`, and downloads it if there is none. With `auto`, setting one of them means that
you have chosen Geyserite, and Gate no longer compares.

`configOverrides` and the Floodgate key work the same for all engines. To go from one to
another, change `engine` and restart Gate. The
settings of the other engines may stay in the file, Gate only reads those of the
engine it runs. The fields directly under `managed`, such as `managed.binaryPath`,
belong to the other engines, and Geyserite does not use them.

Gate starts to accept Bedrock players once `geyserite --health` says that they can
join, and keeps asking every 30 seconds:

- If the first start fails, so does the start of Gate, with the reason. Like for
  the other engines, this shows a mistake in the config right away.
- If Geyserite ends later, or fails three checks in a row, Gate starts it again:
  after one second at first, and at most a minute apart if it keeps failing.
  Bedrock players are disconnected and can join again, Java players notice nothing.
- When Gate stops, it asks Geyserite to stop, which tells the players why they
  leave. After 30 seconds Gate ends it.

Gate writes the `config.yml` in `dataDir` at every start, so change it with
`configOverrides`. Keep the directory between starts: it has the NetherNet identity
of the server. The log of Geyserite is part of Gate's log, as component
`geyserite.managed`.

### Managed Mode Options

These are the options of the `java` engine:

| Option       | Description                        | Default   |
| ------------ | ---------------------------------- | --------- |
| `enabled`    | Enable automatic Geyser management | `false`   |
| `autoUpdate` | Automatically update Geyser JAR    | `true`    |
| `javaPath`   | Path to Java executable            | `java`    |
| `dataDir`    | Directory for Geyser files         | `.geyser` |
| `extraArgs`  | Additional JVM arguments           | `[]`      |

### Backend Floodgate Compatibility

Gate handles Floodgate authentication itself, so most servers do not need a backend Floodgate plugin. Some backend plugins still call the Floodgate API directly to check whether a player is from Bedrock Edition, read linked-account data, or apply platform-specific behavior. For those servers, enable backend Floodgate compatibility explicitly per backend.

:::: code-group

```yaml [config.yml]
config:
  forwarding:
    # backendFloodgate supports none and velocity.
    # legacy and bungeeguard are not compatible because they also use
    # hostname-based forwarding.
    mode: velocity

  servers:
    lobby: localhost:25566
    survival: localhost:25567
    auth: localhost:25568
  try:
    - lobby

  bedrock:
    enabled: true
    managed: true
    floodgateKeyPath: floodgate.pem

    backendFloodgate:
      enabled: true
      allowedServers:
        - lobby
        - survival
```

::::

When enabled, Gate re-attaches freshly encrypted Floodgate player data only for verified Bedrock players and only when they connect to a listed backend. Java clients cannot spoof this data through the hostname, and unlisted backends continue to receive the normal clean Java hostname.

#### Linked Java Identity

When the Floodgate handshake carries a linked Java account and `backendFloodgate.enabled` is `true`, Gate applies that linked identity to the player's profile: the linked Java UUID and username replace the XUID-derived UUID and Bedrock gamertag before the handshake to the backend. The promotion is only trusted when the handshake's linked-player triplet provably belongs to the connecting Bedrock player (its Bedrock UUID must match the connection's own XUID-derived Floodgate UUID), so a link can never be grafted onto a different Bedrock connection. This matters for linked-account setups: with Velocity forwarding the backend trusts the proxy-set profile, so without this promotion a linked Bedrock player would keep the XUID-derived identity even though the backend Floodgate plugin knows about the link.

When the handshake carries **no** triplet (e.g. standalone Geyser, which does not place a link in the handshake), Gate falls back to the official GeyserMC global link API (`api.geysermc.org/v2/link/bedrock/<xuid>` — the same `GlobalPlayerLinking` service backend Floodgate plugins use, `enable-global-linking` defaults to `true`) to resolve the linked Java account. This fallback is also gated on `backendFloodgate.enabled` and is fail-closed: an API error or "not linked" response leaves the XUID-derived identity untouched.

All of these arms end in a working join, so Gate reports the decision it took: one line per Bedrock join,
at verbosity 1 (`gate -v 1`), carrying no gamertag, XUID, Java name or UUID.

| Log line | Meaning |
| --- | --- |
| `backend floodgate: linked identity applied` with `source=handshake` | The handshake triplet was authoritative and matches this connection. |
| `backend floodgate: linked identity applied` with `source=api` | The GeyserMC link API resolved the link (standalone Geyser fallback). |
| `backend floodgate: no linked identity` with `reason=disabled` | `bedrock.backendFloodgate.enabled` is off in the running config. |
| `backend floodgate: no linked identity` with `reason=not_linked` | The XUID has no linked Java account. |
| `backend floodgate: no linked identity` with `reason=triplet_mismatch` | The handshake carried a link for a different connection and the API had none. |
| `backend floodgate: link lookup failed` with `cause=status_NNN`, `timeout`, `request_failed` or `response_failed` | The lookup failed and the XUID-derived identity was kept. |

If a join reports `reason=disabled` after you set the flag, the proxy is still running the previous config:
`bedrock.backendFloodgate` is read at startup and is **not** applied by the config file watcher
(see [Auto Config Reload](/guide/config/reload#the-bedrock-block-requires-a-restart)). Restart Gate to apply it.

#### Which players the backend Floodgate can resolve

A backend Floodgate plugin identifies a session by the Java profile UUID it receives: an unlinked Bedrock player is stored under Floodgate's own `new UUID(0, xuid)`, a linked player additionally resolves through their linked Java UUID. Gate's default Bedrock identity is a XUID-derived UUIDv5 instead (the same value Connect uses for the same XUID), which Floodgate never derives.

With `forwarding.mode: velocity` the backend trusts the proxy-set profile, so **only linked Bedrock players are visible to the backend Floodgate API by UUID**. An unlinked player is still registered from the handshake data — enumerating `FloodgateApi#getPlayers()` lists that session, while `FloodgateApi#getPlayer(uuid)` (and therefore `isFloodgatePlayer(uuid)`, which is exactly `getPlayer(uuid) != null`) returns null — and every lookup by player UUID therefore fails for them. The plugin also answers a client message on its own plugin channels by kicking that player (`Only Floodgate players can send floodgate messages!`), and Geyser sends exactly one about a second after spawn (`floodgate:skin`, carrying the uploaded Bedrock skin). Gate therefore withholds client `floodgate:*` plugin messages from allowlisted backends for sessions the backend Floodgate cannot resolve, instead of letting the plugin disconnect the player; the session itself is unaffected and the skin still applies, because Gate applies the Bedrock skin from the GeyserMC skin API. Linked players keep their Floodgate plugin messages.

With `forwarding.mode: none` the backend Floodgate assigns the player UUID itself, so on allowlisted backends it resolves every Bedrock player and Gate withholds nothing. If backend plugins must see **unlinked** Bedrock players through the Floodgate API, either use `none`, or keep Velocity forwarding and set `backendFloodgate.unlinkedIdentity` to `floodgate` as described in the next section; leaving `backendFloodgate` disabled does not help, because Gate keeps withholding client `floodgate:*` messages there as well — the plugin kicks on them either way.

A backend that is **not** in `allowedServers`, and every backend while `backendFloodgate` is disabled, gets no Floodgate player data, so a Floodgate plugin there knows no Bedrock player at all, with any forwarding mode. Gate withholds `floodgate:skin` from it, because the plugin would kick the player for it. You don't have to remove the plugin from such a server.

#### Giving unlinked players an identity the backend Floodgate can resolve

`bedrock.backendFloodgate.unlinkedIdentity` opts an unlinked player into Floodgate's own identity instead of Gate's:

```yaml
config:
  forwarding:
    mode: velocity
  bedrock:
    backendFloodgate:
      enabled: true
      allowedServers:
        - lobby
      # "gate" (default): Gate's XUID-derived UUIDv5, the identity Connect derives.
      # "floodgate":      Floodgate's own UUID for the XUID, which the backend
      #                   Floodgate resolves like a native Bedrock session.
      unlinkedIdentity: floodgate
```

- `gate` (default, and what an unset value means) is the behaviour described above: `FloodgateApi#getPlayer(uuid)` misses for unlinked players, and Gate withholds their client `floodgate:*` messages.
- `floodgate` makes `getPlayer(uuid)`, `isFloodgatePlayer(uuid)` and every plugin built on them resolve the unlinked player, so third-party plugins that only know the Floodgate API (form/menu plugins, anticheat Bedrock exemptions) work unchanged. Gate then also stops withholding those client messages, because the backend can answer them.

The trade-off is identity, not correctness: an unlinked player's backend UUID becomes Floodgate's value instead of Gate's XUID-derived one, which is also the value Connect derives, so UUID-keyed data (permissions, inventories, whitelists) does not carry over between an endpoint using this option and one that does not. Linked players are unaffected — they keep their linked Java UUID and name.

The setting is read at startup with the rest of `bedrock:` (restart Gate to apply it), requires `forwarding.mode: velocity` (with `none` the backend Floodgate already assigns the identity itself, so the option is inert), and applies to the whole proxy: the profile is fixed at login, before a target server is chosen, so it cannot be scoped per `allowedServers` entry.

::: warning Trust boundary
Only allow backends that you operate and trust with the same Floodgate key. Do not enable this for third-party, shared, or untrusted backend servers. Enabling `backendFloodgate` means a linked Bedrock account is presented as its linked Java account (UUID and username) to the allowlisted backends; anyone who can produce a valid Floodgate handshake — that is, anyone holding the shared key — controls the linked identity Gate will apply. The GeyserMC link API fallback adds the same external trust as the skin API: HTTPS to a GeyserMC-operated service, no per-connection signature, and the XUID is sent to `api.geysermc.org`.
:::

Requirements:

- `bedrock.enabled` must be `true`.
- `backendFloodgate.allowedServers` must list existing `config.servers` names.
- `floodgateKeyPath` must point to the key shared with the backend Floodgate plugin, unless managed mode will generate it.
- `forwarding.mode` must be `none` or `velocity`.

### Configuration Modes

Gate supports two approaches for Bedrock integration:

#### Managed Mode (Recommended)

Gate automatically handles Geyser for you:

**Shorthand syntax:**

```yaml
bedrock: true # Simplest - enables everything automatically
```

**Object syntax for additional Bedrock fields:**

```yaml
bedrock:
  managed: true
  usernameFormat: '.%s'
```

#### Manual Mode (Advanced)

You manage your own Geyser installation:

```yaml
bedrock:
  enabled: true
  floodgateKeyPath: '/path/to/key.pem'
  # managed: false (default when omitted)
```

| Mode        | Complexity | Control | Best For                     |
| ----------- | ---------- | ------- | ---------------------------- |
| **Managed** | Simple     | Medium  | Most users, quick setup      |
| **Manual**  | Medium     | Full    | Advanced users, custom needs |

## Advanced Configuration

### Custom Geyser Settings

Override any Geyser configuration option using `configOverrides`. For a complete list of available Geyser settings, see the [GeyserMC Configuration Guide](https://geysermc.org/wiki/geyser/understanding-the-config/).

:::: code-group

```yaml [Performance Tuning]
bedrock:
  enabled: true
  managed:
    enabled: true
    configOverrides:
      # Optimize for performance
      bedrock:
        port: 19132 # Custom Bedrock port (defaults to 19132)
        compression-level: 8
        mtu: 1200
      use-direct-connection: true
      disable-compression: false
      max-players: 500
```

```yaml [Custom Branding]
bedrock:
  enabled: true
  managed:
    enabled: true
    configOverrides:
      # Customize server branding
      bedrock:
        motd1: 'My Amazing Server'
        motd2: 'Cross-Play Enabled!'
        server-name: 'MyServer Bedrock'
      xbox-achievements-enabled: true
```

```yaml [Debug Mode]
bedrock:
  enabled: true
  managed:
    enabled: true
    configOverrides:
      # Enable debugging
      debug-mode: true
      log-player-ip-addresses: false
      notify-on-new-bedrock-update: false
```

```yaml [Custom Port with Shorthand]
bedrock:
  enabled: true
  managed:
    enabled: true
    configOverrides:
      # Use a different Bedrock port
      bedrock:
        port: 25565 # Use same port as Java (if on different IPs)
```

::::

### Username Formatting

Prevent conflicts between Java and Bedrock usernames:

:::: code-group

```yaml [Prefix with Dot]
bedrock:
  managed: true
  usernameFormat: '.%s' # Steve becomes .Steve
```

```yaml [Suffix with Platform]
bedrock:
  managed: true
  usernameFormat: '%s_BE' # Steve becomes Steve_BE
```

```yaml [Custom Format]
bedrock:
  managed: true
  usernameFormat: 'Mobile_%s' # Steve becomes Mobile_Steve
```

::::

### Manual Setup (Advanced)

For users who want to manage their own Geyser installation:

:::: code-group

```yaml [Gate Configuration]
bedrock:
  enabled: true
  # Geyser will connect to this address (localhost for same-machine, 0.0.0.0 for Docker/remote)
  geyserListenAddr: 'localhost:25567'
  # Username format for Bedrock players
  usernameFormat: '.%s'
  # Path to shared Floodgate key
  floodgateKeyPath: '/path/to/key.pem'
  # managed: false (default when omitted)
```

```yaml [Geyser config.yml]
# Geyser Standalone configuration (Geyser 2.x, config-version 5 or newer)
bedrock:
  # UDP port for Bedrock players
  port: 19132
  address: 0.0.0.0

java:
  # Connect to Gate's Bedrock listener
  address: localhost
  port: 25567
  auth-type: floodgate

advanced:
  java:
    # Gate's Geyser listener needs the HAProxy/PROXY header to know the real
    # Bedrock player address; without it the player shows up as Geyser's host
    use-haproxy-protocol: true
  # Point to shared Floodgate key
  floodgate-key-file: /path/to/key.pem

# Enable passthrough for better integration
motd:
  passthrough-motd: true
  passthrough-player-counts: true
  max-players: 100

debug-mode: false
```

::: tip Geyser 2.x moved these keys
Geyser 2.0 sectioned its config, so the snippet above uses the current paths:
the Java connection under `java:`, the HAProxy toggle at
`advanced.java.use-haproxy-protocol`, the Floodgate key at
`advanced.floodgate-key-file`, and the MOTD settings under `motd:`. A Geyser
that still uses the pre-2.0 layout (`remote:`, root `floodgate-key-file:`,
`remote.use-proxy-protocol`) keeps working because Geyser's own config
migration rewrites those keys when it upgrades the file. Do not add the legacy
`remote.use-proxy-protocol` to a config that already has
`config-version: 5` or newer: Geyser ignores it without a warning, Gate then
receives no PROXY header, and every Bedrock player is seen with the Geyser
host's address.
:::

::::

**Setup Steps:**

1. **Generate Floodgate key** (if you don't have one):

```bash
   # Generate 16-byte AES-128 key
openssl rand -out key.pem 16
   chmod 600 key.pem
```

2. **Download Geyser Standalone**:

```bash
   # Download latest Geyser Standalone
   wget https://download.geysermc.org/v2/projects/geyser/versions/latest/builds/latest/downloads/standalone -O geyser-standalone.jar
```

3. **Configure both Gate and Geyser** with the examples above

4. **Start in correct order**:

```bash
   # 1. Start Gate first
   gate --config config.yml

   # 2. Start your backend servers
   # (with the shared key.pem if using Floodgate plugin)

   # 3. Start Geyser Standalone
   java -Xmx1G -jar geyser-standalone.jar
```

#### When to Use Manual Mode

Consider manual setup if you:

- Need custom Geyser configurations not supported by `configOverrides`
- Want to run Geyser on a different server/container
- Require specific Geyser versions or custom builds
- Need to integrate with existing orchestration systems
- Want full control over Geyser's lifecycle and resources

#### Manual Mode Considerations

- **Startup order matters**: Gate must start before Geyser connects
- **Key management**: You're responsible for generating and securing Floodgate keys
- **Updates**: You must manually update Geyser JAR files
- **Configuration sync**: Gate and Geyser configs must stay coordinated
- **Monitoring**: You need to monitor both Gate and Geyser processes

::: warning Manual Setup Complexity
Manual setup requires careful coordination of configurations, startup order, and key management. **Managed mode is recommended** for most users as it handles all of this automatically.
:::

### Docker Compose Setup

This example shows a **custom Geyser deployment** where Geyser runs in a separate container. For **managed mode** (Geyser runs inside Gate), use the JRE variant (`ghcr.io/minekube/gate/jre:latest`) instead. See the [Docker installation guide](install/docker#image-variants) for details.

:::: code-group

```yaml [docker-compose.yml]
<!--@include: ../../../.examples/bedrock/docker-compose.yml -->
```

```yaml [gate.yml]
<!--@include: ../../../.examples/bedrock/gate.yml -->
```

::::

```bash
# Clone and start the stack
git clone https://github.com/minekube/gate.git
cd gate/.examples/bedrock
docker compose up -d
```

::: tip Network Address Considerations

**Default: `localhost:25567`** (recommended for same-machine setups)

- **Local installations** - Gate and Geyser on same server
- **Managed mode** - Gate automatically runs Geyser locally
- **Simplicity** - No network configuration needed

**Use `0.0.0.0:25567` for:**

- **Docker Compose** - Gate and Geyser in separate containers
- **Remote Geyser** - Geyser runs on a different machine
- **Kubernetes** - Pods communicate across network

The Docker example above uses `gate:25567` (service name) which is correct for container networks.

All connections require valid Floodgate keys for authentication.

:::

---

## Internals & System Architecture

_For developers who want to understand how Gate's Bedrock support works under the hood._

### Managed Mode Architecture

Gate's managed mode represents a complete lifecycle management system for Geyser Standalone. When enabled, Gate becomes responsible for every aspect of Geyser's operation, from initial setup to graceful shutdown. This approach eliminates the complexity of manual Geyser configuration while providing developers with full control through configuration overrides.

The managed system operates through five core phases: **automatic key generation**, **intelligent JAR management**, **dynamic configuration generation**, **process orchestration**, and **ready state detection**. Each phase is designed to handle edge cases and failure scenarios gracefully, ensuring that Bedrock support remains robust even in challenging deployment environments.

#### Automatic Key Generation

Gate implements cryptographically secure key generation that follows Floodgate's exact specifications. When no encryption key exists, the system automatically creates a 16-byte AES-128 key using the operating system's secure random number generator. This key serves as the shared secret between Geyser and Gate for authenticating Bedrock player data.

The key generation process includes several security measures: secure file permissions are set to prevent unauthorized access, parent directories are created automatically to handle complex deployment structures, and the key format exactly matches what Floodgate expects. This eliminates the common configuration errors that occur when keys are generated manually or copied incorrectly between systems.

#### Smart JAR Management

Gate's JAR management system implements intelligent HTTP caching to minimize bandwidth usage and startup time. Rather than downloading Geyser on every startup, the system uses HTTP conditional requests with ETag and Last-Modified headers to determine if updates are available. This approach respects Geyser's distribution server while ensuring users always run the latest compatible version.

The download system includes comprehensive error handling, timeout management, and integrity verification. When updates are available, downloads happen in the background with progress logging, and the system gracefully handles network failures or corrupted downloads by falling back to cached versions when possible.

#### Configuration Generation & Deep Merging

Gate generates optimized Geyser configurations tailored specifically for proxy integration. The base configuration includes performance tunings discovered through extensive testing, proper proxy protocol settings, and security configurations that work seamlessly with Gate's authentication system.

User customizations are applied through a deep merging algorithm that preserves the structure of nested configuration options. This means users can override specific settings like `bedrock.compression-level` without affecting other `bedrock` section options, providing fine-grained control while maintaining sensible defaults for unconfigured options.

#### Process Orchestration & Ready Detection

Gate manages Geyser as a child process, handling all aspects of lifecycle management including startup argument construction, environment setup, and graceful shutdown coordination. The system monitors Geyser's output streams to detect when the service becomes ready to accept connections, ensuring that Gate doesn't route traffic before Geyser is prepared to handle it.

The process management includes automatic restart capabilities on configuration changes, resource cleanup on shutdown, and comprehensive logging integration that merges Geyser's output with Gate's logging system for unified troubleshooting.

### Floodgate Protocol Implementation

Gate includes a complete, native implementation of the Floodgate protocol, eliminating the need for backend server plugins. This implementation handles the complex cryptographic operations required to securely authenticate Bedrock players and extract their platform-specific information.

#### Bedrock Player Data Processing

The Floodgate protocol encodes comprehensive player information in an encrypted, structured format. Gate's implementation can decode this data to extract player usernames, Xbox User IDs (XUIDs), device platform information, language preferences, input methods, and other metadata that helps servers provide platform-appropriate experiences.

The data extraction process includes robust validation to prevent malformed or malicious data from affecting server operation. Each field is validated according to Floodgate's specification, with appropriate error handling for edge cases like missing usernames or invalid XUIDs.

#### Programmatic Access to Bedrock Data

For developers building Gate plugins or extensions, Gate provides direct access to Bedrock player information through the context system. This allows you to create platform-specific features and optimizations in your Go code.

```go
import (
    "go.minekube.com/common/minecraft/component"
    "go.minekube.com/gate/pkg/edition/bedrock/geyser"
    "go.minekube.com/gate/pkg/edition/java/proxy"
)

func handlePlayerJoin(event *proxy.PostLoginEvent) {
    player := event.Player()

    // Check if player is from Bedrock Edition
    if bedrockData := geyser.FromContext(player.Context()); bedrockData != nil {
        // This is a Bedrock player - access device info
        if bedrockData.DeviceOS == geyser.DeviceOSAndroid {
            player.SendMessage(&component.Text{Content: "Welcome mobile player!"})
        }

        // Access other Bedrock data:
        // bedrockData.Username, bedrockData.Xuid, bedrockData.DeviceOS,
        // bedrockData.InputMode, bedrockData.Language, etc.
    }
}
```

This programmatic access enables sophisticated cross-platform features like platform-specific optimizations, and targeted messaging based on the player's device capabilities.

#### Deterministic UUID Generation

One of the most critical aspects of cross-platform play is ensuring Bedrock players receive consistent Java Edition UUIDs across sessions. Gate implements a deterministic UUID generation algorithm that creates RFC 4122-compliant UUIDs from Bedrock XUIDs using cryptographic hashing.

This approach ensures that the same Bedrock player always receives the same Java UUID, enabling proper player data persistence, permissions systems, and plugin compatibility. The algorithm uses SHA1 hashing with a Floodgate-specific namespace to prevent UUID collisions while maintaining deterministic behavior.

### Comprehensive Device Detection

Gate's device detection system provides servers with detailed information about player platforms, enabling platform-specific features and optimizations. The system recognizes all major Bedrock platforms including mobile devices, gaming consoles, desktop clients, and emerging platforms.

#### Platform Classification Intelligence

The device detection goes beyond simple platform identification to provide intelligent categorization. The system understands that Amazon Fire devices run Android-based Fire OS, that Samsung Gear VR operates on Android, and that different input methods (touch, controller, keyboard) affect gameplay mechanics.

This intelligence enables servers to make informed decisions about features like UI scaling, control schemes, and performance optimizations. For example, a server might enable simplified controls for mobile players while providing full keyboard shortcuts for desktop users.

#### Cross-Platform Compatibility Handling

The detection system includes special handling for platform-specific quirks and limitations. It understands console-specific behaviors, mobile device performance constraints, and the unique characteristics of different Bedrock client implementations. This knowledge helps Gate provide appropriate translations and optimizations for each platform.

The system also handles edge cases like players switching between devices, platform spoofing attempts, and the introduction of new Bedrock platforms through a flexible, extensible architecture that can adapt to Mojang's evolving Bedrock ecosystem.

---

## Troubleshooting

### Common Issues

:::: details Bedrock Players Can't Connect

**Symptoms:**

- "Unable to connect to world" on Bedrock clients
- Geyser shows connection timeouts

**Solutions:**

1. **Check UDP port** - Ensure port 19132 is open for UDP traffic:

   ```bash
   # Test UDP port accessibility
   nc -u -l 19132  # On server
   nc -u server-ip 19132  # From client
   ```

2. **Verify managed mode status** - Check Gate logs for Geyser startup:

   ```log
   INFO bedrock.managed geyser standalone process started pid=1234
   INFO [GEYSER] Done (5.2s)! Run /geyser help for help!
   ```

3. **Check firewall** - Allow UDP 19132 and TCP 25567:
   ```bash
   sudo ufw allow 19132/udp  # Bedrock clients
   sudo ufw allow 25567/tcp  # Geyser to Gate
   ```

::::

:::: details Authentication Errors

**Symptoms:**

- "Failed to verify username" in logs
- Players kicked during login with authentication errors

**Solutions:**

1. **Verify key generation** - Check if Floodgate key was created:

   ```bash
   ls -la floodgate.pem
   # Should show: -rw------- (0600 permissions)
   # Should be exactly 16 bytes
   ```

2. **Check key permissions** - Ensure Gate can read the key:

   ```bash
   chmod 600 floodgate.pem
   chown gate:gate floodgate.pem
   ```

3. **Validate key format** - Regenerate if corrupted:
   ```bash
   # Delete old key and restart Gate (auto-generates new one)
   rm floodgate.pem
   gate --config config.yml
   ```

::::

:::: details Performance Issues

**Symptoms:**

- High latency for Bedrock players
- Server lag when Bedrock players join

**Solutions:**

1. **Tune Geyser settings** - Add performance overrides:

   ```yaml
   bedrock:
     managed:
       enabled: true
       configOverrides:
         bedrock:
           compression-level: 8 # Higher compression
           mtu: 1200 # Optimize packet size
         use-direct-connection: true
         disable-compression: false
   ```

2. **Increase memory** - Add JVM args for Geyser:

   ```yaml
   bedrock:
     managed:
       enabled: true
       extraArgs: ['-Xmx2G', '-XX:+UseG1GC']
   ```

3. **Network optimization** - Reduce network overhead:
   ```yaml
   bedrock:
     managed:
       enabled: true
       configOverrides:
         scoreboard-packet-threshold: 20
         enable-proxy-connections: false
   ```

::::

### Manual Setup Issues

:::: details Geyser Can't Connect to Gate

**Symptoms:**

- Geyser shows "Connection refused" or timeout errors
- Geyser fails to connect to Gate's listener

**Solutions:**

1. **Check startup order** - Gate must be running before Geyser:

   ```bash
   # Verify Gate is listening on the configured port
   netstat -tlnp | grep 25567
   ```

2. **Verify configuration alignment**:

   ```yaml
   # Gate config - geyserListenAddr
   bedrock:
     geyserListenAddr: 'localhost:25567'

   # Geyser config - java.port must match
   java:
     address: localhost
     port: 25567
   ```

   Geyser 2.x reads the Java target from `java.address` / `java.port`. A Geyser
   that still uses the pre-2.0 layout spells the same settings
   `remote.address` / `remote.port`, and its own config migration renames
   `remote:` to `java:` when it upgrades the file. Adding `remote:` to a config
   already at `config-version: 5` or newer does nothing: Geyser ignores the
   section without a warning and dials its default `127.0.0.1:25565`, so Gate's
   listener sees no connection at all.

3. **Check firewall/networking**:
   ```bash
   # Test TCP connectivity from Geyser to Gate
   telnet gate-host 25567
   ```

::::

:::: details Floodgate Key Errors

**Symptoms:**

- "Failed to decrypt bedrock data" in Gate logs
- Authentication failures for Bedrock players

**Solutions:**

1. **Verify key file paths match**:

   ```bash
   # Same key must exist at both locations
   ls -la /path/to/key.pem  # Gate's floodgateKeyPath
   ls -la /geyser/key.pem   # Geyser's floodgate-key-file
   ```

2. **Check key file permissions**:

   ```bash
   chmod 600 key.pem
   chown gate:gate key.pem  # For Gate process
   chown geyser:geyser key.pem  # For Geyser process
   ```

3. **Regenerate if corrupted**:
   ```bash
   # Generate new 16-byte key
   openssl rand -out key.pem 16
   # Copy to both Gate and Geyser locations
   cp key.pem /path/to/gate/floodgate.pem
   cp key.pem /path/to/geyser/key.pem
   ```

::::

:::: details Configuration Sync Issues

**Symptoms:**

- Players can connect but experience issues
- Inconsistent behavior between Java and Bedrock players

**Solutions:**

1. **Verify proxy protocol settings**:

   ```yaml
   # Geyser 2.x MUST send the HAProxy/PROXY header to Gate
   advanced:
     java:
       use-haproxy-protocol: true
   ```

   On a Geyser that still uses the pre-2.0 layout the same switch is
   `remote.use-proxy-protocol: true`, which Geyser migrates on its own when it
   upgrades the file. Adding that legacy key to an already-migrated config
   (`config-version: 5` or newer) is silently ignored.

2. **Check authentication mode alignment**:

   ```yaml
   # Both must use floodgate
   java:
     auth-type: floodgate
   ```

   Geyser 2.x reads the auth mode from `java.auth-type`. The pre-2.0 layout puts
   it at `remote.auth-type` instead, and Geyser's config migration moves it to
   `java.auth-type` while the file is below `config-version: 5`. On a config
   already at the current version the `remote:` key is ignored without a
   warning, so Geyser keeps the auth mode `java.auth-type` already holds.

3. **Ensure passthrough settings are correct**:
   ```yaml
   # For best integration with Gate
   passthrough-motd: true
   passthrough-player-counts: true
   ```

::::

### Debug Mode

Enable detailed logging for troubleshooting:

:::: code-group

```yaml [config.yml]
bedrock:
  enabled: true
  managed:
    enabled: true
    configOverrides:
      debug-mode: true
      log-player-ip-addresses: true
```

::::

### Getting Help

1. **Check logs** - Gate, Geyser, and backend server logs all contain useful information
2. **Verify versions** - Ensure Gate, Geyser, and server versions are compatible
3. **Community support** - Join the [Gate Discord](https://minekube.com/discord) for help
4. **GitHub issues** - Report bugs with logs and reproduction steps at [gate/issues](https://github.com/minekube/gate/issues)

## Supported Features

### Fully Supported

- **Cross-platform play** - All Bedrock devices can join Java servers
- **Authentication** - Secure Xbox Live authentication via Floodgate
- **Chat & commands** - Full compatibility between editions
- **World interaction** - Building, mining, crafting work normally
- **Device detection** - Server can identify player platforms
- **Inventory sync** - Items transfer correctly between editions
- **Minekube Connect** - [Connect](https://connect.minekube.com/) supports Bedrock players through the managed Connect edge and standard Gate connectors. Endpoint names, `play.minekube.net` subdomains, and custom domains continue to route as usual.

### Partial Support

- **Custom items** - Java-specific items may render differently
- **Resource packs** - Bedrock packs need special conversion
- **Some plugins** - Java-specific plugins may not work with Bedrock players

### Not Supported

- **Bedrock-exclusive features** - Education Edition content, some UI elements
- **Java mods** - Forge/Fabric mods don't work with Bedrock clients
- **Complex redstone** - Some advanced redstone may behave differently
- **Lite Mode** - Gate Lite is a thin Java protocol reverse proxy and is not the right place to run Bedrock translation. Use standard Gate for self-hosted Bedrock support.

---

_For more information about Geyser and Floodgate, visit the [GeyserMC Wiki](https://wiki.geysermc.org/)._
