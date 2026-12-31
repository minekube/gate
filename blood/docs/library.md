---
title: Your own proxy
nav_order: 14
---

# Your own proxy

The stock proxy is a thin program around a library. With that library you write a proxy that does what
you want: commands, a queue, parties, permissions from your database. There are no plugins to load. Your
code and the proxy become one program.

You need [Blood](https://blood-lang.org/) 0.0.28 and Clang 19 or newer.

## A project

`blood new mine` makes one. Its `package.blood` names the packages and what they may do:

```blood
Package {
    name: "mine"
    version: "0.1.0"
    entry: "mine.main"
    ffi: Ffi {}
    deps: [
        Dep { name: "gate.proto", source: .Git { url: "https://github.com/simplecloudapp/gate-blood.git", tag: "v0.1.0", path: "pkg/proto" } }
        Dep { name: "gate.crypto", source: .Git { url: "https://github.com/simplecloudapp/gate-blood.git", tag: "v0.1.0", path: "pkg/crypto" }, allow_ffi: true }
        Dep { name: "gate.proxy", source: .Git { url: "https://github.com/simplecloudapp/gate-blood.git", tag: "v0.1.0", path: "pkg/proxy" }, caps: [.Clock, .Net, .Random, .Scheduler], allow_ffi: true }
        Dep { name: "gate.mojang", source: .Git { url: "https://github.com/simplecloudapp/gate-blood.git", tag: "v0.1.0", path: "pkg/mojang" }, caps: [.Clock, .Fs, .Net, .Process, .Random, .Scheduler], allow_ffi: true }
        Dep { name: "http", source: .Blood, caps: [.Clock, .Fs, .Net, .Process, .Random, .Scheduler] }
        Dep { name: "tls.awslc", source: .Blood, caps: [.Fs, .Random], allow_ffi: true }
        Dep { name: "log", source: .Blood, caps: [.Clock, .Env, .Fs, .Stdio] }
    ]
    grants: [
        Grant { via: ["http", "schedule"], source: .Blood, caps: [.Clock] }
        Grant { via: ["http", "tls"], source: .Blood, caps: [.Fs] }
        Grant { via: ["http", "tls.io"], source: .Blood, caps: [.Fs, .Net] }
    ]
}
```

`blood pkg lock` downloads them. This `main.blood` is a whole proxy, with a greeting and `/hub`:

```blood
namespace mine

pub fn main() -> u8 {
    provide { std.sys.Host, std.os.Libc, gate.crypto.Sys, tls.awslc.Sys, std.tasks.PoolTasks, std.Log.Null } {
        provide { log.Stderr(log.Stderr.Config {}), tls.awslc.Live, http.DnsLookup } {
            provide { http.Client.Reactor(http.ClientReactorConfig {}) } {
                provide { gate.proxy.Players.Live, Mine, gate.mojang.Sessions(gate.mojang.SESSION_SERVER) } {
                    match (try gate.proxy.run(config())) {
                        .Ok(_) => 0,
                        .Err(_) => {
                            std.Log.error("cannot listen on that port")
                            1
                        },
                    }
                }
            }
        }
    }
}

priv fn config() -> gate.proxy.Config {
    gate.proxy.Config {
        bind: "0.0.0.0:25565",
        servers: [
            gate.proxy.Server { name: "lobby", address: "127.0.0.1:25566" },
            gate.proxy.Server { name: "game", address: "127.0.0.1:25567" },
        ],
        fallback: ["lobby"],
        motd: gate.proto.text.Text.parse("§6My proxy"),
        forwarding: .Velocity,
        forwarding_secret: "change-me",
    }
}

layer Mine: gate.proxy.Events needs { gate.proxy.Players } {
    fn connected(player: gate.proxy.Player, _previous: str) {
        gate.proxy.Players.act(player.profile.id, .ActionBar { text: gate.proto.text.Text.parse("§aWelcome!") })
    }

    fn commands() -> Vec<gate.proxy.Command> { [gate.proxy.Command { name: "hub" }] }
    fn run(_player: gate.proxy.Player, _name: str, _args: str) -> gate.proxy.Chat { .Connect { server: "lobby" } }
}
```

```sh
blood build mine.main -o mine
./mine
```

It takes [`velocity` forwarding](forwarding.md), so your servers need the same secret.

## Hooks

`Mine` is a layer of `gate.proxy.Events`. It names the hooks you want, and the others do what Gate does.
They are all in
[`pkg/proxy/api.blood`](https://github.com/simplecloudapp/gate-blood/blob/main/pkg/proxy/api.blood):

| When | Hooks |
| --- | --- |
| The proxy starts, or its servers change | `ready`, `servers_changed` |
| Somebody connects | `handshake`, `ping`, `pre_login`, `login_answer`, `login` |
| Players move between servers | `choose_server`, `before_connect`, `backend_host`, `login_message`, `connected`, `kicked`, `disconnected` |
| Players write | `chat`, `command`, `commands`, `run`, `complete`, `permission`, `suggestions`, `server_commands` |
| A client or a server talks | `channels` and `message` for plugin messages, `changed`, `server_brand`, `transfer`, `pack_offered`, `pack_removed`, `pack_status`, `cookie`, `server_cookie` |

They run on the event loop that serves the player, so **they must not wait** for a database or the network.
Start a task for that, and tell the player from there.

## Players

`gate.proxy.Players` works from hooks and from your own tasks:

| | |
| --- | --- |
| `list`, `find` | Who is online |
| `send`, `connect`, `kick` | A message, another server, goodbye |
| `act` | Titles, action bars, boss bars, sounds, the player list, resource packs, transfers, cookies, plugin messages, chat in a player's name |
| `add_server`, `remove_server` | Servers that come and go |
| `packs`, `tab_list` | What a client has right now. They wait for an answer, so call them from a task |
| `adopt` | Takes over a connection that you accepted yourself |
| `stop` | Ends the proxy |

Nothing happens on clients too old for one of them.

## More packages

| Package | |
| --- | --- |
| `gate.proto` | Packets, packet ids, text components |
| `gate.mojang` | Asks Mojang's session server about players |
| `gate.bedrock`, `gate.via`, `gate.connect` | [Bedrock](bedrock.md), [other versions](versions.md), [Connect](connect.md) |
| `gate.api`, `gate.health`, `gate.query` | The [API](api.md), the health check, server query |
| `gate.native` | Downloads and runs programs next to the proxy |

[`apps/gate`](https://github.com/simplecloudapp/gate-blood/tree/main/apps/gate) shows how the stock proxy
puts them together, and
[`apps/lobby`](https://github.com/simplecloudapp/gate-blood/blob/main/apps/lobby/main.blood) is a larger
example, with boss bars, resource packs, transfers and cookies.
