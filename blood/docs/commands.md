---
title: Commands
nav_order: 10
---

# Commands

| Command | Permission | |
| --- | --- | --- |
| `/server [NAME]` | `gate.command.server` | Shows the servers, or moves you to one |
| `/glist [all]` | `gate.command.glist` | Counts the players, `all` lists them for each server |
| `/send PLAYER\|all SERVER` | `gate.command.send` | Moves others |

By default everybody may use all three, also `/send`. Better decide who may do what:

```yaml
config:
  requireBuiltinCommandPermissions: true
  permissions:
    default: [gate.command.server]
    players:
      8667ba71-b85a-4004-af54-457a9734eed7: [gate.command.*]
```

- `default` is for players who are not under `players`. An entry there replaces it.
- `deny` takes permissions away, whatever else grants them.
- Names work as well as ids. Use ids, because names change, and in offline mode anybody can take any.

`builtinCommandRefusedMessage` is what a player without the permission reads. `builtinCommands: false`
turns the commands off. Commands of your own need [a proxy of your own](library.md).
