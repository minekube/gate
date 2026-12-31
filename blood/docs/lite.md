---
title: Lite mode
nav_order: 5
---

# Lite mode

In Lite mode the proxy looks at the host name a player typed, picks a server for it and then only passes
bytes on. The server does the login itself and stays in online mode. That way many independent servers,
or other proxies, share one address and port.

Players cannot move between servers in this mode, there are no proxy commands, and `forwarding` does
nothing.

```yaml
config:
  lite:
    enabled: true
    routes:
      - host: survival.example.com
        backend: 10.0.0.5:25565
      - host: '*.example.com'
        backend: ['$1.servers.svc:25565', 10.0.0.9:25565]
      - host: '*'
        backend: 10.0.0.10:25565
```

The first route that fits is taken. `*` stands for any text and `?` for one character. `$1`, `$2` and so
on are what they stood for.

## Settings of a route

| Setting | |
| --- | --- |
| `host` | One host name, or a list |
| `backend` | One address, or a list |
| `strategy` | Which of several servers to try first: `sequential`, `random`, `round-robin`, `least-connections`, `lowest-latency` |
| `cachePingTTL` | How long the answer for the server list is reused. `-1` asks each time |
| `fallback` | What the server list shows while no server answers: `motd`, `version`, `players`, `favicon` |
| `noBackendMessage` | What a player reads while no server answers |
| `modifyVirtualHost` | Tells the server its own host name in place of the one the player typed |
| `proxyProtocol` | Tells the server the player's address with a PROXY header |
| `tcpShieldRealIP` | The same for the TCPShield plugin |

`noRouteMessage` next to `routes` is for players whose host name fits no route.

The server sees all players come from the proxy's address, unless you turn on `proxyProtocol` on both
sides. In Paper that is `proxies.proxy-protocol` in `config/paper-global.yml`.

Changes to all of this take effect [without a restart](config.md#changes-while-it-runs).
