---
title: Metrics and traces
nav_order: 13
---

# Metrics and traces

The proxy can send both to an [OpenTelemetry](https://opentelemetry.io/) collector. Nothing is sent or
kept until one of the first two variables is `true`:

| Variable | |
| --- | --- |
| `OTEL_METRICS_ENABLED`, `OTEL_TRACES_ENABLED` | What to send |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | The collector, by default `localhost:4317` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` (default) or `http/protobuf` |
| `OTEL_EXPORTER_OTLP_INSECURE` | `true` for a collector without TLS |
| `OTEL_EXPORTER_OTLP_HEADERS` | `name=value,name=value` |
| `OTEL_EXPORTER_OTLP_METRICS_PERIOD` | Time between metrics, by default `30s` |
| `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, `OTEL_RESOURCE_ATTRIBUTES` | How the proxy calls itself |

The exporter variables also exist for one signal, as in `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`.

To look at it on your own machine:

```sh
docker run -p 3000:3000 -p 4317:4317 grafana/otel-lgtm
OTEL_METRICS_ENABLED=true OTEL_TRACES_ENABLED=true OTEL_EXPORTER_OTLP_INSECURE=true ./gate
```

Grafana is then on `localhost:3000`. The metrics have Gate's names, so its dashboards work. They tell how
many players and servers there are, how far connections get and why they fail, how the API is used, and what
memory and CPU time the proxy takes. They never tell who a player is. Traces contain names and addresses.
