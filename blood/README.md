# Gate in Blood

Gate, written in [Blood](https://github.com/anomalyco/blood) instead of Go. It is a **beta**: try it, but do
not run a production network on it yet. [State](#state) says why.

It comes with every [release of Gate](https://github.com/minekube/gate/releases), under the same version
and with the same config. What changes in the Go Gate changes here, too.

| | |
| --- | --- |
| Programs | `gate-blood_VERSION_linux_amd64`, `linux_arm64`, `darwin_arm64` and `windows_amd64.exe` |
| Image | `ghcr.io/minekube/gate/blood`, and with Java `ghcr.io/minekube/gate/blood/jre` |

[FllipEis](https://github.com/FllipEis) wrote it as
[gate-blood](https://github.com/simplecloudapp/gate-blood), which is also its name below.

Players connect to the proxy, and the proxy puts them on your servers and moves them between those
without a new login. You can run it as it is, or use it as a library and build your own proxy.

## Speed

How much each proxy gets done when it has nothing left to spare:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="tests/bench/speed-dark.svg">
  <img src="tests/bench/speed-light.svg" width="880" alt="Logins, server switches and chunk data per second on 1, 2 and 4 cores. gate-blood does the most in every test.">
</picture>

What the same crowd of moving players costs:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="tests/bench/load-dark.svg">
  <img src="tests/bench/load-light.svg" width="880" alt="Typical delay, CPU and memory with 1,000, 3,000 and 5,000 players. gate-blood has the lowest value in every test.">
</picture>

- All players were simulated 26.4.1 clients with encryption, on the same machine as the proxy and
  without a real network. They only walked around and received chunks.
- The core counts are three different machines: a small shared server, a dedicated server and a desktop
  PC. Compare the proxies within a group, not the groups with each other.
- 1 and 4 cores were measured with version 0.1.0 and show the middle of three rounds. 2 cores were
  measured with a later build and show the mean of two rounds.
- Velocity ran with the settings its documentation recommends, which reserve 1 GB of memory. With a heap
  of 256 MB it used 493 MB for 1,000 idle players, and gate-blood 37 MB.
- 5,000 players were too many for 2 cores: the typical delay was 31 ms with gate-blood and 223 ms with
  Gate, and Velocity did not finish the test within 90 seconds.

[`tests/bench/run.sh`](tests/bench/run.sh) repeats the tests.

## State

This is an early port. Blood itself is pre-alpha.

- It knows the protocol of Java Edition 1.7.2 to 26.4.1.
- It was tried with scripted clients and servers on 23 versions from 1.7 to 26.1, and with bots on
  real Paper servers from 1.8.8 to 26.1.2.
- On 26.2, 26.3 and 26.4.1 the official client joined two Paper servers through it, moved between them
  and wrote in chat. On 26.4.1 a player with a real account joined, too.
- Real clients with Forge 1.12.2, 1.20.1 and 26.4.1, and with NeoForge on 1.21.1, joined two servers
  through it, moved between them and wrote in chat. No mods with content were tried.
- Bedrock Edition was tried with a scripted client through Geyserite, Geyserlite and Geyser, without real
  Xbox accounts.
- Connect was tried with scripted networks and with the server and client of Connect's Go module, never
  with the real network.
- The tests run on Linux with x86-64 and ARM processors, on macOS and on Windows. On Windows the proxy
  uses one processor core, `bind` must be an IPv4 address, and servers see port 0 for every player.

**Security:** login encryption and TLS use AWS-LC through thin wrappers that nobody audited. Some
other parts, such as the 26.4 key exchange, hashes and Velocity signatures, use Blood's `std.crypto`,
which Blood's own docs call early pre-alpha and unaudited, not for production.

## Build and run

You need Blood 0.0.30 and Clang 19 or newer.

```sh
blood build gate.main -o gate
./gate config.yml
```

Without an argument the proxy looks for `config.json`, `config.yaml` or `config.yml` in the current
folder, and without a file it runs on the defaults. `./gate config --type simple --write` writes a
config to start from; there are `full`, `minimal`, `simple`, `lite` and `bedrock`. `./gate --help`
lists the options and the `GATE_*` variables. On SIGINT and SIGTERM every player gets the shutdown
message before the proxy ends.

The binary needs a CPU with AVX2. With `BLOOD_CPU=generic` before `blood build` it runs on any, and the
[`Dockerfile`](Dockerfile) builds it that way:

```sh
docker build -t gate-blood .
docker run -p 25565:25565 -v ./config.yml:/config.yml gate-blood
```

## Config

[`config.yml`](config.yml) explains every setting and shows its default. Configs written for Gate work
as they are. A small one:

```yaml
config:
  bind: 0.0.0.0:25565
  servers:
    lobby: localhost:25566
    game: localhost:25567
  try: [lobby]
  forwarding:
    mode: velocity
    velocitySecret: change-me
```

With `via: {enabled: true}` players may join servers of other versions than their own. The proxy
downloads [Vivianite](https://github.com/minekube/vivianite) for that and runs it next to itself. With
`engine: vialite` it takes [vialite](https://github.com/minekube/vialite), which can also translate to
servers older than 1.8. That always is a process of its own, too, also with `mode: embedded`.

With `bedrock: true` players of Bedrock Edition may join, too. The proxy downloads
[Geyserite](https://github.com/minekube/geyserite) and runs it next to itself. Geyserlite, Geyser's own
jar, or a Geyser that runs elsewhere with the same Floodgate key work as well. Geyserlite always is a
process of its own, also with `mode: embedded`.

With `connect: {enabled: true}` players come through tunnels that the proxy opens to the
[Connect](https://connect.minekube.com/) network, so it needs no open port. The proxy then registers
itself there. `connect.service` runs a small network of your own instead: other proxies watch this one
and become its servers.

A `favicon` may be a data URL or the path of a PNG or JPEG file. Files above 64x64 pixels are made
smaller.

The proxy refuses a config for the same mistakes as Gate. Two things differ: `velocity` and
`bungeeguard` forwarding need a secret, and text for players may use translation keys.

## Use it as a library

| Package | What it does |
| --- | --- |
| `gate.proxy` | The proxy: sessions, servers, hooks, commands, Lite mode, limits |
| `gate.proto` | Packets, packet ids |
| `ink` | Chat text: components, MiniMessage, `§` codes, JSON and NBT of every version. Works without the proxy |
| `vein` | Commands with typed arguments: reading, completing, and the packets that show them to players. Works without the proxy |
| `gate.crypto` | Login encryption |
| `gate.mojang` | Asks Mojang's session server about players |
| `gate.bedrock` | Bedrock players: Floodgate, the listener for Geyser, and running Geyser |
| `gate.query`, `gate.api`, `gate.health` | Server query, Gate's API, gRPC health check |
| `gate.via` | Runs Vivianite or vialite in front of the servers, to translate versions |
| `gate.native` | Finds, downloads and runs native programs next to the proxy |
| `gate.connect` | Players through the tunnels of a Connect network, or such a network of your own |
| `gate.limbo` | A small server without a world, where players wait or choose where to go. Works without the proxy |

`apps/gate` puts them together into the stock proxy. `apps/lobby` is an example of your own: about
90 lines with a greeting, a boss bar, commands, resource packs, transfers and a cookie. It listens on
port 25565 and expects two servers in offline mode with BungeeCord forwarding on ports 25566 and 25567:

```sh
blood build lobby.main -o lobby
./lobby
```

A proxy of your own is a `gate.proxy.Config` and a layer with the hooks you want. Hooks you leave out
do what Gate does.

```blood
layer Mine: gate.proxy.Events needs { gate.proxy.Players } {
    fn choose_server(_player: gate.proxy.Player) -> Option<str> { .Some("lobby") }
    fn connected(player: gate.proxy.Player, _previous: str) {
        gate.proxy.Players.act(player.profile.id, .ActionBar { text: ink.parse("§aWelcome!") })
    }
}
```

`gate.proxy.Players` works from hooks and from your own tasks. It lists players, sends messages,
connects, kicks, and `act` does the rest: titles, action bars, boss bars, sounds, the texts and
entries of the player list, resource packs, transfers, cookies, plugin messages, and chat lines in a
player's name. Nothing happens on clients too old for one of them. `adopt` takes over a connection you
accepted yourself, such as the end of a tunnel, with what you know about its player. `packs` and
`tab_list` tell what a player's client has right now. They wait for an answer, so call them from a
task of your own, and the second one needs `keep_tab_list` in the config.

The hooks are in `pkg/proxy/api.blood`. They run on the event loop that serves the player, so they must
not block. A parameter marked `mut` is yours to change.

| When | Hooks |
| --- | --- |
| The proxy starts, or its servers change | `ready`, `servers_changed` |
| Somebody connects | `handshake`, `ping`, `pre_login`, `login_answer`, `login` |
| Players move between servers | `choose_server`, `before_connect`, `backend_host`, `login_message`, `connected`, `kicked`, `disconnected` |
| Players write | `chat`, `command`, `commands`, `run`, `complete`, `permission`, `suggestions`, `server_commands` |
| A client or a server talks | `channels` and `message` for plugin messages, `changed`, `server_brand`, `transfer`, `pack_offered`, `pack_removed`, `pack_status`, `cookie`, `server_cookie` |

`tests/ext` uses nearly all of them in one small proxy. Code before `Players.stop()` and after `run` runs
at shutdown.

### A limbo of your own

A limbo is a server on which nothing happens. Players stand on an invisible floor, and you can give them
items to use, chest windows to click in, forms on Bedrock, messages and sounds. It is made for waiting
rooms and menus: with 100 waiting players it takes about 5 MB of memory on Linux and hardly any CPU.
Only this Gate has it, the one in Go does not.

`apps/limbo` is an example. Together with `apps/lobby` it is a network with a waiting room:

```sh
blood build limbo.main -o limbo
./limbo &
./lobby
```

A limbo of your own is a `gate.limbo.Config` and a layer with the hooks `ready`, `joined`, `used`,
`clicked`, `picked`, `command` and `left`. `gate.limbo.Guests` acts on players from hooks and from your own tasks:

```blood
layer Room: gate.limbo.Events needs { gate.limbo.Guests } {
    fn ready() {}
    fn joined(visitor: gate.limbo.Visitor) {
        gate.limbo.Guests.act(visitor.at, .Hotbar([gate.limbo.Item { name: "compass", title: .Some(ink.text("Menu")) }]))
    }
    fn used(visitor: gate.limbo.Visitor, _slot: u64) { gate.limbo.Guests.act(visitor.at, .Open(menu())) }
    fn clicked(visitor: gate.limbo.Visitor, _slot: u64) { gate.limbo.Guests.act(visitor.at, .Close) }
    fn picked(_visitor: gate.limbo.Visitor, _button: u64) {}
    fn command(_visitor: gate.limbo.Visitor, _line: str) {}
    fn left(_visitor: gate.limbo.Visitor) {}
}
```

- `gate.limbo.run` serves until `Guests.stop`. Run it in a program of its own, or in a task next to
  `gate.proxy.run`.
- It speaks Minecraft 1.21.11 only. Turn on `via` in the proxy for players with other versions.
- **Only the proxy may reach it**, because it asks nobody who a player is. Let it listen on `127.0.0.1`,
  and on a machine with other users set `secret`, too, and `bungeeguard` forwarding in the proxy.
- A player with `visitor.forms` can get an `Action.Form`, a list of buttons. On a touch screen it takes one
  tap where a window takes two. Geyser and Geyserite with Floodgate show them to players from Bedrock. It is
  no proof that somebody comes from Bedrock, as a modified Java client can say that it shows forms, too.
- Players do not see each other, and what they write in chat is ignored.

## Watch it from outside

The API and the health check take calls over gRPC, gRPC-Web and Connect, also compressed with gzip, so
clients made for Gate work. The health check answers `Check`, `List` and `Watch`.

The proxy can send metrics and traces to an OpenTelemetry collector, with Gate's names and
environment variables. Nothing is sent or kept until one of the first two is `true`:

| Variable | Meaning |
| --- | --- |
| `OTEL_METRICS_ENABLED`, `OTEL_TRACES_ENABLED` | What to send |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | The collector, by default `localhost:4317` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` (default) or `http/protobuf` |
| `OTEL_EXPORTER_OTLP_INSECURE` | `true` for a collector without TLS |
| `OTEL_EXPORTER_OTLP_HEADERS` | `name=value,name=value` |
| `OTEL_EXPORTER_OTLP_METRICS_PERIOD` | Time between metrics, by default `30s` |
| `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, `OTEL_RESOURCE_ATTRIBUTES` | How the proxy calls itself |

The exporter variables also exist for one signal, as in `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`. Metrics
never tell who a player is. Traces contain names and addresses.

## Work on it

`blood check` checks the code and `blood test` runs the unit tests.

- **A new Minecraft version:** add it to [`tools/protocol.txt`](tools/protocol.txt), which explains its
  format, and run `python3 tools/gen_protocol.py`. Packets whose content changed are in `pkg/proto`.
- **The version of a limbo:** `pkg/limbo/data.blood` comes from Mojang's server of that version.
  [`tools/limbo/gen.mjs`](tools/limbo/gen.mjs) makes it from the reports that the server writes and from
  the registries that it sends, which `tools/limbo/record.mjs` records.
- **The API:** `pkg/api/gate_service.proto` describes it, for making clients. The server side is
  written by hand in `pkg/api`, so change both.
- **End-to-end tests:** `tests/e2e/run.sh` plays whole sessions with bots, also on real Paper servers.
  It needs Node.js.
- **Benchmarks:** `tests/bench/run.sh` puts the same load on several builds. It needs Go.
  `tests/bench/charts.py` draws the charts above from the numbers in it.

## License

Apache License 2.0, as Gate. See [LICENSE](LICENSE) and [NOTICE](NOTICE). The programs also contain parts
of Blood and AWS-LC. Their licenses are in `gate-blood_VERSION_licenses.txt` of each release, and in the image
as `/usr/share/doc/gate/licenses.txt`.
