---
title: Security
nav_order: 11
---

# Security

- Keep `onlineMode: true`. Without it anybody can take any name.
- Let nobody but the proxy reach your servers, and use [`velocity` forwarding](forwarding.md).
- Keep the [API](api.md), and a [Connect network of your own](connect.md), away from the internet.
- Decide [who may use `/send`](commands.md).

Login encryption and TLS use AWS-LC through thin wrappers that nobody audited, and some hashes and
signatures come from Blood's standard library, which calls itself unaudited, too.

## Limits

The proxy already limits what one address or one player can do:

| Setting | Default | |
| --- | --- | --- |
| `quota.connections` | 5 a second, 10 at once | New connections from a /24 network, or /64 with IPv6 |
| `quota.logins` | 0.4 a second, 3 at once | The same for logins |
| `packetLimiter` | 500 packets a second | What one connection may send |
| `readTimeout` | 30s | Closes a connection that sends no whole packet for so long |
| `writeTimeout` | 10s | Closes a connection that stops reading |

If many of your players share an address, as at a school or behind a carrier, raise the quotas.

Large attacks fill your line before the proxy sees them. Against those only a protection service in front
helps, such as TCPShield, Cloudflare Spectrum or the one of your host.

## Behind another proxy

A load balancer or protection service hides the players' addresses, so all of them would share one quota.
Most can send a PROXY header:

```yaml
config:
  proxyProtocol: true
  proxyProtocolTrustedProxies: [203.0.113.0/24]
```

The list has the addresses the header is believed from. Without it those are the private networks. Once
this is on, nobody can connect without a header from there.

`config.lite.routes` can send such headers to your servers, see [Lite mode](lite.md).

## Names

`offlineModeUsernameBlacklist` keeps names for players with a checked account, for proxies that also let in
others.

## Report a problem

Please use [a private report on GitHub](https://github.com/simplecloudapp/gate-blood/security/advisories/new)
for anything that lets somebody crash the proxy or join as somebody else.
