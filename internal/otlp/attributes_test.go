package otlp

import (
	"testing"

	collectorlogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	respb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

func attrKV(k, v string) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: k, Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: v}}}
}

func attributesCounter(t *testing.T, signal, key, value string) float64 {
	t.Helper()
	return counterVal(t, attributesTotal.WithLabelValues(signal, key, value))
}

func TestRecordAttributesOnlyMonitored(t *testing.T) {
	ConfigureMonitoredAttributes([]string{"service.type", "env"})
	defer ConfigureMonitoredAttributes(nil)

	before := attributesCounter(t, "logs", "service.type", "web")
	RecordAttributes("logs", []*commonpb.KeyValue{
		attrKV("service.type", "web"),
		attrKV("unmonitored", "x"),
		attrKV("env", "prod"),
	})
	if got := attributesCounter(t, "logs", "service.type", "web") - before; got != 1 {
		t.Fatalf("service.type: expected +1, got %v", got)
	}
	if got := attributesCounter(t, "logs", "env", "prod"); got < 1 {
		t.Fatalf("env: expected >= 1, got %v", got)
	}
	if got := attributesCounter(t, "logs", "unmonitored", "x"); got != 0 {
		t.Fatalf("unmonitored attribute must not be tracked, got %v", got)
	}
}

func TestRecordAttributesDisabledByDefault(t *testing.T) {
	ConfigureMonitoredAttributes(nil) // empty = disabled
	before := attributesCounter(t, "traces", "k", "v")
	RecordAttributes("logs", []*commonpb.KeyValue{attrKV("k", "v")})
	if got := attributesCounter(t, "traces", "k", "v") - before; got != 0 {
		t.Fatalf("expected no tracking when disabled, got %v", got)
	}
}

func TestLogAttributes(t *testing.T) {
	req := &collectorlogspb.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			Resource: &respb.Resource{Attributes: []*commonpb.KeyValue{attrKV("res", "1")}},
			ScopeLogs: []*logspb.ScopeLogs{{
				LogRecords: []*logspb.LogRecord{{Attributes: []*commonpb.KeyValue{attrKV("rec", "2")}}},
			}},
		}},
	}
	attrs := LogAttributes(req)
	if len(attrs) != 2 {
		t.Fatalf("expected 2 attributes (resource + record), got %d", len(attrs))
	}
}

func TestTraceAttributes(t *testing.T) {
	req := &collectortracepb.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{{
			Resource: &respb.Resource{Attributes: []*commonpb.KeyValue{attrKV("res", "1")}},
			ScopeSpans: []*tracepb.ScopeSpans{{
				Spans: []*tracepb.Span{{Attributes: []*commonpb.KeyValue{attrKV("span", "2")}}},
			}},
		}},
	}
	attrs := TraceAttributes(req)
	if len(attrs) != 2 {
		t.Fatalf("expected 2 attributes (resource + span), got %d", len(attrs))
	}
}

func TestMetricAttributes(t *testing.T) {
	req := &collectormetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			Resource: &respb.Resource{Attributes: []*commonpb.KeyValue{attrKV("res", "1")}},
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Metrics: []*metricspb.Metric{{
					Name: "cpu.usage",
					Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{
						DataPoints: []*metricspb.NumberDataPoint{{
							Attributes: []*commonpb.KeyValue{attrKV("dp", "2")},
						}},
					}},
				}},
			}},
		}},
	}
	attrs := MetricAttributes(req)
	if len(attrs) != 2 {
		t.Fatalf("expected 2 attributes (resource + data point), got %d", len(attrs))
	}
}

func TestAnyValueString(t *testing.T) {
	cases := []struct {
		v    *commonpb.AnyValue
		want string
	}{
		{nil, ""},
		{&commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "web"}}, "web"},
		{&commonpb.AnyValue{Value: &commonpb.AnyValue_BoolValue{BoolValue: true}}, "true"},
		{&commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: 42}}, "42"},
		{&commonpb.AnyValue{Value: &commonpb.AnyValue_DoubleValue{DoubleValue: 1.5}}, "1.5"},
		{&commonpb.AnyValue{Value: &commonpb.AnyValue_ArrayValue{ArrayValue: &commonpb.ArrayValue{Values: []*commonpb.AnyValue{
			{Value: &commonpb.AnyValue_StringValue{StringValue: "a"}},
			{Value: &commonpb.AnyValue_IntValue{IntValue: 1}},
		}}}}, "[a,1]"},
	}
	for i, c := range cases {
		if got := anyValueString(c.v); got != c.want {
			t.Fatalf("case %d: expected %q, got %q", i, c.want, got)
		}
	}
}
