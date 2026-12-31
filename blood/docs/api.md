---
title: API
nav_order: 12
---

# API

Programs can see and change what the proxy does while it runs.

```yaml
api:
  enabled: true
  bind: localhost:8080
```

**It asks for no password.** Whoever reaches the port can move and kick players and read the config, so
keep it on this machine or in a private network.

Any program that can send JSON works:

```sh
curl localhost:8080/minekube.gate.v1.GateService/RegisterServer \
  -H 'content-type: application/json' -d '{"name": "game-2", "address": "10.0.0.7:25565"}'
```

| Method | |
| --- | --- |
| `ListPlayers`, `GetPlayer` | Who is online, and where |
| `ConnectPlayer`, `DisconnectPlayer` | Moves or kicks a player |
| `ListServers`, `RegisterServer`, `UnregisterServer` | The servers. Players on one that is removed stay there |
| `StoreCookie`, `RequestCookie` | Cookies on clients from 1.20.5 on |
| `GetStatus` | Version, mode, and how many players and servers there are |
| `GetConfig`, `ValidateConfig`, `ApplyConfig` | The config. Only Lite's routes and messages change without a restart |

[`gate_service.proto`](https://github.com/simplecloudapp/gate-blood/blob/main/pkg/api/gate_service.proto)
has the messages. The port also takes gRPC, gRPC-Web and Connect, so you can generate a client for your
language with [Buf](https://buf.build/) or `protoc`. Clients made for Gate work unchanged.

## Health check

```yaml
healthService:
  enabled: true
  bind: 0.0.0.0:9090
```

This is `grpc.health.v1.Health`, which [Kubernetes](install.md#kubernetes) and `grpc-health-probe` ask.

## Query

`config.query` answers the old query protocol on UDP, which some server lists use.
