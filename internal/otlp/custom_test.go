package otlp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	collectorlogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
)

func TestLoadCustomRulesAndMatch(t *testing.T) {
	cfg := writeConfig(t, `
custom_metrics:
  - name: logs_attribute
    attribute_key: service.log.type
    attribute_value: AUDIT
    increment: 10
`)
	if err := LoadCustomRules(cfg); err != nil {
		t.Fatal(err)
	}
	defer func() { customRules = nil }()

	MatchLogRecords(auditLogReq())
	MatchLogRecords(auditLogReq())

	// counter must have increased by 2 * 10 = 20
	count := testutil.ToFloat64(customRules[0].counter.WithLabelValues("service.log.type", "AUDIT"))
	if count != 20 {
		t.Fatalf("expected 20, got %v", count)
	}
}

func TestCustomRuleNoMatch(t *testing.T) {
	cfg := writeConfig(t, `
custom_metrics:
  - name: logs_attribute2
    attribute_key: service.log.type
    attribute_value: AUDIT
`)
	if err := LoadCustomRules(cfg); err != nil {
		t.Fatal(err)
	}
	defer func() { customRules = nil }()

	req := &collectorlogspb.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			ScopeLogs: []*logspb.ScopeLogs{{
				LogRecords: []*logspb.LogRecord{{
					Attributes: []*commonpb.KeyValue{{
						Key:   "service.log.type",
						Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "INFO"}},
					}},
				}},
			}},
		}},
	}
	MatchLogRecords(req)
	if got := testutil.ToFloat64(customRules[0].counter.WithLabelValues("service.log.type", "INFO")); got != 0 {
		t.Fatalf("expected 0 for non-matching value, got %v", got)
	}
}

func TestLoadCustomRulesInvalid(t *testing.T) {
	if err := LoadCustomRules("/nonexistent.yaml"); err == nil {
		t.Fatal("expected error for missing file")
	}
	bad := writeConfig(t, "custom_metrics:\n  - name: x\n")
	if err := LoadCustomRules(bad); err == nil {
		t.Fatal("expected error for missing attribute_key")
	}
}

func TestLoadCustomRulesEmpty(t *testing.T) {
	if err := LoadCustomRules(""); err != nil {
		t.Fatal(err)
	}
	if len(customRules) != 0 {
		t.Fatal("expected no rules")
	}
}

func TestMatchMetricsByName(t *testing.T) {
	cfg := writeConfig(t, `
custom_metrics:
  - name: cpu_spikes
    signal: metrics
    metric_name: cpu.usage
    increment: 5
`)
	if err := LoadCustomRules(cfg); err != nil {
		t.Fatal(err)
	}
	defer func() { customRules = nil }()

	req := &collectormetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{
					{Name: "cpu.usage"},
					{Name: "mem.usage"},
				},
			}},
		}},
	}
	MatchMetrics(req)
	if got := testutil.ToFloat64(customRules[0].counter.WithLabelValues("name", "cpu.usage")); got != 5 {
		t.Fatalf("expected 5, got %v", got)
	}
	if got := testutil.ToFloat64(customRules[0].counter.WithLabelValues("name", "mem.usage")); got != 0 {
		t.Fatalf("expected 0 for non-matching metric, got %v", got)
	}
}

func TestMatchMetricsByAttribute(t *testing.T) {
	cfg := writeConfig(t, `
custom_metrics:
  - name: env_prod
    signal: metrics
    attribute_key: env
    attribute_value: prod
`)
	if err := LoadCustomRules(cfg); err != nil {
		t.Fatal(err)
	}
	defer func() { customRules = nil }()

	req := &collectormetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{{
					Name: "requests",
					Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{
						DataPoints: []*metricspb.NumberDataPoint{{
							Attributes: []*commonpb.KeyValue{{
								Key:   "env",
								Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "prod"}},
							}},
						}},
					}},
				}},
			}},
		}},
	}
	MatchMetrics(req)
	if got := testutil.ToFloat64(customRules[0].counter.WithLabelValues("env", "prod")); got != 1 {
		t.Fatalf("expected 1, got %v", got)
	}
}

func TestCustomRuleMatchAnyValue(t *testing.T) {
	cfg := writeConfig(t, `
custom_metrics:
  - name: any_type
    attribute_key: service.log.type
`)
	if err := LoadCustomRules(cfg); err != nil {
		t.Fatal(err)
	}
	defer func() { customRules = nil }()

	if customRules[0].Signal != "logs" {
		t.Fatalf("default signal should be logs, got %q", customRules[0].Signal)
	}
	if customRules[0].Increment != 1 {
		t.Fatalf("default increment should be 1, got %v", customRules[0].Increment)
	}

	req := auditLogReq() // value AUDIT
	MatchLogRecords(req)
	if got := testutil.ToFloat64(customRules[0].counter.WithLabelValues("service.log.type", "AUDIT")); got != 1 {
		t.Fatalf("expected 1 for match-any, got %v", got)
	}
}

func TestLoadCustomRulesInvalidSignal(t *testing.T) {
	bad := writeConfig(t, "custom_metrics:\n  - name: x\n    signal: traces\n    attribute_key: k\n")
	if err := LoadCustomRules(bad); err == nil {
		t.Fatal("expected error for signal=traces")
	}
}

func TestMatchMetricsAllDataTypes(t *testing.T) {
	cfg := writeConfig(t, `
custom_metrics:
  - name: env_all
    signal: metrics
    attribute_key: env
    attribute_value: prod
`)
	if err := LoadCustomRules(cfg); err != nil {
		t.Fatal(err)
	}
	defer func() { customRules = nil }()

	attr := []*commonpb.KeyValue{{
		Key:   "env",
		Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "prod"}},
	}}
	dp := func() *metricspb.NumberDataPoint { return &metricspb.NumberDataPoint{Attributes: attr} }
	hdp := func() *metricspb.HistogramDataPoint { return &metricspb.HistogramDataPoint{Attributes: attr} }
	edp := func() *metricspb.ExponentialHistogramDataPoint {
		return &metricspb.ExponentialHistogramDataPoint{Attributes: attr}
	}
	sdp := func() *metricspb.SummaryDataPoint { return &metricspb.SummaryDataPoint{Attributes: attr} }

	req := &collectormetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{
					{Name: "g", Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{DataPoints: []*metricspb.NumberDataPoint{dp()}}}},
					{Name: "s", Data: &metricspb.Metric_Sum{Sum: &metricspb.Sum{DataPoints: []*metricspb.NumberDataPoint{dp()}}}},
					{Name: "h", Data: &metricspb.Metric_Histogram{Histogram: &metricspb.Histogram{DataPoints: []*metricspb.HistogramDataPoint{hdp()}}}},
					{Name: "e", Data: &metricspb.Metric_ExponentialHistogram{ExponentialHistogram: &metricspb.ExponentialHistogram{DataPoints: []*metricspb.ExponentialHistogramDataPoint{edp()}}}},
					{Name: "su", Data: &metricspb.Metric_Summary{Summary: &metricspb.Summary{DataPoints: []*metricspb.SummaryDataPoint{sdp()}}}},
				},
			}},
		}},
	}
	MatchMetrics(req)
	if got := testutil.ToFloat64(customRules[0].counter.WithLabelValues("env", "prod")); got != 5 {
		t.Fatalf("expected 5 matches across all data types, got %v", got)
	}
}
func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func auditLogReq() *collectorlogspb.ExportLogsServiceRequest {
	return &collectorlogspb.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			ScopeLogs: []*logspb.ScopeLogs{{
				LogRecords: []*logspb.LogRecord{{
					Attributes: []*commonpb.KeyValue{{
						Key:   "service.log.type",
						Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "AUDIT"}},
					}},
				}},
			}},
		}},
	}
}
