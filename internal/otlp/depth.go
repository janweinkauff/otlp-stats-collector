package otlp

import (
	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// TraceDepth returns the nesting depth of a trace request: ResourceSpans(1) -> ScopeSpans(2) -> Spans(3) -> Attribute(4+).
func TraceDepth(req *collectortrace.ExportTraceServiceRequest) int {
	maxDepth := 1
	for _, rs := range req.GetResourceSpans() {
		d := attrsDepth(rs.GetResource().GetAttributes(), 2)
		for _, ss := range rs.GetScopeSpans() {
			if d2 := attrsDepth(ss.GetScope().GetAttributes(), 3); d2 > d {
				d = d2
			}
			for _, s := range ss.GetSpans() {
				if d2 := attrsDepth(s.GetAttributes(), 4); d2 > d {
					d = d2
				}
			}
		}
		if d > maxDepth {
			maxDepth = d
		}
	}
	return maxDepth
}

// MetricDepth returns the nesting depth of a metrics request: ResourceMetrics(1) -> ScopeMetrics(2) -> Metrics(3) -> Data/Attributes(4+).
func MetricDepth(req *collectormetrics.ExportMetricsServiceRequest) int {
	maxDepth := 1
	for _, rm := range req.GetResourceMetrics() {
		d := attrsDepth(rm.GetResource().GetAttributes(), 2)
		for _, sm := range rm.GetScopeMetrics() {
			for _, m := range sm.GetMetrics() {
				md := 4
				switch data := m.GetData().(type) {
				case *metricspb.Metric_Gauge:
					for _, dp := range data.Gauge.GetDataPoints() {
						if dd := attrsDepth(dp.GetAttributes(), md); dd > d {
							d = dd
						}
					}
				case *metricspb.Metric_Sum:
					for _, dp := range data.Sum.GetDataPoints() {
						if dd := attrsDepth(dp.GetAttributes(), md); dd > d {
							d = dd
						}
					}
				case *metricspb.Metric_Histogram:
					for _, dp := range data.Histogram.GetDataPoints() {
						if dd := attrsDepth(dp.GetAttributes(), md); dd > d {
							d = dd
						}
					}
				case *metricspb.Metric_ExponentialHistogram:
					for _, dp := range data.ExponentialHistogram.GetDataPoints() {
						if dd := attrsDepth(dp.GetAttributes(), md); dd > d {
							d = dd
						}
					}
				case *metricspb.Metric_Summary:
					for _, dp := range data.Summary.GetDataPoints() {
						if dd := attrsDepth(dp.GetAttributes(), md); dd > d {
							d = dd
						}
					}
				}
			}
		}
		if d > maxDepth {
			maxDepth = d
		}
	}
	return maxDepth
}

// LogDepth returns the nesting depth of a logs request: ResourceLogs(1) -> ScopeLogs(2) -> LogRecords(3) -> Attribute(4+).
func LogDepth(req *collectorlogs.ExportLogsServiceRequest) int {
	maxDepth := 1
	for _, rl := range req.GetResourceLogs() {
		d := attrsDepth(rl.GetResource().GetAttributes(), 2)
		for _, sl := range rl.GetScopeLogs() {
			for _, lr := range sl.GetLogRecords() {
				if d2 := attrsDepth(lr.GetAttributes(), 4); d2 > d {
					d = d2
				}
				if lr.GetBody() != nil {
					if d2 := valueDepth(lr.GetBody(), 4); d2 > d {
						d = d2
					}
				}
			}
		}
		if d > maxDepth {
			maxDepth = d
		}
	}
	return maxDepth
}

// kvDepth computes the nesting depth of a KeyValue attribute.
func kvDepth(kv *commonpb.KeyValue, depth int) int {
	maxDepth := depth
	if kv.GetValue() != nil {
		maxDepth = valueDepth(kv.GetValue(), depth+1)
	}
	return maxDepth
}

func valueDepth(v *commonpb.AnyValue, depth int) int {
	maxDepth := depth
	switch val := v.GetValue().(type) {
	case *commonpb.AnyValue_KvlistValue:
		for _, kv := range val.KvlistValue.GetValues() {
			if d := kvDepth(kv, depth+1); d > maxDepth {
				maxDepth = d
			}
		}
	case *commonpb.AnyValue_ArrayValue:
		for _, item := range val.ArrayValue.GetValues() {
			if d := valueDepth(item, depth+1); d > maxDepth {
				maxDepth = d
			}
		}
	}
	return maxDepth
}

func attrsDepth(attrs []*commonpb.KeyValue, depth int) int {
	maxDepth := depth
	for _, kv := range attrs {
		if d := kvDepth(kv, depth+1); d > maxDepth {
			maxDepth = d
		}
	}
	return maxDepth
}
