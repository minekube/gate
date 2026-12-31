# gate-blood

A Minecraft proxy written in [Blood](https://github.com/anomalyco/blood). It is a port of
[Gate](https://github.com/minekube/gate), which is written in Go.

Players connect to the proxy, and the proxy puts them on your servers and moves them between those
without a new login. You can run it as it is, or use it as a library and build your own proxy.

## State

This is an early port. Blood itself is pre-alpha.

- It knows the protocol of Java Edition 1.7.2 to 26.4.1.
- It was tried with scripted clients and servers on 23 versions from 1.7 to 26.1, and with bots on
  real Paper servers from 1.8.8 to 26.1.2. No client newer than 26.1 was tried.
- It was built and run on x86-64 Linux only.

**Security:** login encryption and TLS use AWS-LC through thin wrappers that nobody audited. Some
other parts, such as the 26.4 key exchange, hashes and Velocity signatures, use Blood's `std.crypto`,
which Blood's own docs call early pre-alpha and unaudited, not for production.

## Build and run

You need Blood 0.0.28.

```sh
blood build gate.main -o gate
./gate config.yml
```

Without an argument the proxy reads `config.yml` in the current folder. `./gate --help` lists the
options. On SIGINT and SIGTERM every player gets the shutdown message before the proxy ends.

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

The sections `via`, `bedrock` and `connect` are not ported. The proxy warns at start when one of them
is switched on.
A `favicon` may be a data URL or the path of a PNG file. Files are not resized, so use 64x64 pixels.

## Use it as a library

| Package | What it does |
| --- | --- |
| `gate.proxy` | The proxy: sessions, servers, hooks, commands, Lite mode, limits |
| `gate.proto` | Packets, packet ids, text components |
| `gate.crypto` | Login encryption |
| `gate.mojang` | Asks Mojang's session server about players |
| `gate.query`, `gate.api`, `gate.health` | Server query, Gate's API, gRPC health check |

`apps/gate` puts them together into the stock proxy. `apps/lobby` is an example of your own: about
80 lines with a greeting, commands, resource packs, transfers and a cookie. It listens on port 25565
and expects two servers in offline mode with BungeeCord forwarding on ports 25566 and 25567:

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
        gate.proxy.Players.act(player.profile.id, .ActionBar { text: gate.proto.text.Text.parse("§aWelcome!") })
    }
}
```

`gate.proxy.Players` works from hooks and from your own tasks. It lists players, sends messages,
connects, kicks, and `act` does the rest: titles, action bars, tab list texts, resource packs,
transfers and cookies. `adopt` takes over a connection you accepted yourself, such as the end of a
tunnel, with what you know about its player. All hooks are in `pkg/proxy/api.blood`. They run on the
event loop that serves the player, so they must not block.

## Work on it

`blood check` checks the code and `blood test` runs the unit tests.

- **A new Minecraft version:** add it to [`tools/protocol.txt`](tools/protocol.txt), which explains its
  format, and run `python3 tools/gen_protocol.py`. Packets whose content changed are in `pkg/proto`.
- **The API:** `pkg/api/gate_service.proto` describes it, for making clients. The server side is
  written by hand in `pkg/api`, so change both.
- **End-to-end tests:** `tests/e2e/run.sh` plays whole sessions with bots, also on real Paper servers.
  It needs Node.js.
- **Benchmarks:** `tests/bench/run.sh` puts the same load on several builds. It needs Go.

## Not ported

- Bedrock players (Geyser and Floodgate), Connect, and Via version translation
- Boss bars, sounds and tab list entries of the proxy itself
- Hooks for plugin messages, and changing a player's profile at login
- Gate's telemetry, its config generator and TOML configs

## License

Apache License 2.0, as Gate. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
