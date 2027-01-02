<p align="center">
  <a href="https://connect.minekube.com/gate/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset=".github/assets/header-dark.svg">
      <img src=".github/assets/header-light.svg" alt="Gate: the lightweight Minecraft proxy. Java and Bedrock players on one network." width="960">
    </picture>
  </a>
</p>

# The extensible Minecraft Proxy

[![GitHub release (latest SemVer)](https://img.shields.io/github/v/release/minekube/gate?sort=semver)](https://github.com/minekube/gate/releases)
[![Doc](https://img.shields.io/badge/go.dev-reference-007d9c?logo=go)](https://pkg.go.dev/go.minekube.com/gate)
[![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/minekube/gate?logo=go)](https://golang.org/doc/devel/release.html)
[![Go Report Card](https://goreportcard.com/badge/go.minekube.com/gate)](https://goreportcard.com/report/go.minekube.com/gate)
[![test](https://github.com/minekube/gate/workflows/ci/badge.svg)](https://github.com/minekube/gate/actions)
[![Discord](https://img.shields.io/discord/633708750032863232?logo=discord)](https://discord.gg/6vMDqWE)

**Gate is an extensible, high performant & paralleled
Minecraft proxy** server with scalability, flexibility,
cross-platform compatibility & excellent server version support -
_written in Go and ready for the cloud!_

<p align="center">
  <a href="https://github.com/minekube/gate/releases/latest"><img src=".github/assets/get-linux.svg" alt="Download Gate for Linux" width="142"></a>
  <a href="https://github.com/minekube/gate/releases/latest"><img src=".github/assets/get-macos.svg" alt="Download Gate for macOS" width="142"></a>
  <a href="https://github.com/minekube/gate/releases/latest"><img src=".github/assets/get-windows.svg" alt="Download Gate for Windows" width="142"></a>
  <a href="https://github.com/minekube/gate/pkgs/container/gate"><img src=".github/assets/get-container.svg" alt="The container of Gate" width="142"></a>
</p>

https://github.com/user-attachments/assets/8eda9d36-1efa-4225-b94b-e9101a5886a7

## [Website & Documentation](https://connect.minekube.com/gate/)

**There is a lot to discover on Gate's website.**
Please refer to the website for the [documentation](https://connect.minekube.com/gate/),
guides and any more information needed!

## Quick Start

Follow our [quick start guide](https://connect.minekube.com/gate/quick-start) on creating a simple Minecraft network!

| Platform    | Installation Command                                               |
| ----------- | ------------------------------------------------------------------ |
| Go          | `go run go.minekube.com/gate@latest`                               |
| Linux/macOS | `curl -fsSL https://gate.minekube.com/install \| bash`             |
| Windows     | `powershell -c "irm https://gate.minekube.com/install.ps1 \| iex"` |

[![Server list](.web/docs/images/server-list.png)](https://connect.minekube.com/gate/)

## Gate in Blood (beta)

Every release also has Gate written in [Blood](https://github.com/anomalyco/blood), which needs a fraction
of the memory and CPU. It takes the same config, but Go plugins do not run in it. It is not ready for
production yet: see [`blood/`](blood/README.md).

## Bedrock Cross-Play Support

Gate has **Bedrock Edition support** built in, so that players of Java Edition (PC) and
Bedrock Edition (Mobile, Console, Windows) play together. It uses
[Geyserite](https://connect.minekube.com/geyserite/), a port of Geyser and Floodgate to Rust:
no Java and **no plugins required**.

Enable managed Bedrock support with one config line:

```yaml
bedrock: true
```

See the [Bedrock Guide](https://connect.minekube.com/gate/bedrock) for setup instructions.

```mermaid
graph LR
    A[Java Players<br/>PC] -->|25565| D(Gate Proxy)
    B[Bedrock Players<br/>Mobile/Console/Win] -->|19132| C(Geyserite)
    C -->|25567| D
    D -->|Java Protocol| E[Backend Server<br/>Paper/Spigot/Vanilla]

    style A fill:#b36b00,stroke:#333,stroke-width:2px
    style B fill:#007a7a,stroke:#222,stroke-width:2px
    style C fill:#1e90ff,stroke:#222,stroke-width:2px
    style D fill:#2e8b57,stroke:#222,stroke-width:2px
    style E fill:#a0526d,stroke:#222,stroke-width:2px
```

## Java Version Compatibility

With [Vivianite](https://connect.minekube.com/vivianite/), players can join servers that
run **another Minecraft version** than their own, without a plugin on the server.
Vivianite is a port of [ViaVersion, ViaBackwards and ViaRewind](https://viaversion.com/)
to Rust: a single native program of about 13 MB.

Switch it on in classic mode:

```yaml
config:
  via:
    enabled: true
```

Gate downloads the newest release, checks its checksum, keeps it for starts without the
internet, and starts it again if it ever ends. That also covers servers that are
registered through Gate's API while it runs. See the
[multi-version guide](https://connect.minekube.com/gate/multi-version) for all options.

## Gate Lite Mode

Gate has a Lite Mode which is a lightweight version of Gate that can expose
multiple Minecraft servers through a single port and IP address and reverse proxy
players to backend servers based on the hostname/subdomain they join with.

See the [Lite Mode](https://connect.minekube.com/gate/lite) guide for more information.

```mermaid
graph LR
    A[Player Alice] -->|Join example.com| C(Gate Lite)
    B[Player Bob] -->|Join my.example.com| C(Gate Lite)
    C -->|10.0.0.1| D[Backend A]
    C -->|10.0.0.2| E[Backend B]
    C -->|10.0.0.3| F[Another Proxy]

    linkStyle 0 stroke:orange
    linkStyle 1 stroke:purple
    linkStyle 2 stroke:purple
    linkStyle 3 stroke:orange
```

## Developers Starter Template

The starter template is designed to help you get started with your own Gate powered project.
Fork it: [minekube/gate-plugin-template](https://github.com/minekube/gate-plugin-template)
