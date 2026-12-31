---
title: Start
nav_order: 1
---

# gate-blood

A Minecraft proxy. Players connect to it, and it puts them on your servers and moves them between those
without a new login. It is a port of [Gate](https://github.com/minekube/gate) to
[Blood](https://github.com/anomalyco/blood) and reads the same config files.

You can run it as it is, or use it as a [library](library.md) and build your own proxy.

## A network with two servers

1. [Install](install.md) the proxy.
2. Write a `config.yml`:

   ```yaml
   config:
     bind: 0.0.0.0:25565
     servers:
       lobby: localhost:25566
       game: localhost:25567
     try: [lobby]
     forwarding:
       mode: velocity
       velocitySecret: change-me
   ```

3. Tell your servers to trust the proxy, see [Forwarding](forwarding.md). For Paper that is
   `online-mode=false` in `server.properties` and the same secret in `config/paper-global.yml`.
4. Start the servers and then the proxy: `./gate`.
5. Join `localhost` with Minecraft. `/server game` takes you to the other server.

## Which players can join

| Edition | |
| --- | --- |
| Java 1.7.2 to 26.4.1 | Yes. Your servers have to know the version too, or you turn on [version translation](versions.md) |
| Bedrock | Yes, with [`bedrock: true`](bedrock.md) |
| Forge, NeoForge, Fabric | Yes, see [Modded servers](modded.md) |

## How finished it is

Blood is pre-alpha, and so is what this proxy does with it. The
[README](https://github.com/simplecloudapp/gate-blood#state) lists what was tried and what was not. Read
its note about security before you put real players on it.
