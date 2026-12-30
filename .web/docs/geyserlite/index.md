---
title: "GeyserLite is retired - Geyserite takes its place"
description: "GeyserLite was the runtime for Bedrock players in Gate. It is retired, and Geyserite takes its place. What changes for your Gate."
---

# GeyserLite

::: warning GeyserLite is retired
GeyserLite gets no new features and no fixes anymore. [Geyserite](https://connect.minekube.com/geyserite/)
takes its place. The releases of GeyserLite stay online, so a Gate that runs it today keeps working.
:::

GeyserLite is Minekube's build of [GeyserMC's Geyser](https://geysermc.org/) as a native program.
Geyserite is the same Geyser, ported to Rust. It needs a fraction of the memory, and also runs
on Alpine Linux and macOS.

## What changes for you

| Your config | What to do |
| --- | --- |
| `bedrock: true`, or no `engine` | Update to Gate 0.87.0 or newer. It takes Geyserite by itself |
| `engine: geyserlite` | Change it to `engine: geyserite`, or remove the line |
| `managed.binaryPath`, `version` or another option that says which GeyserLite to run | Remove it. Gate keeps GeyserLite as long as it is there |

```yaml
bedrock:
  enabled: true
  managed:
    enabled: true
    engine: geyserite
```

`configOverrides` and the Floodgate key work the same. Bedrock players are disconnected once when you
restart Gate, and can join again. The [Bedrock guide](/guide/bedrock#the-geyserite-engine) has all options.

With `engine: auto`, which is the default, Gate can still choose GeyserLite if that supports a newer
Bedrock than Geyserite at the time. Set `engine: geyserite` if you never want that.

## GeyserLite without Gate

The program, the container and the Go and Rust libraries have a guide of their own:
[Switch from geyserlite](https://connect.minekube.com/geyserite/from-geyserlite).

## Links

- [Bedrock support guide](/guide/bedrock)
- [Geyserite docs](https://connect.minekube.com/geyserite/)
- [GeyserLite repository](https://github.com/minekube/geyserlite)
