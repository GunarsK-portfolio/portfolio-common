package queue

import "time"

// Consume outcomes reported to MetricsRecorder.RecordConsume.
const (
	OutcomeSuccess      = "success"       // handler succeeded, message deleted
	OutcomeRetry        = "retry"         // handler failed, message hidden for a ladder step
	OutcomeDLQ          = "dlq"           // message copied to the DLQ (permanent error)
	OutcomeRequeued     = "requeued"      // message made visible again without a ladder step (shutdown)
	OutcomeSettleFailed = "settle_failed" // the settling SQS call failed, so the message returns when its visibility lapses
)

// MetricsRecorder receives queue events; implementations must be concurrency-safe and never panic, as calls are not recovered.
type MetricsRecorder interface {
	// RecordPublish is called after every publish attempt.
	RecordPublish(queue string, success bool, duration time.Duration)
	// RecordConsume is called after a delivery is processed with an Outcome* constant.
	RecordConsume(queue string, outcome string, duration time.Duration)
}

// noopMetrics is the default MetricsRecorder that discards all events.
type noopMetrics struct{}

func (noopMetrics) RecordPublish(string, bool, time.Duration)   {}
func (noopMetrics) RecordConsume(string, string, time.Duration) {}
