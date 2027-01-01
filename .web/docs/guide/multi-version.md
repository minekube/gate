---
title: "Gate Multi-Version Support"
description: "Let players join servers that run another Minecraft version than their own. Gate runs Vivianite for that, a port of ViaVersion, ViaBackwards and ViaRewind to Rust."
---

# Multi-Version Support

With two lines of config, players can join servers that run another Minecraft version
than their own, older or newer. The servers need no plugin for it:

```yaml
config:
  via:
    enabled: true
```

Gate downloads [Vivianite](https://connect.minekube.com/vivianite/) and starts it between
itself and your servers. That covers the servers in your config and those that are
[registered through the API](/developers/api/) while Gate runs.

Vivianite is a port of [ViaVersion, ViaBackwards and ViaRewind](https://viaversion.com/) to
Rust. All the knowledge about the versions in it comes from these projects and the people
behind them.

## Which versions work

| | Versions |
| --- | --- |
| Servers | 1.8 to 26.4.1 |
| Players | all versions that [Gate](/guide/compatibility) lets in |

For servers older than 1.8, select [ViaLite](/vialite/). With Vivianite, only players of
the same version can join them. Others read why they can't, and Gate's log says what to change.

With `velocity` forwarding, players need 1.13 or newer, as without Vivianite.

## How it works

```text
Java player                  -> Gate -> Vivianite -> server
Bedrock player -> Geyserite  -> Gate -> Vivianite -> server
```

- Gate logs the player in, chooses the server and fires all events, as always. Only what
  goes on to the server is translated.
- All [forwarding modes](/guide/config/) work through it: `legacy`, `bungeeguard` and `velocity`.
- For players of the same version as the server, Vivianite passes everything on as it is.
- Vivianite only listens on this machine, unless you set another `bind`.
- If it ends, Gate starts it again. Players on its servers have to join again.

One process translates for all servers in your config. Each server that is registered
through the API gets a process of its own, which needs about 6 MB while nobody plays.

## Options

```yaml
config:
  via:
    enabled: true
    engine: vivianite
    version: 0.1.0
```

| Option | What it does | Default |
| --- | --- | --- |
| `engine` | `auto`, `vivianite` or [`vialite`](/vialite/). See [below](#which-engine-runs) | `auto` |
| `version` | The [release](https://github.com/minekube/vivianite/releases) to run. Empty means the newest one | `""` |
| `binaryPath` | A program that is already on this machine, instead of a download | `""` |
| `mirror` | Another place for the releases, with the same layout as on GitHub | `""` |
| `offline` | Never download anything | `false` |
| `bind` | Where the engine listens for Gate, if there is only one server | a free port |
| `maxDynamicBackends` | How many servers that are registered through the API may be translated at once. `0` means no limit | `0` |

::: tip
Keep a line with `engine` if you pin a `version`, or set `binaryPath`, `mirror` or `offline`. Without one,
they are taken for those of ViaLite, as in configs from before Vivianite.
:::

Changes need a restart of Gate.

### Which engine runs

`auto` is Vivianite. A config without `engine` that says which ViaLite to run, with
a pinned `version`, `binaryPath`, `libraryPath`, `mirror`, `offline` or `mode: embedded`, keeps
ViaLite. `mode: subprocess` doesn't count, as it was in every config that Gate generated.

Gate says at each start what it runs:

```text
running vivianite component=vivianite version=0.1.0 newestMinecraft=26.4.1 path=...
```

### Updates and starts without the internet

Gate looks for the newest release at each start, so a restart is all it takes to support a
new Minecraft version in Vivianite. Gate itself also has to know the version of the player.

The program must have the checksum of its release. It is kept in the cache folder of the
user, in `gate/java/vivianite` (`/var/cache/gate` in the container image). Without the
internet, Gate starts the one it has.

On a machine that never has internet, install the
[program](https://github.com/minekube/vivianite/releases) by hand:

```yaml
config:
  via:
    enabled: true
    engine: vivianite
    binaryPath: /opt/vivianite/vivianite
```

With `engine: vivianite` and neither `version` nor `binaryPath`, Gate also takes `vivianite`
from your `PATH`.

There are programs for Linux (x86-64 and ARM64, also Alpine), macOS with Apple silicon and
Windows (x86-64).

## Bedrock players

[Geyserite](/guide/bedrock#the-geyserite-engine) translates Bedrock to Java before a player
reaches Gate. Then multi-version support works for them like for everybody else. It doesn't
replace Geyser: a Bedrock version that Geyserite doesn't know can't join.

## Not in Lite mode

[Gate Lite](/guide/lite) passes the connection on as it is, so that your servers log the players
in themselves. Nobody in between can read or translate it. Use classic mode for this.
