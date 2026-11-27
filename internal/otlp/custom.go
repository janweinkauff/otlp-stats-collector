package otlp

import (
	"fmt"
	"os"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	collectorlogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	yaml "gopkg.in/yaml.v3"
)

// CustomRule defines a dynamically configured metric that is incremented
// whenever a log record attribute or a metric name/attribute matches.
type CustomRule struct {
	// Name is the Prometheus metric name, e.g. "logs_attribute" (prefix otlp_stats_collector_).
	Name string `yaml:"name"`
	// Signal selects what is matched: "logs" (default) or "metrics".
	Signal string `yaml:"signal"`
	// AttributeKey is the attribute key to match (log records and metric data points).
	AttributeKey string `yaml:"attribute_key"`
	// AttributeValue is the attribute value to match. Empty matches any value.
	AttributeValue string `yaml:"attribute_value"`
	// MetricName matches the OTLP metric name (signal=metrics only).
	MetricName string `yaml:"metric_name"`
	// Increment is added to the counter on every match (default 1).
	Increment float64 `yaml:"increment"`

	counter *prometheus.CounterVec
}

// CustomConfig is the root of the YAML config file.
type CustomConfig struct {
	CustomMetrics []CustomRule `yaml:"custom_metrics"`
}

var customRules []*CustomRule

// LoadCustomRules reads the YAML config file and registers all rules.
// An empty path disables custom metrics.
func LoadCustomRules(path string) error {
	customRules = nil
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	var cfg CustomConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}
	for i := range cfg.CustomMetrics {
		r := &cfg.CustomMetrics[i]
		if r.Name == "" {
			return fmt.Errorf("custom_metrics[%d]: name is required", i)
		}
		if r.Signal == "" {
			r.Signal = "logs"
		}
		if r.Signal != "logs" && r.Signal != "metrics" {
			return fmt.Errorf("custom_metrics[%d]: signal must be logs or metrics", i)
		}
		if r.AttributeKey == "" && r.MetricName == "" {
			return fmt.Errorf("custom_metrics[%d]: attribute_key or metric_name is required", i)
		}
		if r.Increment == 0 {
			r.Increment = 1
		}
		r.counter = promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "otlp_stats_collector",
				Name:      r.Name,
				Help:      "Custom metric matching " + r.Signal + " " + r.AttributeKey + r.MetricName,
			},
			[]string{"key", "value"},
		)
		customRules = append(customRules, r)
	}
	return nil
}

// MatchLogRecords increments all custom metric counters (signal=logs) for
// attributes found in the given log records.
func MatchLogRecords(req *collectorlogspb.ExportLogsServiceRequest) {
	for _, rule := range customRules {
		if rule.Signal != "logs" || rule.AttributeKey == "" {
			continue
		}
		for _, rl := range req.GetResourceLogs() {
			for _, sl := range rl.GetScopeLogs() {
				for _, lr := range sl.GetLogRecords() {
					for _, attr := range lr.GetAttributes() {
						if attr.GetKey() == rule.AttributeKey &&
							(rule.AttributeValue == "" || attr.GetValue().GetStringValue() == rule.AttributeValue) {
							rule.counter.WithLabelValues(attr.GetKey(), attr.GetValue().GetStringValue()).Add(rule.Increment)
						}
					}
				}
			}
		}
	}
}

// MatchMetrics increments all custom metric counters (signal=metrics) for
// matching metric names and data point attributes.
func MatchMetrics(req *collectormetricspb.ExportMetricsServiceRequest) {
	for _, rule := range customRules {
		if rule.Signal != "metrics" {
			continue
		}
		for _, rm := range req.GetResourceMetrics() {
			for _, sm := range rm.GetScopeMetrics() {
				for _, m := range sm.GetMetrics() {
					if rule.MetricName != "" && m.GetName() == rule.MetricName {
						rule.counter.WithLabelValues("name", m.GetName()).Add(rule.Increment)
					}
					if rule.AttributeKey != "" {
						for _, attrs := range dataPointAttrs(m) {
							for _, attr := range attrs {
								if attr.GetKey() == rule.AttributeKey &&
									(rule.AttributeValue == "" || attr.GetValue().GetStringValue() == rule.AttributeValue) {
									rule.counter.WithLabelValues(attr.GetKey(), attr.GetValue().GetStringValue()).Add(rule.Increment)
								}
							}
						}
					}
				}
			}
		}
	}
}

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
