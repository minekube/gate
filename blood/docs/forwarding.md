---
title: Forwarding
nav_order: 4
---

# Forwarding

The proxy checks who a player is, so your servers must not do it again: set `online-mode=false` in their
`server.properties`. They then have to learn the player's id, skin and address from the proxy, and that
is what forwarding does.

**Anyone who reaches such a server directly can join under any name.** Let only the proxy reach it, with a
firewall or a private network. With `velocity` and `bungeeguard` the server also refuses everybody who
does not know the secret.

| `forwarding.mode` | Servers | Protected by a secret |
| --- | --- | --- |
| `velocity` | Paper 1.13 and newer, Fabric, Forge and NeoForge with a mod | Yes |
| `bungeeguard` | Spigot and Paper with the plugin BungeeGuard | Yes |
| `legacy` (default) | Spigot and Paper from 1.7 on, as with BungeeCord | No |
| `none` | Any. All players look as if they came from the proxy, and their ids are the offline ones | No |

## Velocity

```yaml
config:
  forwarding:
    mode: velocity
    velocitySecret: change-me
```

In `config/paper-global.yml` of Paper:

```yaml
proxies:
  velocity:
    enabled: true
    online-mode: true
    secret: change-me
```

`online-mode` has to be the same as `onlineMode` of the proxy. Players older than 1.13 cannot join in
this mode.

## BungeeCord and BungeeGuard

In `spigot.yml` of the server:

```yaml
settings:
  bungeecord: true
```

BungeeGuard also wants its token in the plugin's config, the same as `bungeeGuardSecret`.

## Secrets

Make a long one: `openssl rand -hex 32`. The proxy does not start in `velocity` or `bungeeguard` mode
without a secret. The variables `GATE_VELOCITY_SECRET` and `GATE_BUNGEEGUARD_SECRET` keep it out of the
file.
