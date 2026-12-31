---
title: Connect
nav_order: 9
---

# Connect

[Connect](https://connect.minekube.com/) is a network that brings players to a proxy without an open port
or a public address. The proxy registers itself there and opens a tunnel for each player.

```yaml
connect:
  enabled: true
  name: my-endpoint
```

At the first start the proxy makes a token and keeps it in `connect.json`. It belongs to the name, so keep
the file and keep it secret. `CONNECT_TOKEN` goes before it.

## A network of your own

`connect.service` runs a small one in this proxy. Other proxies name it in `watchServiceAddr`, and each
becomes a server of this one, called like its endpoint.

```yaml
connect:
  enabled: true
  service:
    enabled: true
    addr: 10.0.0.1:8443
    publicTunnelServiceAddr: ws://10.0.0.1:8443/tunnel
```

It asks for no token and has no TLS: **whoever reaches the port can register a server and get your
players.** Let only your own proxies reach it.
