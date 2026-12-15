// Command otlp-stats-collector is a lightweight OTLP/HTTP receiver that
// accepts traces, metrics and logs and exposes statistics about the
// incoming signals as Prometheus metrics and a JSON stats endpoint.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"otlp-stats-collector/internal/otlp"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

const addr = ":4318"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	payloadBucketsFlag := flag.String("payload-buckets", "", "comma-separated buckets for payload_bytes histogram (default "+otlp.FormatBuckets(otlp.DefaultPayloadBuckets)+")")
	depthBucketsFlag := flag.String("depth-buckets", "", "comma-separated buckets for message_nesting_depth histogram (default "+otlp.FormatBuckets(otlp.DefaultDepthBuckets)+")")
	recordsBucketsFlag := flag.String("records-buckets", "", "comma-separated buckets for records_per_request histogram (default "+otlp.FormatBuckets(otlp.DefaultRecordsBuckets)+")")
	durationBucketsFlag := flag.String("duration-buckets", "", "comma-separated buckets for request_duration_seconds histogram (default "+otlp.FormatBuckets(otlp.DefaultDurationBuckets)+")")
	attributesBucketsFlag := flag.String("attributes-buckets", "", "comma-separated buckets for attributes_per_item histogram (default "+otlp.FormatBuckets(otlp.DefaultAttributesBuckets)+")")
	monitorAttrsFlag := flag.String("monitor-attributes", "", "comma-separated attribute keys tracked in otlp_stats_collector_attributes (default: none)")
	flag.Parse()
	// Flags take precedence over environment variables.
	payloadBucketsFlag = new(flagOrEnv(*payloadBucketsFlag, "OTLP_PAYLOAD_BUCKETS", "PAYLOAD_BUCKETS"))
	depthBucketsFlag = new(flagOrEnv(*depthBucketsFlag, "OTLP_DEPTH_BUCKETS", "DEPTH_BUCKETS"))
	recordsBucketsFlag = new(flagOrEnv(*recordsBucketsFlag, "OTLP_RECORDS_BUCKETS", "RECORDS_BUCKETS"))
	durationBucketsFlag = new(flagOrEnv(*durationBucketsFlag, "OTLP_DURATION_BUCKETS", "DURATION_BUCKETS"))
	attributesBucketsFlag = new(flagOrEnv(*attributesBucketsFlag, "OTLP_ATTRIBUTES_BUCKETS", "ATTRIBUTES_BUCKETS"))
	monitorAttrsFlag = new(flagOrEnv(*monitorAttrsFlag, "OTLP_MONITOR_ATTRIBUTES", "MONITOR_ATTRIBUTES"))
	otlp.ConfigureMonitoredAttributes(splitCSV(*monitorAttrsFlag))
	payloadBuckets, err := otlp.ParseBuckets(*payloadBucketsFlag)
	if err != nil {
		slog.Error("invalid -payload-buckets", "error", err, "default", otlp.FormatBuckets(otlp.DefaultPayloadBuckets))
		os.Exit(1)
	}
	depthBuckets, err := otlp.ParseBuckets(*depthBucketsFlag)
	if err != nil {
		slog.Error("invalid -depth-buckets", "error", err, "default", otlp.FormatBuckets(otlp.DefaultDepthBuckets))
		os.Exit(1)
	}
	recordsBuckets, err := otlp.ParseBuckets(*recordsBucketsFlag)
	if err != nil {
		slog.Error("invalid -records-buckets", "error", err, "default", otlp.FormatBuckets(otlp.DefaultRecordsBuckets))
		os.Exit(1)
	}
	durationBuckets, err := otlp.ParseBuckets(*durationBucketsFlag)
	if err != nil {
		slog.Error("invalid -duration-buckets", "error", err, "default", otlp.FormatBuckets(otlp.DefaultDurationBuckets))
		os.Exit(1)
	}
	attributesBuckets, err := otlp.ParseBuckets(*attributesBucketsFlag)
	if err != nil {
		slog.Error("invalid -attributes-buckets", "error", err, "default", otlp.FormatBuckets(otlp.DefaultAttributesBuckets))
		os.Exit(1)
	}
	otlp.ConfigureHistogramBuckets(payloadBuckets, depthBuckets, recordsBuckets, durationBuckets, attributesBuckets)

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/traces", handleTraces)
	mux.HandleFunc("/v1/metrics", handleMetrics)
	mux.HandleFunc("/v1/logs", handleLogs)
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/stats", handleStats)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ok")
	})

	slog.Info("OTLP/HTTP receiver listening", "addr", addr, "metricsPath", "/metrics")
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}

func handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"config":  otlp.Config(),
		"signals": otlp.StatsSnapshot(),
	})
}

func handleTraces(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() { otlp.RecordRequestDuration("traces", time.Since(start)) }()
	if r.Method != http.MethodPost {
		otlp.RecordError("method_not_allowed")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		otlp.RecordError("read_error")
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req := &collectortrace.ExportTraceServiceRequest{}
	if err := decode(body, req); err != nil {
		otlp.RecordError("invalid_protobuf")
		http.Error(w, "invalid protobuf: "+err.Error(), http.StatusBadRequest)
		return
	}
	spans := 0
	for _, rs := range req.ResourceSpans {
		for _, ss := range rs.ScopeSpans {
			spans += len(ss.Spans)
		}
	}
	otlp.RecordStats("traces", int64(len(body)), spans, otlp.TraceDepth(req))
	otlp.RecordAttributes("traces", otlp.TraceAttributes(req))
	otlp.RecordTraceAttributeCounts(req)
	slog.Info("traces received", "spans", spans, "payloadBytes", len(body), "depth", otlp.TraceDepth(req))
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
	resp, _ := proto.Marshal(&collectortrace.ExportTraceServiceResponse{})
	_, _ = w.Write(resp)
}

func handleMetrics(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() { otlp.RecordRequestDuration("metrics", time.Since(start)) }()
	if r.Method != http.MethodPost {
		otlp.RecordError("method_not_allowed")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		otlp.RecordError("read_error")
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req := &collectormetrics.ExportMetricsServiceRequest{}
	if err := decode(body, req); err != nil {
		otlp.RecordError("invalid_protobuf")
		http.Error(w, "invalid protobuf: "+err.Error(), http.StatusBadRequest)
		return
	}
	metrics := 0
	for _, rm := range req.ResourceMetrics {
		for _, sm := range rm.ScopeMetrics {
			metrics += len(sm.Metrics)
		}
	}
	otlp.RecordStats("metrics", int64(len(body)), metrics, otlp.MetricDepth(req))
	otlp.RecordAttributes("metrics", otlp.MetricAttributes(req))
	otlp.RecordMetricAttributeCounts(req)
	slog.Info("metrics received", "metrics", metrics, "payloadBytes", len(body), "depth", otlp.MetricDepth(req))
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
	resp, _ := proto.Marshal(&collectormetrics.ExportMetricsServiceResponse{})
	_, _ = w.Write(resp)
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() { otlp.RecordRequestDuration("logs", time.Since(start)) }()
	if r.Method != http.MethodPost {
		otlp.RecordError("method_not_allowed")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		otlp.RecordError("read_error")
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req := &collectorlogs.ExportLogsServiceRequest{}
	if err := decode(body, req); err != nil {
		otlp.RecordError("invalid_protobuf")
		http.Error(w, "invalid protobuf: "+err.Error(), http.StatusBadRequest)
		return
	}
	entries := 0
	for _, rl := range req.ResourceLogs {
		for _, sl := range rl.ScopeLogs {
			entries += len(sl.LogRecords)
		}
	}
	otlp.RecordStats("logs", int64(len(body)), entries, otlp.LogDepth(req))
	otlp.RecordAttributes("logs", otlp.LogAttributes(req))
	otlp.RecordLogAttributeCounts(req)
	slog.Info("logs received", "records", entries, "payloadBytes", len(body), "depth", otlp.LogDepth(req))
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
	resp, _ := proto.Marshal(&collectorlogs.ExportLogsServiceResponse{})
	_, _ = w.Write(resp)
}

func decode(body []byte, msg proto.Message) error {
	return proto.Unmarshal(body, msg)
}

// flagOrEnv returns the flag value if set, otherwise the first non-empty
// environment variable from envKeys (e.g. "OTLP_DEPTH_BUCKETS", "DEPTH_BUCKETS").
func flagOrEnv(flagVal string, envKeys ...string) string {
	if flagVal != "" {
		return flagVal
	}
	for _, k := range envKeys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// splitCSV splits a comma-separated list, trimming whitespace; empty input -> nil.
func splitCSV(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
