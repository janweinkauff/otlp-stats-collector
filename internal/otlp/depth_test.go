package otlp

import (
	"testing"

	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

func TestTraceDepth(t *testing.T) {
	empty := &collectortrace.ExportTraceServiceRequest{}
	if d := TraceDepth(empty); d != 1 {
		t.Fatalf("empty: expected 1, got %d", d)
	}

	req := &collectortrace.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{{
			Resource: &resourcepb.Resource{
				Attributes: []*commonpb.KeyValue{{Key: "svc", Value: nestedValue()}},
			},
			ScopeSpans: []*tracepb.ScopeSpans{{
				Spans: []*tracepb.Span{{Name: "s", Attributes: []*commonpb.KeyValue{{Key: "a", Value: nestedValue()}}}},
			}},
		}},
	}
	// Resource(1) -> attrs(2) -> kvlist(3) -> kv(4) -> array(5) -> item(6)
	if d := TraceDepth(req); d < 6 {
		t.Fatalf("expected depth >= 6, got %d", d)
	}
}

func TestMetricDepth(t *testing.T) {
	empty := &collectormetrics.ExportMetricsServiceRequest{}
	if d := MetricDepth(empty); d != 1 {
		t.Fatalf("empty: expected 1, got %d", d)
	}

	req := &collectormetrics.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{{
					Name: "m",
					Data: &metricspb.Metric_Gauge{
						Gauge: &metricspb.Gauge{
							DataPoints: []*metricspb.NumberDataPoint{{
								Attributes: []*commonpb.KeyValue{{Key: "a", Value: nestedValue()}},
							}},
						},
					},
				}},
			}},
		}},
	}
	// Resource(1) -> Scope(2) -> Metric(3) -> datapoint attrs(4) -> kvlist(5) -> kv(6) -> array(7)
	if d := MetricDepth(req); d < 7 {
		t.Fatalf("expected depth >= 7, got %d", d)
	}
}

func TestLogDepth(t *testing.T) {
	empty := &collectorlogs.ExportLogsServiceRequest{}
	if d := LogDepth(empty); d != 1 {
		t.Fatalf("empty: expected 1, got %d", d)
	}

	req := &collectorlogs.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			ScopeLogs: []*logspb.ScopeLogs{{
				LogRecords: []*logspb.LogRecord{
					{Body: nestedValue()},
					{Attributes: []*commonpb.KeyValue{{Key: "a", Value: nestedValue()}}},
				},
			}},
		}},
	}
	// Resource(1) -> Scope(2) -> record(3) -> body/attrs(4) -> kvlist(5) -> kv(6) -> array(7)
	if d := LogDepth(req); d < 7 {
		t.Fatalf("expected depth >= 7, got %d", d)
	}
}
func nestedValue() *commonpb.AnyValue {
	return &commonpb.AnyValue{
		Value: &commonpb.AnyValue_KvlistValue{
			KvlistValue: &commonpb.KeyValueList{
				Values: []*commonpb.KeyValue{{
					Key: "k",
					Value: &commonpb.AnyValue{
						Value: &commonpb.AnyValue_ArrayValue{
							ArrayValue: &commonpb.ArrayValue{
								Values: []*commonpb.AnyValue{{Value: &commonpb.AnyValue_StringValue{StringValue: "v"}}},
							},
						},
					},
				}},
			},
		},
	}
}
