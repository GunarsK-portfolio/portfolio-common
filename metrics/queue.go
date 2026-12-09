package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// QueueMetrics records queue events in Prometheus; it implements queue.MetricsRecorder.
type QueueMetrics struct {
	PublishesTotal  *prometheus.CounterVec
	PublishDuration *prometheus.HistogramVec
	ConsumesTotal   *prometheus.CounterVec
	ConsumeDuration *prometheus.HistogramVec
}

// NewQueueMetrics registers the queue metrics; like New, a second call per process panics.
func NewQueueMetrics(cfg Config) *QueueMetrics {
	namespace := cfg.Namespace
	if namespace == "" {
		namespace = "portfolio"
	}

	return &QueueMetrics{
		PublishesTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Subsystem: cfg.ServiceName,
				Name:      "queue_publishes_total",
				Help:      "Total number of queue publish attempts",
			},
			[]string{"queue", "status"},
		),

		PublishDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: namespace,
				Subsystem: cfg.ServiceName,
				Name:      "queue_publish_duration_seconds",
				Help:      "Queue publish latency in seconds",
				Buckets:   []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
			},
			[]string{"queue"},
		),

		ConsumesTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Subsystem: cfg.ServiceName,
				Name:      "queue_consumes_total",
				Help:      "Total number of consumed messages by outcome (success, retry, dlq, requeued, settle_failed)",
			},
			[]string{"queue", "outcome"},
		),

		ConsumeDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: namespace,
				Subsystem: cfg.ServiceName,
				Name:      "queue_consume_duration_seconds",
				Help:      "Message handler execution time in seconds",
				Buckets:   []float64{.01, .05, .1, .5, 1, 5, 15, 30, 60, 120, 300},
			},
			[]string{"queue"},
		),
	}
}

// RecordPublish records a publish attempt.
func (q *QueueMetrics) RecordPublish(queue string, success bool, duration time.Duration) {
	status := "success"
	if !success {
		status = "error"
	}
	q.PublishesTotal.WithLabelValues(queue, status).Inc()
	q.PublishDuration.WithLabelValues(queue).Observe(duration.Seconds())
}

// RecordConsume records a processed delivery.
func (q *QueueMetrics) RecordConsume(queue, outcome string, duration time.Duration) {
	q.ConsumesTotal.WithLabelValues(queue, outcome).Inc()
	q.ConsumeDuration.WithLabelValues(queue).Observe(duration.Seconds())
}
