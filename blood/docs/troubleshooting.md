---
title: Troubleshooting
nav_order: 15
---

# Troubleshooting

Start the proxy with `--debug` to see more.

| What you see | Why |
| --- | --- |
| `The server took too long to answer` | The server is slow or does not answer. Check its address, and raise `connectionTimeout` if it only is slow |
| `If you wish to use IP forwarding, please enable it in your BungeeCord config as well!` | The server expects `legacy` forwarding, and the proxy does something else |
| `Unable to verify player details` | The Velocity secrets differ, or something other than the proxy connected |
| `This server requires you to connect with Velocity` | The server expects `velocity` forwarding |
| A server kicks everybody with something about online mode | It still has `online-mode=true` |
| All players have wrong skins or lost their items | Their ids changed, because `forwarding.mode` is `none` or `online-mode` differs in `paper-global.yml` |
| `You are logging in too fast` | The quota for logins, see [Limits](security.md#limits) |
| Players on some versions cannot join | The server does not know them, see [Other versions](versions.md) |
| `cannot accept players` in the log | Mostly too many open files. Raise the limit: `ulimit -n 65536`, or `LimitNOFILE` with systemd |
| `Illegal instruction` at the start | A program built for AVX2 on an old CPU. Use a download, or build with `BLOOD_CPU=generic` |
| `GLIBC_2.35 not found` | The system is too old for the download. Use the Docker image |

If that does not help, open [an issue](https://github.com/simplecloudapp/gate-blood/issues) with your
config, without secrets, and the log.
