package otlp

import (
	"os"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

func TestMain(m *testing.M) {
	initMetrics()
	os.Exit(m.Run())
}

func TestRecordStats(t *testing.T) {
	beforeReq := counterVal(t, requestsTotal.WithLabelValues("logs"))
	beforeElem := counterVal(t, signalTotal.WithLabelValues("logs"))
	beforeHist := histogramCount(t, payloadBytes.WithLabelValues("logs").(prometheus.Histogram))
	beforeDepth := histogramCount(t, nestingDepth.WithLabelValues("logs").(prometheus.Histogram))
	beforeRecs := histogramCount(t, recordsPerRequest.WithLabelValues("logs").(prometheus.Histogram))

	RecordStats("logs", 128, 3, 4)

	if got := counterVal(t, requestsTotal.WithLabelValues("logs")) - beforeReq; got != 1 {
		t.Fatalf("requests_total: expected +1, got %v", got)
	}
	if got := counterVal(t, signalTotal.WithLabelValues("logs")) - beforeElem; got != 3 {
		t.Fatalf("signal_total: expected +3, got %v", got)
	}
	if got := histogramCount(t, payloadBytes.WithLabelValues("logs").(prometheus.Histogram)) - beforeHist; got != 1 {
		t.Fatalf("payload_bytes count: expected +1, got %v", got)
	}
	if got := histogramCount(t, nestingDepth.WithLabelValues("logs").(prometheus.Histogram)) - beforeDepth; got != 1 {
		t.Fatalf("nesting_depth count: expected +1, got %v", got)
	}
	if got := histogramCount(t, recordsPerRequest.WithLabelValues("logs").(prometheus.Histogram)) - beforeRecs; got != 1 {
		t.Fatalf("records_per_request count: expected +1, got %v", got)
	}
}

func TestRecordsPerRequestHistogram(t *testing.T) {
	signal := "traces"
	before := histogramCount(t, recordsPerRequest.WithLabelValues(signal).(prometheus.Histogram))

	// 3 elements -> lands in the "<= 5" bucket
	RecordStats(signal, 64, 3, 2)

	var m dto.Metric
	if err := recordsPerRequest.WithLabelValues(signal).(prometheus.Histogram).Write(&m); err != nil {
		t.Fatal(err)
	}
	h := m.GetHistogram()
	if got := h.GetSampleCount() - before; got != 1 {
		t.Fatalf("sample count: expected +1, got %v", got)
	}
	if got := h.GetSampleSum(); got != 3 {
		t.Fatalf("sample sum: expected 3, got %v", got)
	}
	// cumulative count in bucket <= 5 must be at least 1
	found := false
	for _, b := range h.GetBucket() {
		if b.GetUpperBound() == 5 && b.GetCumulativeCount() >= 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected observation in bucket <= 5, buckets: %v", h.GetBucket())
	}
}
func TestParseBuckets(t *testing.T) {
	got, err := ParseBuckets("1, 5,10 ,25")
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{1, 5, 10, 25}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected %v, got %v", want, got)
		}
	}
	if got, err := ParseBuckets(""); err != nil || got != nil {
		t.Fatalf("empty string: expected nil, nil; got %v, %v", got, err)
	}
	if _, err := ParseBuckets("1,abc,3"); err == nil {
		t.Fatal("expected error for non-numeric bucket")
	}
	if _, err := ParseBuckets("1,-5,3"); err == nil {
		t.Fatal("expected error for negative bucket")
	}
}

func TestFormatBuckets(t *testing.T) {
	if got := FormatBuckets([]float64{1, 5, 10.5}); got != "1,5,10.5" {
		t.Fatalf("expected %q, got %q", "1,5,10.5", got)
	}
	if got := FormatBuckets(nil); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
	// round-trip with ParseBuckets
	in := []float64{1, 64, 262144}
	got, err := ParseBuckets(FormatBuckets(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(in) {
		t.Fatalf("round-trip: expected %v, got %v", in, got)
	}
	for i := range in {
		if got[i] != in[i] {
			t.Fatalf("round-trip: expected %v, got %v", in, got)
		}
	}
}

func TestConfigureHistogramBucketsNilKeepsDefaults(t *testing.T) {
	// nil slices must not change the configured buckets
	ConfigureHistogramBuckets(nil, nil, nil, nil, nil)
	var m dto.Metric
	if err := recordsPerRequest.WithLabelValues("traces").(prometheus.Histogram).Write(&m); err != nil {
		t.Fatal(err)
	}
	buckets := m.GetHistogram().GetBucket()
	if len(buckets) != len(DefaultRecordsBuckets) {
		t.Fatalf("expected %d default buckets, got %d", len(DefaultRecordsBuckets), len(buckets))
	}
	for i, b := range buckets {
		if b.GetUpperBound() != DefaultRecordsBuckets[i] {
			t.Fatalf("bucket %d: expected upper bound %v, got %v", i, DefaultRecordsBuckets[i], b.GetUpperBound())
		}
	}
}

func TestRecordsPerRequestMax(t *testing.T) {
	signal := "metrics"
	RecordStats(signal, 10, 7, 1)
	RecordStats(signal, 10, 3, 1) // smaller -> max stays
	RecordStats(signal, 10, 42, 1)
	g := recordsPerRequestMax.WithLabelValues(signal)
	if got := gaugeVal(g); got != 42 {
		t.Fatalf("records_per_request_max: expected 42, got %v", got)
	}
}

func TestNestingDepthMax(t *testing.T) {
	signal := "logs"
	RecordStats(signal, 10, 1, 6)
	RecordStats(signal, 10, 1, 2) // smaller -> max stays
	RecordStats(signal, 10, 1, 8)
	if got := gaugeVal(nestingDepthMax.WithLabelValues(signal)); got != 8 {
		t.Fatalf("message_nesting_depth_max: expected 8, got %v", got)
	}
}

func TestPayloadBytesMax(t *testing.T) {
	signal := "traces"
	RecordStats(signal, 500, 1, 1)
	RecordStats(signal, 100, 1, 1) // smaller -> max stays
	RecordStats(signal, 4096, 1, 1)
	if got := gaugeVal(payloadBytesMax.WithLabelValues(signal)); got != 4096 {
		t.Fatalf("payload_bytes_max: expected 4096, got %v", got)
	}
}

func TestRecordError(t *testing.T) {
	before := counterVal(t, errorsTotal.WithLabelValues("invalid_protobuf"))
	RecordError("invalid_protobuf")
	RecordError("invalid_protobuf")
	if got := counterVal(t, errorsTotal.WithLabelValues("invalid_protobuf")) - before; got != 2 {
		t.Fatalf("errors_total: expected +2, got %v", got)
	}
}

func TestRecordRequestDuration(t *testing.T) {
	before := histogramCount(t, requestDuration.WithLabelValues("logs").(prometheus.Histogram))
	RecordRequestDuration("logs", 50*time.Millisecond)
	h := requestDuration.WithLabelValues("logs").(prometheus.Histogram)
	if got := histogramCount(t, h) - before; got != 1 {
		t.Fatalf("request_duration_seconds count: expected +1, got %v", got)
	}
	var m dto.Metric
	if err := h.Write(&m); err != nil {
		t.Fatal(err)
	}
	if got := m.GetHistogram().GetSampleSum(); got < 0.049 || got > 0.051 {
		t.Fatalf("sample sum: expected ~0.05, got %v", got)
	}
}

func TestStatsSnapshot(t *testing.T) {
	RecordStats("traces", 100, 2, 3)
	snap := StatsSnapshot()
	if len(snap) != 3 {
		t.Fatalf("expected stats for 3 signals, got %d", len(snap))
	}
	for _, signal := range []string{"traces", "metrics", "logs"} {
		s, ok := snap[signal]
		if !ok {
			t.Fatalf("missing signal %q in snapshot", signal)
		}
		if signal == "traces" {
			if s.Requests < 1 {
				t.Fatalf("traces requests: expected >= 1, got %v", s.Requests)
			}
			if s.Elements < 2 {
				t.Fatalf("traces elements: expected >= 2, got %v", s.Elements)
			}
			if s.PayloadCount < 1 || s.PayloadBytes < 100 {
				t.Fatalf("traces payload: expected count >= 1 and sum >= 100, got %+v", s)
			}
			if s.DepthCount < 1 {
				t.Fatalf("traces depth count: expected >= 1, got %v", s.DepthCount)
			}
		}
	}
}

func counterVal(t *testing.T, c interface {
	Write(*dto.Metric) error
}) float64 {
	t.Helper()
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}

func histogramCount(t *testing.T, h prometheus.Histogram) uint64 {
	t.Helper()
	var m dto.Metric
	if err := h.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetHistogram().GetSampleCount()
}

func TestConfig(t *testing.T) {
	ConfigureMonitoredAttributes([]string{"env", "service.type"})
	defer ConfigureMonitoredAttributes(nil)
	cfg := Config()
	if len(cfg.MonitoredAttributes) != 2 || cfg.MonitoredAttributes[0] != "env" || cfg.MonitoredAttributes[1] != "service.type" {
		t.Fatalf("monitored attributes not sorted: %v", cfg.MonitoredAttributes)
	}
	if len(cfg.PayloadBuckets) == 0 || len(cfg.DepthBuckets) == 0 || len(cfg.RecordsBuckets) == 0 || len(cfg.DurationBuckets) == 0 || len(cfg.AttributesBuckets) == 0 {
		t.Fatalf("buckets missing: %+v", cfg)
	}
}
