package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/GunarsK-portfolio/portfolio-common/queue"
)

var _ queue.MetricsRecorder = (*QueueMetrics)(nil)

// One test only, since NewQueueMetrics can register once per process.
func TestQueueMetrics(t *testing.T) {
	m := NewQueueMetrics(Config{ServiceName: "queuetest", Namespace: "testns"})

	m.RecordPublish("jobs", true, 10*time.Millisecond)
	m.RecordPublish("jobs", false, 20*time.Millisecond)
	m.RecordConsume("jobs", queue.OutcomeSuccess, time.Second)
	m.RecordConsume("jobs", queue.OutcomeDLQ, time.Second)

	if got := testutil.ToFloat64(m.PublishesTotal.WithLabelValues("jobs", "success")); got != 1 {
		t.Errorf("publishes success = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.PublishesTotal.WithLabelValues("jobs", "error")); got != 1 {
		t.Errorf("publishes error = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.ConsumesTotal.WithLabelValues("jobs", queue.OutcomeSuccess)); got != 1 {
		t.Errorf("consumes success = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.ConsumesTotal.WithLabelValues("jobs", queue.OutcomeDLQ)); got != 1 {
		t.Errorf("consumes dlq = %v, want 1", got)
	}
}
