package otlp

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	dto "github.com/prometheus/client_model/go"
)

var (
	// Number of HTTP requests per signal type.
	requestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "otlp_stats_collector",
			Name:      "requests_total",
			Help:      "Number of received OTLP requests per signal type.",
		},
		[]string{"signal"}, // traces | metrics | logs
	)

	// Number of individual signal elements (spans, metric data points, log records).
	signalTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "otlp_stats_collector",
			Name:      "signal_total",
			Help:      "Number of received elements (spans/metrics/log records).",
		},
		[]string{"signal"},
	)

	// Payload size of requests in bytes.
	payloadBytes *prometheus.HistogramVec

	// Maximum nesting depth of received OTLP messages.
	nestingDepth *prometheus.HistogramVec

	// Number of elements (spans/metrics/log records) per request.
	recordsPerRequest *prometheus.HistogramVec

	// Processing time of requests in seconds.
	requestDuration *prometheus.HistogramVec

	// Number of attributes per item (resource, span, metric data point, log record).
	attributesPerItem *prometheus.HistogramVec

	// Largest payload size seen in a single request so far.
	payloadBytesMax = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "otlp_stats_collector",
			Name:      "payload_bytes_max",
			Help:      "Maximum payload size in bytes seen in a single OTLP request.",
		},
		[]string{"signal"},
	)

	// Largest nesting depth seen in a single request so far.
	nestingDepthMax = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "otlp_stats_collector",
			Name:      "message_nesting_depth_max",
			Help:      "Maximum nesting depth seen in a single OTLP request.",
		},
		[]string{"signal"},
	)

	// Largest number of elements seen in a single request so far.
	recordsPerRequestMax = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "otlp_stats_collector",
			Name:      "records_per_request_max",
			Help:      "Maximum number of elements (spans/metrics/log records) seen in a single OTLP request.",
		},
		[]string{"signal"},
	)

	// Number of rejected requests per reason.
	errorsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "otlp_stats_collector",
			Name:      "errors_total",
			Help:      "Number of rejected OTLP requests per reason.",
		},
		[]string{"reason"}, // invalid_protobuf | read_error | method_not_allowed
	)
)

// Default histogram buckets, used when ConfigureHistogramBuckets is not called.
var (
	DefaultPayloadBuckets    = prometheus.ExponentialBuckets(64, 2, 12) // 64B .. ~256KB
	DefaultDepthBuckets      = []float64{1, 2, 3, 4, 5, 6, 7, 8}
	DefaultRecordsBuckets    = []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000}
	DefaultDurationBuckets   = prometheus.DefBuckets // 5ms .. 10s
	DefaultAttributesBuckets = []float64{1, 2, 4, 8, 16, 32, 64, 128}
)

var (
	payloadBuckets    = DefaultPayloadBuckets
	depthBuckets      = DefaultDepthBuckets
	recordsBuckets    = DefaultRecordsBuckets
	durationBuckets   = DefaultDurationBuckets
	attributesBuckets = DefaultAttributesBuckets
	metricsInitOnce   sync.Once
)

// ConfigureHistogramBuckets overrides the histogram buckets. It must be called
// before the first RecordStats/StatsSnapshot call (e.g. right after flag parsing).
// Nil slices keep the defaults.
func ConfigureHistogramBuckets(payload, depth, records, duration, attributes []float64) {
	if payload != nil {
		payloadBuckets = payload
	}
	if depth != nil {
		depthBuckets = depth
	}
	if records != nil {
		recordsBuckets = records
	}
	if duration != nil {
		durationBuckets = duration
	}
	if attributes != nil {
		attributesBuckets = attributes
	}
}

// FormatBuckets renders a bucket slice as comma-separated string, e.g. "1,5,10".
func FormatBuckets(buckets []float64) string {
	parts := make([]string, len(buckets))
	for i, b := range buckets {
		parts[i] = strconv.FormatFloat(b, 'g', -1, 64)
	}
	return strings.Join(parts, ",")
}

// ParseBuckets parses a comma-separated list of bucket upper bounds, e.g. "1,5,10".
func ParseBuckets(s string) ([]float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	out := make([]float64, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("invalid bucket value %q", p)
		}
		out = append(out, v)
	}
	return out, nil
}

func initMetrics() {
	metricsInitOnce.Do(func() {
		payloadBytes = prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "otlp_stats_collector",
				Name:      "payload_bytes",
				Help:      "Size of OTLP request payloads in bytes.",
				Buckets:   payloadBuckets,
			},
			[]string{"signal"},
		)
		nestingDepth = prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "otlp_stats_collector",
				Name:      "message_nesting_depth",
				Help:      "Nesting depth of the OTLP message (Resource -> Scope -> Items -> Attribute).",
				Buckets:   depthBuckets,
			},
			[]string{"signal"},
		)
		recordsPerRequest = prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "otlp_stats_collector",
				Name:      "records_per_request",
				Help:      "Distribution of elements per OTLP request.",
				Buckets:   recordsBuckets,
			},
			[]string{"signal"},
		)
		requestDuration = prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "otlp_stats_collector",
				Name:      "request_duration_seconds",
				Help:      "Processing time of OTLP requests in seconds.",
				Buckets:   durationBuckets,
			},
			[]string{"signal"},
		)
		attributesPerItem = prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "otlp_stats_collector",
				Name:      "attributes_per_item",
				Help:      "Number of attributes per item (resource, span, metric data point, log record).",
				Buckets:   attributesBuckets,
			},
			[]string{"signal", "item"}, // item: resource | span | metric | log_record
		)
		prometheus.MustRegister(payloadBytes, nestingDepth, recordsPerRequest, requestDuration, attributesPerItem)
	})
}

// RecordError increments the error counter for the given reason.
func RecordError(reason string) {
	errorsTotal.WithLabelValues(reason).Inc()
}

// RecordRequestDuration observes the processing time of a request.
func RecordRequestDuration(signal string, d time.Duration) {
	initMetrics()
	requestDuration.WithLabelValues(signal).Observe(d.Seconds())
}

// RecordStats updates all metrics for a request.
func RecordStats(signal string, payloadSize int64, elements int, depth int) {
	initMetrics()
	requestsTotal.WithLabelValues(signal).Inc()
	signalTotal.WithLabelValues(signal).Add(float64(elements))
	payloadBytes.WithLabelValues(signal).Observe(float64(payloadSize))
	nestingDepth.WithLabelValues(signal).Observe(float64(depth))
	recordsPerRequest.WithLabelValues(signal).Observe(float64(elements))
	g := recordsPerRequestMax.WithLabelValues(signal)
	if float64(elements) > gaugeVal(g) {
		g.Set(float64(elements))
	}
	d := nestingDepthMax.WithLabelValues(signal)
	if float64(depth) > gaugeVal(d) {
		d.Set(float64(depth))
	}
	p := payloadBytesMax.WithLabelValues(signal)
	if float64(payloadSize) > gaugeVal(p) {
		p.Set(float64(payloadSize))
	}
}

func gaugeVal(g prometheus.Gauge) float64 {
	var m dto.Metric
	if err := g.Write(&m); err != nil {
		return 0
	}
	return m.GetGauge().GetValue()
}

// ConfigSnapshot describes the current runtime configuration.
type ConfigSnapshot struct {
	MonitoredAttributes []string  `json:"monitoredAttributes"`
	PayloadBuckets      []float64 `json:"payloadBuckets"`
	DepthBuckets        []float64 `json:"depthBuckets"`
	RecordsBuckets      []float64 `json:"recordsBuckets"`
	DurationBuckets     []float64 `json:"durationBuckets"`
	AttributesBuckets   []float64 `json:"attributesBuckets"`
}

// Config returns the current runtime configuration (monitored attributes and
// histogram buckets).
func Config() ConfigSnapshot {
	initMetrics()
	attrs := make([]string, 0, len(monitoredAttributes))
	for k := range monitoredAttributes {
		attrs = append(attrs, k)
	}
	sort.Strings(attrs)
	return ConfigSnapshot{
		MonitoredAttributes: attrs,
		PayloadBuckets:      payloadBuckets,
		DepthBuckets:        depthBuckets,
		RecordsBuckets:      recordsBuckets,
		DurationBuckets:     durationBuckets,
		AttributesBuckets:   attributesBuckets,
	}
}

// SignalStats holds the current metric values for one signal type.
type SignalStats struct {
	Requests       float64 `json:"requests"`
	Elements       float64 `json:"elements"`
	PayloadCount   uint64  `json:"payloadObservations"`
	PayloadBytes   float64 `json:"payloadBytesSum"`
	DepthCount     uint64  `json:"depthObservations"`
	DepthMaxBucket float64 `json:"depthMaxBucket"`
}

// StatsSnapshot returns the current values of all metrics grouped by signal.
func StatsSnapshot() map[string]SignalStats {
	initMetrics()
	out := map[string]SignalStats{}
	for _, signal := range []string{"traces", "metrics", "logs"} {
		var reqM, sigM, payM, depM dto.Metric
		_ = requestsTotal.WithLabelValues(signal).Write(&reqM)
		_ = signalTotal.WithLabelValues(signal).Write(&sigM)
		_ = payloadBytes.WithLabelValues(signal).(prometheus.Histogram).Write(&payM)
		_ = nestingDepth.WithLabelValues(signal).(prometheus.Histogram).Write(&depM)

		payH := payM.GetHistogram()
		depH := depM.GetHistogram()
		maxBucket := 0.0
		for _, b := range depH.GetBucket() {
			if b.GetCumulativeCount() > 0 {
				maxBucket = b.GetUpperBound()
			}
		}
		out[signal] = SignalStats{
			Requests:       reqM.GetCounter().GetValue(),
			Elements:       sigM.GetCounter().GetValue(),
			PayloadCount:   payH.GetSampleCount(),
			PayloadBytes:   payH.GetSampleSum(),
			DepthCount:     depH.GetSampleCount(),
			DepthMaxBucket: maxBucket,
		}
	}
	return out
}
