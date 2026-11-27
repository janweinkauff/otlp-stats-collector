// Command loadgen sends a random mix of OTLP logs, metrics and traces
// (protobuf over HTTP) to an otlp-stats-collector endpoint.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"time"

	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

func str(s string) *commonpb.AnyValue {
	return &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: s}}
}

func kv(k, v string) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: k, Value: str(v)}
}

func genLogs() []byte {
	types := []string{"AUDIT", "INFO", "ERROR"}
	n := 1 + rand.Intn(50) // 1..50 log records -> variable payload size
	records := make([]*logspb.LogRecord, 0, n)
	for range n {
		records = append(records, &logspb.LogRecord{
			Body:       str(fmt.Sprintf("log message %d %s", rand.Intn(1000), randString(100+rand.Intn(2000)))),
			Attributes: []*commonpb.KeyValue{kv("service.log.type", types[rand.Intn(len(types))])},
		})
	}
	req := &collectorlogs.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			ScopeLogs: []*logspb.ScopeLogs{{LogRecords: records}},
		}},
	}
	b, _ := proto.Marshal(req)
	return b
}

func randString(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte('a' + rand.Intn(26))
	}
	return string(b)
}

func genMetrics() []byte {
	req := &collectormetrics.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{{
					Name: "cpu.usage",
					Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{
						DataPoints: []*metricspb.NumberDataPoint{{
							Attributes: []*commonpb.KeyValue{kv("env", "prod")},
							Value:      &metricspb.NumberDataPoint_AsDouble{AsDouble: rand.Float64() * 100},
						}},
					}},
				}},
			}},
		}},
	}
	b, _ := proto.Marshal(req)
	return b
}

func genTraces() []byte {
	req := &collectortrace.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{{
			ScopeSpans: []*tracepb.ScopeSpans{{
				Spans: genSpans(1 + rand.Intn(20)),
			}},
		}},
	}
	b, _ := proto.Marshal(req)
	return b
}

func genSpans(n int) []*tracepb.Span {
	spans := make([]*tracepb.Span, 0, n)
	for range n {
		spans = append(spans, &tracepb.Span{
			Name:       fmt.Sprintf("span-%d", rand.Intn(100)),
			TraceId:    []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
			SpanId:     []byte{1, 2, 3, 4, 5, 6, 7, 8},
			Attributes: []*commonpb.KeyValue{kv("http.method", "GET"), kv("payload", randString(50+rand.Intn(500)))},
		})
	}
	return spans
}

func main() {
	endpoint := flag.String("endpoint", "http://localhost:4318", "OTLP/HTTP base URL")
	count := flag.Int("count", 0, "number of requests (0 = infinite)")
	interval := flag.Duration("interval", 200*time.Millisecond, "delay between requests")
	flag.Parse()

	client := &http.Client{Timeout: 5 * time.Second}
	gens := map[string]struct {
		path string
		gen  func() []byte
	}{
		"logs":    {"/v1/logs", genLogs},
		"metrics": {"/v1/metrics", genMetrics},
		"traces":  {"/v1/traces", genTraces},
	}
	signals := []string{"logs", "metrics", "traces"}

	slog.Info("loadgen started", "endpoint", *endpoint, "interval", *interval)
	for i := 0; *count == 0 || i < *count; i++ {
		s := signals[rand.Intn(len(signals))]
		g := gens[s]
		resp, err := client.Post(*endpoint+g.path, "application/x-protobuf", bytes.NewReader(g.gen()))
		if err != nil {
			slog.Error("request failed", "signal", s, "error", err)
		} else {
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				slog.Warn("unexpected status", "signal", s, "status", resp.StatusCode)
			}
		}
		time.Sleep(*interval)
	}
	slog.Info("loadgen done", "requests", *count)
}
