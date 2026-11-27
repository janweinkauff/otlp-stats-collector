# otlp-stats-collector

A lightweight OTLP/HTTP receiver that accepts traces, metrics and logs and exposes
statistics about the incoming signals as Prometheus metrics.

## Endpoints

| Endpoint | Method | Description |
|---|---|---|
| `/v1/traces` | POST | OTLP traces (protobuf) |
| `/v1/metrics` | POST | OTLP metrics (protobuf) |
| `/v1/logs` | POST | OTLP logs (protobuf) |
| `/metrics` | GET | Prometheus metrics |
| `/stats` | GET | Current metric values as JSON |
| `/healthz` | GET | Health check |

The receiver listens on port **4318**.

## Exposed Prometheus metrics

All metrics carry a `signal` label (`traces` | `metrics` | `logs`).

| Metric | Type | Description |
|---|---|---|
| `otlp_stats_collector_requests_total` | Counter | Number of received OTLP HTTP requests |
| `otlp_stats_collector_signal_total` | Counter | Number of received elements (spans / metrics / log records) |
| `otlp_stats_collector_payload_bytes` | Histogram | Request payload size in bytes (64 B – 256 KB) |
| `otlp_stats_collector_message_nesting_depth` | Histogram | Nesting depth of the OTLP message (Resource → Scope → Items → Attributes) |
| `otlp_stats_collector_records_per_request` | Histogram | Elements per request (spans / metrics / log records, buckets 1–1000) |
| `otlp_stats_collector_records_per_request_max` | Gauge | Largest batch (elements per request) seen so far |
| `otlp_stats_collector_message_nesting_depth_max` | Gauge | Deepest OTLP message nesting seen so far |
| `otlp_stats_collector_payload_bytes_max` | Gauge | Largest request payload in bytes seen so far |
| `otlp_stats_collector_request_duration_seconds` | Histogram | Processing time of requests in seconds |
| `otlp_stats_collector_errors_total` | Counter | Rejected requests, labeled by `reason` (`invalid_protobuf`, `read_error`, `method_not_allowed`) |

Rates per second can be derived in PromQL, e.g.:

```promql
rate(otlp_stats_collector_signal_total[1m])
```

## Run locally

```bash
make run
# or
go run .
```

### Flags

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-config` | `OTLP_CONFIG` | _(empty)_ | Path to YAML config with custom metrics |
| `-payload-buckets` | `OTLP_PAYLOAD_BUCKETS` | `64,128,...,262144` | Comma-separated buckets for `payload_bytes` |
| `-depth-buckets` | `OTLP_DEPTH_BUCKETS` | `1,2,...,8` | Comma-separated buckets for `message_nesting_depth` |
| `-records-buckets` | `OTLP_RECORDS_BUCKETS` | `1,5,10,25,50,100,250,500,1000` | Comma-separated buckets for `records_per_request` |
| `-duration-buckets` | `OTLP_DURATION_BUCKETS` | `0.005,0.01,...,10` | Comma-separated buckets for `request_duration_seconds` |

Flags take precedence over environment variables.

Example: `go run . -records-buckets "1,10,100,1000,10000"` or `OTLP_RECORDS_BUCKETS="1,10,100,1000,10000" go run .`

Run tests, lint and build:

```bash
make test
make lint
make all   # lint + test + build
make help  # list all targets
```

Send a test request:

```bash
curl -X POST http://localhost:4318/v1/logs \
  -H "Content-Type: application/x-protobuf" \
  --data-binary @logs.pb
```

Point any OTLP/HTTP exporter (OpenTelemetry SDK, Collector, Alloy, ...) to
`http://localhost:4318`.

## Custom metrics (config)

Custom Prometheus counters can be defined in a YAML config passed via `-config`.
Each rule increments `otlp_stats_collector_<name>{key, value}` by `increment` on every match.
`signal: logs` (default) matches log record attributes, `signal: metrics`
matches the OTLP metric name (`metric_name`) and/or data point attributes:

```yaml
custom_metrics:
  - name: logs_attribute          # logs: otlp_stats_collector_logs_attribute{key="service.type", value="NAMEKj w"}
    signal: logs
    attribute_key: service.type
    attribute_value: NAME         # empty = match any value
    increment: 10                 # default 1
  - name: cpu_spikes              # metrics by name: otlp_stats_collector_cpu_spikes{key="name", value="cpu.usage"}
    signal: metrics
    metric_name: cpu.usage
    increment: 5
  - name: metrics_env_prod        # metrics by data point attribute
    signal: metrics
    attribute_key: env
    attribute_value: prod
```

```bash
./otlp-stats-collector -config config.example.yaml
```

See `config.example.yaml`. The config can be validated against
`config.schema.json` (JSON Schema draft 2020-12), e.g. with `check-jsonschema`
or directly in VS Code via the `yaml-language-server`:

```bash
check-jsonschema --schemafile config.schema.json config.yaml
```

Invalid configs (unknown keys, bad metric names, `signal` other than
logs/metrics, missing match fields, `increment <= 0`) are also rejected at
startup by the service itself.

## Docker

The image is built and pushed to GHCR on every push to `main` and on `v*` tags
(`.github/workflows/docker.yml`):

```bash
docker pull ghcr.io/janweinkauff/otlp-stats-collector:latest
docker build -t otlp-stats-collector:latest .   # local build
```

## Kubernetes

Manifests live in `k8s/` (Deployment with 1 replica, Service, ServiceMonitor
for the Prometheus Operator):

```bash
kubectl apply -f k8s/
```

## License

MIT
