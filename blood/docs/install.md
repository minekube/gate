---
title: Install
nav_order: 2
---

# Install

## Download

Each [release](https://github.com/simplecloudapp/gate-blood/releases) has one program without
dependencies for each system:

| File | System |
| --- | --- |
| `gate_linux_amd64` | Linux with glibc 2.35 or newer, such as Debian 12 and Ubuntu 22.04 |
| `gate_linux_arm64` | The same on ARM |
| `gate_darwin_arm64` | macOS on Apple silicon |

```sh
curl -fLo gate https://github.com/simplecloudapp/gate-blood/releases/latest/download/gate_linux_amd64
chmod +x gate
./gate config --type simple --write
./gate
```

`checksums.txt` of the release has the SHA-256 sums. There is no program for Windows, but the Linux one
runs in WSL.

## Docker

```sh
docker run -p 25565:25565 -v ./config.yml:/config.yml ghcr.io/simplecloudapp/gate-blood
```

The images are for x86-64 and ARM. `latest` is the newest release, `0.1.0` a certain one. The images
ending in `-jre` also contain Java, which only [Geyser's own jar](bedrock.md) needs.

With Compose:

```yaml
services:
  gate:
    image: ghcr.io/simplecloudapp/gate-blood
    restart: unless-stopped
    ports: ["25565:25565"]
    volumes:
      - ./config.yml:/config.yml
      - cache:/var/cache/gate
    environment:
      GATE_VELOCITY_SECRET: change-me
volumes:
  cache:
```

The cache keeps the programs that the proxy downloads for Bedrock players and for version translation.
In a container `localhost` is the container itself, so name your servers by their service, as in
`lobby: lobby:25565`.

## systemd

Put the program into `/opt/gate` with its config, and this into `/etc/systemd/system/gate.service`:

```ini
[Unit]
Description=Gate proxy
After=network-online.target
Wants=network-online.target

[Service]
User=gate
WorkingDirectory=/opt/gate
ExecStart=/opt/gate/gate
Restart=on-failure
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
```

Each player takes two file descriptors, which is why the limit is raised.

## Kubernetes

```yaml
apiVersion: v1
kind: ConfigMap
metadata: {name: gate}
data:
  config.yml: |
    config:
      servers: {lobby: lobby:25565}
      try: [lobby]
      forwarding: {mode: velocity}
    healthService: {enabled: true, bind: 0.0.0.0:9090}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: gate}
spec:
  selector: {matchLabels: {app: gate}}
  template:
    metadata: {labels: {app: gate}}
    spec:
      containers:
        - name: gate
          image: ghcr.io/simplecloudapp/gate-blood
          args: [/etc/gate/config.yml]
          env:
            - name: GATE_VELOCITY_SECRET
              valueFrom: {secretKeyRef: {name: gate, key: velocity}}
          ports: [{containerPort: 25565}]
          readinessProbe: {grpc: {port: 9090}}
          volumeMounts: [{name: config, mountPath: /etc/gate}]
      volumes: [{name: config, configMap: {name: gate}}]
---
apiVersion: v1
kind: Service
metadata: {name: gate}
spec:
  type: LoadBalancer
  selector: {app: gate}
  ports: [{port: 25565}]
```

When a pod stops, its players get the shutdown message. A load balancer hides who connects. If it can
send a PROXY header, turn on [`proxyProtocol`](security.md#behind-another-proxy).

## Build it yourself

You need Blood 0.0.28 and Clang 19 or newer.

```sh
git clone https://github.com/simplecloudapp/gate-blood && cd gate-blood
blood build gate.main -o gate
```

That program needs a CPU with AVX2. With `BLOOD_CPU=generic` before `blood build` it runs on any, as the
downloads do.
