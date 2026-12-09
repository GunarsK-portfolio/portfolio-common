# metrics

Prometheus metrics collection with Gin middleware.

## Usage

```go
import "github.com/GunarsK-portfolio/portfolio-common/metrics"

metricsCollector := metrics.New(metrics.Config{
    ServiceName: "admin",
    Namespace:   "portfolio",
})

// HTTP metrics middleware
router.Use(metricsCollector.Middleware())

// Expose metrics endpoint
router.GET("/metrics", gin.WrapH(promhttp.Handler()))
```

## Collected Metrics

- `http_requests_total` - Total HTTP requests by method, path, status
- `http_request_duration_seconds` - Request latency histogram

## Queue Metrics

`QueueMetrics` implements the queue package's `MetricsRecorder` interface:

```go
queueMetrics := metrics.NewQueueMetrics(metrics.Config{
    ServiceName: "worker",
    Namespace:   "portfolio",
})

publisher, err := queue.NewSQSPublisher(ctx, cfg, queue.WithPublisherMetrics(queueMetrics))
if err != nil {
    log.Fatal(err)
}
consumer, err := queue.NewSQSConsumer(ctx, cfg, logger, queue.WithConsumerMetrics(queueMetrics))
if err != nil {
    log.Fatal(err)
}
```

- `queue_publishes_total{queue,status}` - Publish attempts (success/error)
- `queue_publish_duration_seconds{queue}` - Publish latency histogram
- `queue_consumes_total{queue,outcome}` - Processed messages (success,
  retry, dlq, requeued, settle_failed)
- `queue_consume_duration_seconds{queue}` - Handler execution time histogram
