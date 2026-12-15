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
| `/stats` | GET | Current metric values and runtime config (monitored attributes, buckets) as JSON |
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
| `otlp_stats_collector_attributes_per_item` | Histogram | Attributes per item, label `item` (`resource` \| `span` \| `metric` \| `log_record`; for `metric` one observation per data point, buckets 1–128) |
| `otlp_stats_collector_attributes` | Counter | Monitored attribute occurrences, labels `signal`, `attribute_key`, `attribute_value` (only keys from `-monitor-attributes`) |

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
| `-payload-buckets` | `OTLP_PAYLOAD_BUCKETS` | `64,128,...,262144` | Comma-separated buckets for `payload_bytes` |
| `-depth-buckets` | `OTLP_DEPTH_BUCKETS` | `1,2,...,8` | Comma-separated buckets for `message_nesting_depth` |
| `-records-buckets` | `OTLP_RECORDS_BUCKETS` | `1,5,10,25,50,100,250,500,1000` | Comma-separated buckets for `records_per_request` |
| `-duration-buckets` | `OTLP_DURATION_BUCKETS` | `0.005,0.01,...,10` | Comma-separated buckets for `request_duration_seconds` |
| `-attributes-buckets` | `OTLP_ATTRIBUTES_BUCKETS` | `1,2,4,...,128` | Comma-separated buckets for `attributes_per_item` |
| `-monitor-attributes` | `OTLP_MONITOR_ATTRIBUTES` | _(empty = off)_ | Comma-separated attribute keys tracked in `otlp_stats_collector_attributes` |

Example: `-monitor-attributes "service.type,env,http.method"` tracks
`otlp_stats_collector_attributes{signal="logs",attribute_key="service.type",attribute_value="web"}` etc.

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
