package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"otlp-stats-collector/internal/otlp"
)

func TestHandleTraces(t *testing.T) {
	req := &collectortrace.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{{
			ScopeSpans: []*tracepb.ScopeSpans{{
				Spans: []*tracepb.Span{{Name: "a"}, {Name: "b"}},
			}},
		}},
	}
	body, err := proto.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := post(t, handleTraces, "/v1/traces", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandleMetrics(t *testing.T) {
	req := &collectormetrics.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{{Name: "cpu"}},
			}},
		}},
	}
	body, err := proto.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := post(t, handleMetrics, "/v1/metrics", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandleLogs(t *testing.T) {
	req := &collectorlogs.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			ScopeLogs: []*logspb.ScopeLogs{{
				LogRecords: []*logspb.LogRecord{{Body: &commonpb.AnyValue{
					Value: &commonpb.AnyValue_StringValue{StringValue: "hello"},
				}}},
			}},
		}},
	}
	body, err := proto.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := post(t, handleLogs, "/v1/logs", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHandleInvalidProtobuf(t *testing.T) {
	handlers := map[string]http.HandlerFunc{
		"/v1/traces":  handleTraces,
		"/v1/metrics": handleMetrics,
		"/v1/logs":    handleLogs,
	}
	for path, h := range handlers {
		rec := post(t, h, path, []byte{0xff, 0xff, 0xff})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", path, rec.Code)
		}
	}
}

func TestHandleWrongMethod(t *testing.T) {
	handlers := map[string]http.HandlerFunc{
		"/v1/traces":  handleTraces,
		"/v1/metrics": handleMetrics,
		"/v1/logs":    handleLogs,
	}
	for path, h := range handlers {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s: expected 405, got %d", path, rec.Code)
		}
	}
}

func TestHealthz(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ok")
	})
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "ok" {
		t.Fatalf("expected 200 ok, got %d %q", rec.Code, rec.Body.String())
	}
}

func TestHandleStats(t *testing.T) {
	// generate some data first
	otlp.RecordStats("traces", 100, 2, 3)

	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	rec := httptest.NewRecorder()
	handleStats(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected application/json, got %q", ct)
	}

	var stats map[string]otlp.SignalStats
	if err := json.NewDecoder(rec.Body).Decode(&stats); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	for _, signal := range []string{"traces", "metrics", "logs"} {
		if _, ok := stats[signal]; !ok {
			t.Fatalf("missing signal %q in response", signal)
		}
	}
	if stats["traces"].Requests < 1 || stats["traces"].Elements < 2 {
		t.Fatalf("traces stats not recorded: %+v", stats["traces"])
	}
	if stats["traces"].PayloadCount < 1 || stats["traces"].DepthCount < 1 {
		t.Fatalf("histograms not recorded: %+v", stats["traces"])
	}
}

func TestHandleStatsWrongMethod(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/stats", nil)
	rec := httptest.NewRecorder()
	handleStats(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}
func TestFlagOrEnv(t *testing.T) {
	t.Setenv("OTLP_TEST_VAR", "from-env")
	// flag wins over env
	if got := flagOrEnv("from-flag", "OTLP_TEST_VAR"); got != "from-flag" {
		t.Fatalf("expected flag to win, got %q", got)
	}
	// env fallback when flag is empty
	if got := flagOrEnv("", "OTLP_TEST_VAR"); got != "from-env" {
		t.Fatalf("expected env value, got %q", got)
	}
	// neither set -> empty
	if got := flagOrEnv("", "OTLP_TEST_UNSET"); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}

func post(t *testing.T, handler http.HandlerFunc, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}
