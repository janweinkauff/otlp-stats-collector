package otlp

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	collectorlogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// Number of attribute occurrences per signal, key and value.
// Only attributes listed via ConfigureMonitoredAttributes are tracked.
var attributesTotal = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Namespace: "otlp_stats_collector",
		Name:      "attributes",
		Help:      "Occurrences of monitored attributes in OTLP signals.",
	},
	[]string{"signal", "attribute_key", "attribute_value"},
)

var monitoredAttributes = map[string]struct{}{}

// ConfigureMonitoredAttributes sets which attribute keys are tracked.
// An empty list disables attribute tracking.
func ConfigureMonitoredAttributes(names []string) {
	monitoredAttributes = make(map[string]struct{}, len(names))
	for _, n := range names {
		monitoredAttributes[n] = struct{}{}
	}
}

// RecordAttributes increments the attributes counter for every attribute
// whose key is monitored. Does nothing when no attributes are monitored.
func RecordAttributes(signal string, attrs []*commonpb.KeyValue) {
	if len(monitoredAttributes) == 0 {
		return
	}
	for _, attr := range attrs {
		if _, ok := monitoredAttributes[attr.GetKey()]; ok {
			attributesTotal.WithLabelValues(signal, attr.GetKey(), anyValueString(attr.GetValue())).Inc()
		}
	}
}

// anyValueString renders an OTLP AnyValue as string for the value label.
func anyValueString(v *commonpb.AnyValue) string {
	if v == nil {
		return ""
	}
	switch x := v.GetValue().(type) {
	case *commonpb.AnyValue_StringValue:
		return x.StringValue
	case *commonpb.AnyValue_BoolValue:
		return strconv.FormatBool(x.BoolValue)
	case *commonpb.AnyValue_IntValue:
		return strconv.FormatInt(x.IntValue, 10)
	case *commonpb.AnyValue_DoubleValue:
		return strconv.FormatFloat(x.DoubleValue, 'g', -1, 64)
	case *commonpb.AnyValue_ArrayValue:
		parts := make([]string, len(x.ArrayValue.GetValues()))
		for i, item := range x.ArrayValue.GetValues() {
			parts[i] = anyValueString(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case *commonpb.AnyValue_KvlistValue:
		parts := make([]string, len(x.KvlistValue.GetValues()))
		for i, kv := range x.KvlistValue.GetValues() {
			parts[i] = kv.GetKey() + "=" + anyValueString(kv.GetValue())
		}
		return "{" + strings.Join(parts, ",") + "}"
	case *commonpb.AnyValue_BytesValue:
		return fmt.Sprintf("%x", x.BytesValue)
	default:
		return ""
	}
}

// TraceAttributes collects resource and span attributes of a traces request.
func TraceAttributes(req *collectortracepb.ExportTraceServiceRequest) []*commonpb.KeyValue {
	var out []*commonpb.KeyValue
	for _, rs := range req.GetResourceSpans() {
		out = append(out, rs.GetResource().GetAttributes()...)
		for _, ss := range rs.GetScopeSpans() {
			for _, s := range ss.GetSpans() {
				out = append(out, s.GetAttributes()...)
			}
		}
	}
	return out
}

// MetricAttributes collects resource and data point attributes of a metrics request.
func MetricAttributes(req *collectormetricspb.ExportMetricsServiceRequest) []*commonpb.KeyValue {
	var out []*commonpb.KeyValue
	for _, rm := range req.GetResourceMetrics() {
		out = append(out, rm.GetResource().GetAttributes()...)
		for _, sm := range rm.GetScopeMetrics() {
			for _, m := range sm.GetMetrics() {
				for _, attrs := range dataPointAttrs(m) {
					out = append(out, attrs...)
				}
			}
		}
	}
	return out
}

// dataPointAttrs returns the attribute lists of all data points of a metric.
func dataPointAttrs(m *metricspb.Metric) [][]*commonpb.KeyValue {
	var out [][]*commonpb.KeyValue
	switch d := m.GetData().(type) {
	case *metricspb.Metric_Gauge:
		for _, dp := range d.Gauge.GetDataPoints() {
			out = append(out, dp.GetAttributes())
		}
	case *metricspb.Metric_Sum:
		for _, dp := range d.Sum.GetDataPoints() {
			out = append(out, dp.GetAttributes())
		}
	case *metricspb.Metric_Histogram:
		for _, dp := range d.Histogram.GetDataPoints() {
			out = append(out, dp.GetAttributes())
		}
	case *metricspb.Metric_ExponentialHistogram:
		for _, dp := range d.ExponentialHistogram.GetDataPoints() {
			out = append(out, dp.GetAttributes())
		}
	case *metricspb.Metric_Summary:
		for _, dp := range d.Summary.GetDataPoints() {
			out = append(out, dp.GetAttributes())
		}
	}
	return out
}

// LogAttributes collects resource and log record attributes of a logs request.
func LogAttributes(req *collectorlogspb.ExportLogsServiceRequest) []*commonpb.KeyValue {
	var out []*commonpb.KeyValue
	for _, rl := range req.GetResourceLogs() {
		out = append(out, rl.GetResource().GetAttributes()...)
		for _, sl := range rl.GetScopeLogs() {
			for _, lr := range sl.GetLogRecords() {
				out = append(out, lr.GetAttributes()...)
			}
		}
	}
	return out
}

// observeAttributeCount records the number of attributes of a single item.
func observeAttributeCount(signal, item string, n int) {
	initMetrics()
	attributesPerItem.WithLabelValues(signal, item).Observe(float64(n))
}

// RecordTraceAttributeCounts observes the attribute count of every resource
// and span of a traces request.
func RecordTraceAttributeCounts(req *collectortracepb.ExportTraceServiceRequest) {
	for _, rs := range req.GetResourceSpans() {
		observeAttributeCount("traces", "resource", len(rs.GetResource().GetAttributes()))
		for _, ss := range rs.GetScopeSpans() {
			for _, s := range ss.GetSpans() {
				observeAttributeCount("traces", "span", len(s.GetAttributes()))
			}
		}
	}
}

// RecordMetricAttributeCounts observes the attribute count of every resource
// and metric of a metrics request. Metrics carry their attributes on data
// points, so one observation is made per data point.
func RecordMetricAttributeCounts(req *collectormetricspb.ExportMetricsServiceRequest) {
	for _, rm := range req.GetResourceMetrics() {
		observeAttributeCount("metrics", "resource", len(rm.GetResource().GetAttributes()))
		for _, sm := range rm.GetScopeMetrics() {
			for _, m := range sm.GetMetrics() {
				for _, attrs := range dataPointAttrs(m) {
					observeAttributeCount("metrics", "metric", len(attrs))
				}
			}
		}
	}
}

// RecordLogAttributeCounts observes the attribute count of every resource
// and log record of a logs request.
func RecordLogAttributeCounts(req *collectorlogspb.ExportLogsServiceRequest) {
	for _, rl := range req.GetResourceLogs() {
		observeAttributeCount("logs", "resource", len(rl.GetResource().GetAttributes()))
		for _, sl := range rl.GetScopeLogs() {
			for _, lr := range sl.GetLogRecords() {
				observeAttributeCount("logs", "log_record", len(lr.GetAttributes()))
			}
		}
	}
}
