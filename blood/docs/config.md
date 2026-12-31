---
title: Config
nav_order: 3
---

# Config

[`config.yml`](https://github.com/simplecloudapp/gate-blood/blob/main/config.yml) explains every setting
and shows its default. You only have to write what you want to change.

Without an argument the proxy looks for `config.json`, `config.yaml` or `config.yml` in the current
folder, and without a file it runs on the defaults. A file to start from:

```sh
./gate config --type simple --write
```

| Type | What is in it |
| --- | --- |
| `minimal` | Only what is needed |
| `simple` | A few servers |
| `full` | Every setting |
| `lite` | [Lite mode](lite.md) |
| `bedrock` | [Bedrock players](bedrock.md) |

## Options

| Option | Variable | |
| --- | --- | --- |
| `-c`, `--config FILE` | `GATE_CONFIG` | The config file |
| `-d`, `--debug` | `GATE_DEBUG` | Logs everything |
| `-v`, `--verbosity N` | `GATE_VERBOSITY` | Logs more, the higher it is |
| `--no-auto-reload` | `GATE_NO_AUTO_RELOAD` | Ignores changes to the file |
| `--init-config` | `GATE_INIT_CONFIG` | Writes a config when there is none |
| | `GATE_VELOCITY_SECRET`, `GATE_BUNGEEGUARD_SECRET` | The secret, in place of the one in the file |

## Changes while it runs

The proxy looks at the file and says in its log what it does with a change:

- `config reloaded`: the routes and messages of [Lite mode](lite.md) are in use from now on. Players stay
  connected.
- `config reload rejected`: the log says why, and the old settings stay. Everything outside of Lite
  needs a restart.

Servers can come and go without a restart through the [API](api.md).

## Where players go

`try` lists the servers for new players, and the first one that answers wins. A player whose server goes
away gets to the next one in the list, unless `failoverOnUnexpectedServerDisconnect` is `false`.

`forcedHosts` gives a host name a list of its own:

```yaml
config:
  forcedHosts:
    creative.example.com: [creative, lobby]
```

## Texts

Messages may have `§` colors, as in `§cSorry`, or be a JSON text component. A `favicon` is the path of a
PNG or JPEG file, or a data URL. Files above 64x64 pixels are made smaller.
