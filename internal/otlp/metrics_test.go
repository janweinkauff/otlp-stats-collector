package otlp

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

func TestRecordStats(t *testing.T) {
	beforeReq := counterVal(t, requestsTotal.WithLabelValues("logs"))
	beforeElem := counterVal(t, signalTotal.WithLabelValues("logs"))
	beforeHist := histogramCount(t, payloadBytes.WithLabelValues("logs").(prometheus.Histogram))
	beforeDepth := histogramCount(t, nestingDepth.WithLabelValues("logs").(prometheus.Histogram))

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
