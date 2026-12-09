# health

Dependency health checking with aggregated results.

## Usage

```go
import "github.com/GunarsK-portfolio/portfolio-common/health"

// Create aggregator with timeout
healthAgg := health.NewAggregator(3 * time.Second)

// Register checkers
healthAgg.Register(health.NewPostgresChecker(db))
healthAgg.Register(health.NewConsumerChecker(consumer.ConsumptionError))
healthAgg.Register(health.NewRedisChecker(client))
healthAgg.Register(health.NewMinIOChecker(client, "bucket"))

// Use as Gin handler
router.GET("/health", healthAgg.Handler())
router.GET(health.LivenessPath, health.LivenessHandler())
```

## Response Format

```json
{
  "status": "healthy",
  "checks": {
    "postgres": { "status": "healthy", "latency": "1.2ms" },
    "consumer": { "status": "healthy", "latency": "0.1ms" }
  }
}
```

## HTTP Status Codes

- `200 OK` - All checks healthy
- `503 Service Unavailable` - Any check unhealthy or degraded

## Liveness

`LivenessHandler()` answers `200 {"status":"healthy"}` and calls no
dependency. Each service's `routes.go` serves it at `LivenessPath` (`/livez`)
beside `/health`, the path container and load balancer checks probe, so a
database or cache outage shows on `/health` without recycling the process.

## Available Checkers

- `NewPostgresChecker(db *gorm.DB)` - PostgreSQL ping (GORM)
- `NewPgxChecker(pool *pgxpool.Pool)` - PostgreSQL ping (pgx pool); same
  "postgres" name as the GORM checker, register one or the other
- `NewConsumerChecker(provider func() error)` - Fails while a queue consumer is
  stopped or stuck retrying receives; pass `consumer.ConsumptionError` (see the
  `queue` README, Consumer Liveness)
- `NewRedisChecker(client *redis.Client)` - PING command
- `NewMinIOChecker(client *minio.Client, bucket string)` - Bucket check

## Status Types

- `healthy` - Check passed
- `degraded` - Partial failure (e.g., missing bucket)
- `unhealthy` - Check failed

## Timeout Configuration

Choose timeout based on your deployment:

- **App Runner**: 5s health check timeout → use 3s aggregator timeout
- **Docker Compose**: 10s default → use 3-5s aggregator timeout
- **Kubernetes**: configurable → match probe timeout minus buffer

## Custom Checkers

Implement the `Checker` interface:

```go
type MyChecker struct {
    client *MyClient
}

func (c *MyChecker) Name() string { return "myservice" }

func (c *MyChecker) Check(ctx context.Context) health.CheckResult {
    start := time.Now()
    if err := c.client.Ping(ctx); err != nil {
        return health.Unhealthy(start, "%v", err)
    }
    return health.Healthy(start)
}
```

`Healthy`, `Unhealthy` and `Degraded` build a `CheckResult` timed from `start`;
the failing two take a format string for the reason.
