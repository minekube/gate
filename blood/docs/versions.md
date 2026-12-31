---
title: Other versions
nav_order: 7
---

# Players on other versions

By itself the proxy takes players on Java Edition 1.7.2 to 26.4.1, but a server only lets in the versions
it knows. With this, players get onto servers of other versions:

```yaml
config:
  via:
    enabled: true
```

The proxy then downloads [vialite](https://github.com/minekube/vialite), which is ViaProxy as a native
program, and runs one next to itself for each server. It stands between the proxy and the server and
translates. How well two versions go together is up to it: new blocks look like old ones, and some
things do not work at all.

- Each of these programs takes about 200 MB of memory. `dynamicBackendMemoryMB` and `maxDynamicBackends`
  limit those of servers that the [API](api.md) adds.
- `binaryPath` takes a program of your own, and `offline: true` never downloads.
- It does nothing in [Lite mode](lite.md).
- When one ends, the proxy starts it again.

If your servers have ViaVersion as a plugin, you do not need this.
