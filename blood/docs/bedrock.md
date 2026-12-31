---
title: Bedrock players
nav_order: 8
---

# Bedrock players

Players on phones, consoles and Windows can join with one line:

```yaml
config:
  bedrock: true
```

The proxy downloads [Geyserite](https://github.com/minekube/geyserite), which translates Bedrock Edition,
and runs it next to itself. Open UDP ports 19132 and 19133 and TCP port 19132. Players add your address
with port 19132.

Bedrock players log in with their Xbox account and need no Java account. Their names get a `_` in front, so
that they cannot take the name of a Java player. `usernameFormat` changes that.

## Which translator

| `managed.engine` | |
| --- | --- |
| `auto` (default) | Geyserite, or Geyserlite while only that lets the newest Bedrock Edition in |
| `geyserite` | Geyser in Rust. Needs the least memory |
| `geyserlite` | Geyser as a native program |
| `java` | Geyser's own jar. Needs Java, which the Docker images ending in `-jre` have |

`configOverrides` goes into Geyser's own config. A Geyser that you run yourself works too: leave `managed`
off, point it to `geyserListenAddr`, and give both the same Floodgate key.

## Floodgate on your servers

Servers with the Floodgate plugin can learn who is a Bedrock player:

```yaml
config:
  forwarding: {mode: velocity, velocitySecret: change-me}
  bedrock:
    managed: true
    backendFloodgate:
      enabled: true
      allowedServers: [lobby]
```

Copy `floodgate.pem` of the proxy to `plugins/floodgate/key.pem` of these servers. Players who linked a
Java account play as that one.

**Whoever has this key can join as any Bedrock player.** Keep it secret.
