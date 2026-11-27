package otlp

import (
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
	payloadBytes = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "otlp_stats_collector",
			Name:      "payload_bytes",
			Help:      "Size of OTLP request payloads in bytes.",
			Buckets:   prometheus.ExponentialBuckets(64, 2, 12), // 64B .. ~256KB
		},
		[]string{"signal"},
	)

	// Maximum nesting depth of received OTLP messages.
	nestingDepth = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "otlp_stats_collector",
			Name:      "message_nesting_depth",
			Help:      "Nesting depth of the OTLP message (Resource -> Scope -> Items -> Attribute).",
			Buckets:   []float64{1, 2, 3, 4, 5, 6, 7, 8},
		},
		[]string{"signal"},
	)

	// Number of elements (spans/metrics/log records) per request.
	recordsPerRequest = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "otlp_stats_collector",
			Name:      "records_per_request",
			Help:      "Distribution of elements per OTLP request.",
			Buckets:   []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000},
		},
		[]string{"signal"},
	)
)

// RecordStats updates all metrics for a request.
func RecordStats(signal string, payloadSize int64, elements int, depth int) {
	requestsTotal.WithLabelValues(signal).Inc()
	signalTotal.WithLabelValues(signal).Add(float64(elements))
	payloadBytes.WithLabelValues(signal).Observe(float64(payloadSize))
	nestingDepth.WithLabelValues(signal).Observe(float64(depth))
	recordsPerRequest.WithLabelValues(signal).Observe(float64(elements))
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
