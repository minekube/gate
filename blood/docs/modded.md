---
title: Modded servers
nav_order: 6
---

# Modded servers

Forge, NeoForge and Fabric clients can join. The proxy passes on what client and server tell each other
about their mods.

Servers with mods need `online-mode=false`, like all others behind the proxy, and something that
understands [forwarding](forwarding.md):

| Server | Mod | `forwarding.mode` |
| --- | --- | --- |
| Fabric | [FabricProxy-Lite](https://modrinth.com/mod/fabricproxy-lite) | `velocity` |
| Forge 1.14 and newer, NeoForge | [Proxy Compatible Forge](https://github.com/adde0109/Proxy-Compatible-Forge) | `velocity` |
| Forge 1.12.2 and older | [BungeeForge](https://github.com/caunt/BungeeForge) | `legacy` |
| Hybrids such as Mohist | None, they read `spigot.yml` or `paper-global.yml` | Either |

Without one of them use `none`. Players then have the ids of offline mode.

On Fabric also install [CrossStitch](https://modrinth.com/mod/crossstitch) when mods add commands of their
own. It marks the arguments that only these mods know, so that the proxy can add its commands to the tree.

The server list can show your server as a modded one, with the mods of the first server that names any:

```yaml
config:
  status:
    announceForge: true
```

Loading many mods takes time. When players get `The server took too long to answer`, raise
`connectionTimeout`, and `readTimeout` if they lose the connection later.
