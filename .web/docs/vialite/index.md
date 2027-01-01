---
title: "ViaLite is retired - Vivianite takes its place"
description: "ViaLite translated between Minecraft versions for Gate. It is retired, and Vivianite takes its place. What changes for your Gate."
---

# ViaLite

::: warning ViaLite is retired
ViaLite gets no new features and no fixes anymore. [Vivianite](https://connect.minekube.com/vivianite/)
takes its place. The releases of ViaLite stay online, so a Gate that runs it today keeps working.
:::

ViaLite is Minekube's build of [ViaProxy](https://github.com/ViaVersion/ViaProxy) as a native
program. Vivianite has the same ViaVersion, ViaBackwards and ViaRewind, ported to Rust. It needs a
fraction of the memory: 1.4 MiB instead of 182 MiB while nobody plays, and about 10 MiB instead of
237 MiB with one player. It also runs on Alpine Linux and macOS.

## What changes for you

| Your config | What to do |
| --- | --- |
| `via: {enabled: true}`, or also `mode: subprocess` | Update Gate. It takes Vivianite by itself |
| A pinned `version`, `binaryPath`, `libraryPath`, `mirror`, `offline` or `mode: embedded` | Remove it. Gate keeps ViaLite as long as it is there and no `engine` is set |
| `dynamicBackendMemoryMB` | Keep it, or remove it. It limits Vivianite on Linux |
| A server older than 1.8 | Set `engine: vialite`. Vivianite can't translate to it |

```yaml
config:
  via:
    enabled: true
    engine: vivianite
```

Forwarding, servers and everything else stay as they are. The
[multi-version guide](/guide/multi-version) has all options.

## Keep ViaLite

```yaml
config:
  via:
    enabled: true
    engine: vialite
```

It runs on Linux with glibc and on Windows, and not in the build of Gate for Alpine Linux. The first
two options are only for ViaLite, and the third works differently for it:

| Option | What it does | Default |
| --- | --- | --- |
| `mode` | `subprocess`, or `embedded` to load it into Gate as a shared library, which only translates to servers of the config | `subprocess` |
| `libraryPath` | The shared library for `embedded` | `""` |
| `dynamicBackendMemoryMB` | Limits the memory of the process that each server registered through the API gets. At least `16`, `0` means ViaLite's own default | `0` |

Such a process needs about 204 MB while nobody plays, and 148 MB with a limit of 128.
`maxDynamicBackends` limits how many there are.

## Links

- [Multi-version support](/guide/multi-version)
- [Switch from ViaLite](https://connect.minekube.com/vivianite/from-vialite), also without Gate
- [Vivianite docs](https://connect.minekube.com/vivianite/)
- [ViaLite repository](https://github.com/minekube/vialite)
