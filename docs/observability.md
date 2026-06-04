# Observability

## Metrics (Prometheus)

The API always exposes Prometheus metrics at `GET /metrics` (unauthenticated;
restrict it at your ingress if needed). Collectors:

- `mcploom_http_requests_total{method,route,status}` — request counts, labeled by
  the matched route template (bounded cardinality).
- `mcploom_http_request_duration_seconds{method,route}` — latency histogram.
- `mcploom_tool_invocations_total{outcome,source}` — tool runs by success/error
  and by `source` (`dashboard` for Run-Tool/Playground, `mcp` for agent calls).
- Standard Go runtime and process collectors.

Scrape example:

```yaml
scrape_configs:
  - job_name: mcploom
    static_configs:
      - targets: ["mcploom-api:8080"]
```

## Tracing (OpenTelemetry, optional)

Set `OTEL_EXPORTER_OTLP_ENDPOINT` (OTLP/HTTP, e.g. `http://otel-collector:4318`)
to enable tracing. The server installs a global tracer provider and wraps every
HTTP request in a span (via `otelgin`). When the variable is unset, tracing is a
no-op with negligible overhead.

Structured request logs (method, path, status, latency) are emitted by default
via `slog`.

## Health & readiness probes

Two unauthenticated endpoints support container orchestrators:

- `GET /livez` — **liveness**: returns `200` if the process is up. No database
  access, so it never fails on a transient DB blip.
- `GET /healthz` — **readiness**: returns `200` only when the database responds,
  otherwise `503`. Use it as a readiness probe / load-balancer health check.

Kubernetes example:

```yaml
livenessProbe:
  httpGet: { path: /livez, port: 8080 }
readinessProbe:
  httpGet: { path: /healthz, port: 8080 }
```
