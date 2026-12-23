---
title: "Gate Troubleshooting & Diagnostics"
description: "Diagnose a hung or stalled Gate proxy: how to capture a goroutine dump that actually prints stacks, why kill -QUIT only shuts the proxy down, what to send to support, and how to relay the console to a Discord webhook."
---

# Troubleshooting & Diagnostics

This page collects the operator-facing diagnostics for a Gate proxy that is
running but not behaving - a join that never completes, a connection that stops
moving. Start with the console output; if the proxy looks stuck, a goroutine dump
shows exactly where every goroutine is waiting.

## Getting a goroutine dump from a hung Gate

Gate is a Go program, so a running Gate can print the stack of every goroutine it
has. The signal people reach for is `SIGQUIT`, because that is what a Go runtime
dumps on by default - **it does not work on Gate**: SIGHUP, SIGINT, SIGTERM and
SIGQUIT are all registered as termination signals, so Gate handles `SIGQUIT`
itself and `os/signal` never lets the Go runtime see it. `kill -QUIT` therefore
shuts the proxy down gracefully and prints **no stacks at all**.

The signal that still produces a dump is `SIGABRT`:

```sh
pgrep -f gate_0.74      # find the Gate process id, e.g. 1194
kill -ABRT <pid>        # print every goroutine stack, then end the run
```

What to expect:

- First line `SIGABRT: abort`, then a `PC=0x… m=0 sigcode=0` line.
- One `goroutine <n> [<state>]` block per goroutine, each with a full stack -
  roughly 30 kB of output (26 goroutines in our measurement of a freshly started
  0.74.x `linux/amd64` build).
- No environment variable is needed. `GOTRACEBACK=all` adds nothing here, and
  `kill -SEGV` behaves the same as `SIGABRT`.
- Only goroutines are dumped, so run it while the problem is happening.

::: warning `kill -ABRT` ends the Gate run
Capturing the dump *is* killing the process: players are disconnected, the exit
status is 2, and no graceful shutdown (and no shutdown reason) follows. Capture
the console **before** you send the signal - `docker logs -f <container>` or
`kubectl logs -f <pod>` (see [Docker](/guide/install/docker) and
[Kubernetes](/guide/install/kubernetes)) - because the dump is ~30 kB and a
container restart can push it out of a short log buffer. Then send the whole
output: support needs the stacks, not an excerpt.
:::

There is no debug endpoint or debugger below this: Gate does not serve
`net/http/pprof`, and release binaries are stripped (no DWARF, no ELF function
symbols), so a debugger attached with `gdb -p` cannot even list goroutines.

### Signals at a glance

| Signal | What Gate does |
| --- | --- |
| `SIGHUP`, `SIGINT`, `SIGTERM`, `SIGQUIT` | Graceful shutdown: logs `Received os signal {"signal": "quit"}`, disconnects players, exits 0. **No goroutine dump** - even for `SIGQUIT`. |
| `SIGABRT` | Dumps every goroutine stack, then exits 2. |
| `SIGSEGV` | Same dump as `SIGABRT`, then exits 2. |

A shutdown that *looks* like a dump in a pasted log - `Received os signal`
followed by `disconnecting all players` - is the graceful path, not a dump. If
you asked for a goroutine dump and see those lines, no stacks were produced, and
`kill -ABRT` is what you want instead. Newer Gate releases say so on the shutdown
line itself, next to the signal (source file and line vary by release):

```text
INFO Received os signal {"signal": "quit", "hint": "SIGQUIT is a graceful shutdown and prints no goroutine dump; for a goroutine dump use kill -ABRT <pid> (it ends the Gate run, so capture the console first)"}
```

## Memory-pressure heap profile captures

Because there is no `net/http/pprof` endpoint and an OOM-killed process cannot
be attached to, Gate captures heap diagnostics itself. A background watcher
samples the Go heap and, when the live heap crosses a threshold, writes a heap
profile, a goroutine profile and a small MemStats summary to disk. It runs by
default (the defaults are the usable values); set these environment variables
to tune or disable it:

| Environment variable | Default | Meaning |
| --- | --- | --- |
| `GATE_MEMPROFILE_DIR` | `os.TempDir()` (`/tmp`) | parent directory for capture directories |
| `GATE_MEMPROFILE_HEAP_BYTES` | `536870912` (512 MiB) | dump once runtime `MemStats.HeapAlloc` is at or above this |
| `GATE_MEMPROFILE_INTERVAL` | `30s` | how often the heap is sampled |
| `GATE_MEMPROFILE_MIN_INTERVAL` | `10m` | minimum time between two captures |
| `GATE_MEMPROFILE_MAX_DUMPS` | `4` | captures kept in the directory (older ones are pruned, best effort) |

Capture is disabled when `GATE_MEMPROFILE_HEAP_BYTES=0`, `GATE_MEMPROFILE_DIR`
is empty, or `GATE_MEMPROFILE_MAX_DUMPS=0`. At startup an enabled watcher logs
`watching Go heap for memory pressure profiles` with the directory, threshold,
interval and `maxDumps`; each capture logs `captured memory pressure profiles`
with `dir`, `heapAllocBytes`, `heapObjects`, `heapSysBytes`, `goroutines` and
`numGC` (a failure logs `failed to capture memory pressure profiles` with
`dir`, `heapAllocBytes`, `heapObjects`).

Each capture directory is `$GATE_MEMPROFILE_DIR/gate-memprofile-<unix>` and
contains:

| File | Content |
| --- | --- |
| `heap.pprof` | `pprof.Lookup("heap")` dump, read with `go tool pprof -top heap.pprof` |
| `goroutine.pprof` | `pprof.Lookup("goroutine")` dump (all goroutine stacks) |
| `memstats.txt` | `timestamp`, `heapAllocBytes`, `heapObjects`, `heapSysBytes`, `stackInuseBytes`, `goroutines`, `numGC` |

### `/tmp` captures are lost on restart, replacement and OOM

The default directory is `os.TempDir()` — `/tmp` in the container or on the
VM's node-local filesystem. That filesystem is **ephemeral**:

- a process restart, a container recreate, or a host/VM/machine replacement
  (including any rolling deploy that creates a new instance) discards it;
- an OOM kill followed by a restart discards it — the capture is gone at the
  exact moment the evidence matters most;
- a Kubernetes pod eviction or node drain discards it because `/tmp` is not on
  a volume.

A capture therefore survives only while **that** Gate process/instance is
still alive. Before restarting, rolling, resizing or replacing the instance
that wrote a capture, export the directory from the live instance, for example:

```sh
# Kubernetes: copy the capture directory out before the pod is replaced
kubectl cp <pod>:/tmp/gate-memprofile-<unix> ./gate-memprofile-<unix>

# Docker
docker cp <container>:/tmp/gate-memprofile-<unix> ./gate-memprofile-<unix>

# Fly Machines (authenticated by your Fly token)
flyctl sftp get -a <app> --machine <machine-id> --recursive \
  /tmp/gate-memprofile-<unix> ./gate-memprofile-<unix>
```

To keep captures on the instance across an in-place process restart, or to
make them survive a replacement, point `GATE_MEMPROFILE_DIR` at a directory on
a persistent volume (for example a mounted Kubernetes PVC or a Fly volume) and
make sure the same volume is mounted at the same path on the replacement
instance. Gate itself never uploads or forwards captures; choosing a durable
store (volume or an external copy step before shutdown/replacement) and
exporting captures from it is the operator's responsibility.

If you alert on heap growth, alert on a metric that is scraped before the OOM
(Go's `go_memstats_heap_alloc_bytes` for the Gate process) at or below the
capture threshold, so the alert gives you time to export while the instance is
still alive.

## Forwarding the console to Discord

Gate has no webhook output of its own, so the console only reaches Discord if something relays it:

```sh
./gate 2>&1 | python3 discord-log-forward.py https://discord.com/api/webhooks/<id>/<token>
```

`discord-log-forward.py` ships with these docs at `/examples/discord-log-forward.py` (source:
`.web/docs/public/examples/` in the repository). It exists because a naive `curl` per line is rejected
within seconds: Discord allows **5 webhook requests per 2 seconds** per webhook and **2000 characters**
per message. So it:

- batches lines into code-blocked messages and spaces requests just under that limit;
- retries a `429` using the `retry_after` the response carries, and retries once on a 5xx;
- sends `allowed_mentions: {parse: []}`, so an `@everyone` inside a kicked player's name stays text;
- drops the oldest buffered lines, marked with `[N earlier lines dropped]`, instead of growing without
  bound while the webhook is unreachable, and never exits Gate's pipeline on a failed post;
- forwards only lines containing `DISCORD_LOG_LEVEL` when that is set, for example `ERROR`.

Two things it is not: Discord is not a log store - history is bounded and search is poor, so keep the file
or the platform stream as well - and it is not low latency, because messages arrive in bursts.

Run it under the same supervisor as Gate, not on your workstation, or it dies with your shell:

```sh
# systemd, alongside the gate service
ExecStart=/bin/sh -c 'exec /opt/gate/gate 2>&1 | python3 /opt/gate/discord-log-forward.py "$DISCORD_WEBHOOK_URL"'
```
