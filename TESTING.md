# Testing Guide

## Overview

The portfolio-common library uses Go's standard `testing` package for unit tests.

## Quick Commands

```bash
# Run all tests
go test ./...

# Run with coverage
go test -cover ./...

# Generate coverage report
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out -o coverage.html

# Run specific test
go test -v -run TestNewService ./jwt/

# Run all JWT tests
go test -v ./jwt/

# Run all Health tests
go test -v ./health/
```

## Test Files

**`jwt/jwt_test.go`** - 55+ tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Constructor | 7 | NewService, NewValidatorOnly, validation |
| Token Generation | 14 | Access tokens, refresh tokens, claims, scopes |
| Token Validation | 11 | Valid, expired, tampered, malformed |
| Scopes | 18+ | Access/refresh with scopes, nil/empty, defensive copy |
| Expiry Handling | 5 | TTL, boundary conditions |
| Concurrency | 2 | Thread-safety verification |

**`health/health_test.go`** - 13 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Aggregator | 5 | Constructor, Register, nil guard, no checkers, timeout |
| Health Status | 4 | Healthy, unhealthy, degraded, priority |
| Timeout | 1 | Context cancellation |
| HTTP Handler | 1 | 200 OK, 503 for unhealthy and degraded |
| Liveness | 1 | `/livez` answers 200 with the status only |
| Concurrency | 1 | Thread-safe Register |

**`health/postgres_test.go`** - 3 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Constructor | 2 | NewPostgresChecker, Name |
| Error Handling | 1 | Nil database |

**`database/pgx_test.go`** - 7 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Config Builder | 4 | Connection fields, defaults, application_name, sslmode fallback |
| NewPgxPool | 1 | Ping failure returns wrapped error, no pool leaked |
| Options | 2 | WithPoolSize, option overrides defaults |

**`health/pgx_test.go`** - 4 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Constructor | 2 | NewPgxChecker, Name |
| Error Handling | 2 | Nil pool; ping failure reports unhealthy with latency |

**`health/consumer_test.go`** - 2 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Constructor | 1 | NewConsumerChecker, Name |
| Check | 1 | Nil provider, consuming, consumption stopped |

**`health/redis_test.go`** - 3 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Constructor | 2 | NewRedisChecker, Name |
| Error Handling | 1 | Nil client |

**`health/minio_test.go`** - 4 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Constructor | 2 | NewMinIOChecker, Name |
| Error Handling | 2 | Nil client with/without bucket |

**`queue/publisher_test.go`** - 13 tests (fake SQS client)

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Publish | 6 | Body and correlation attribute, context correlation ID, marshal and send failures, after Close, racing Close |
| Queue Check | 3 | verifyQueue reachable/missing and its ARN, deadline for a deadline-less caller, stalled endpoint |
| Helpers | 3 | MaxRetries, seconds rounding, queueName |
| Close | 1 | Idempotent close behavior |

**`queue/consumer_test.go`** - 28 tests (fake SQS client)

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Delivery | 2 | deliveryFrom fields, missing attributes |
| Retry Delay | 3 | Indexed by attempt not receive count, ceiling clamp, no ladder |
| Jitter and Backoff | 4 | jittered bounds, disabled cases, clamping; receive backoff growth and cap |
| Panic Recovery | 2 | invokeHandler converts panics, passes results through |
| Settling | 8 | Delete, DLQ quarantine, correlation IDs in failure logs, failed DLQ send keeps the message, ladder visibility, no ladder, shutdown hand-back, shutdown delete |
| Consume | 6 | Dispatch and drain, batch never above free slots, short batch releases slots, already consuming, Close interrupts the long poll, failed receives retried |
| Lifecycle | 3 | Idempotent Close, ConsumptionError states, Consume after Close |

**`queue/permanent_test.go`** - 11 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Permanent | 7 | nil handling, errors.Is matching, wrapping, Unwrap |
| WithAttempt | 4 | nil handling, Unwrap, AttemptOf, never matches ErrPermanent |

**`queue/integration_test.go`** - 6 tests (LocalStack SQS via testcontainers)

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| Happy Path | 1 | Publish/consume, correlation ID propagation, delete on success |
| Startup | 1 | Constructors reject a missing queue or DLQ, and a DLQ that is the source queue |
| DLQ | 1 | Permanent error quarantined once, source deleted |
| Ladder | 1 | First step used despite a prior receive |
| Shutdown | 1 | Message visible again immediately |
| Concurrency | 1 | Parallel handlers reach configured concurrency |

Integration tests are skipped with `-short`, and when Docker is unavailable
outside CI; with `CI` set they fail instead.

**`config/sqs_test.go`** - 10 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| RetryDelays | 3 | Defaults, parsing, panic cases incl. the 11h ceiling |
| WithDefaults | 2 | Zero-value normalization, explicit values kept |
| NewSQSConfig | 5 | Defaults, fields from env, invalid values, visibility bounds, endpoint outside development |

**`config/helpers_test.go`** - 2 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| GetEnvBool | 2 | Accepted forms, defaults, trimming (12 sub-tests); panics for yes/no/on/off/t/f |

**`middleware/permission_test.go`** - 15 tests

| Category | Tests | Coverage |
| -------- | ----- | -------- |
| HasPermission | 19 | Hierarchical levels, fail-safe for invalid levels |
| ValidLevel | 9 | Valid/invalid level strings |
| RequirePermission | 9 | No scopes, invalid format, all permission levels |
| Panic Handling | 4 | Invalid level causes panic at startup |
| Constants | 1 | Level constant values |
| Response Details | 1 | Forbidden response includes resource/required/have |

## Key Testing Patterns

**Mock Checker**: Function fields allow per-test behavior customization

```go
checker := &mockChecker{
    name:   "db",
    result: CheckResult{Status: StatusHealthy, Latency: "1ms"},
}
```

**HTTP Testing**: Uses `httptest.ResponseRecorder` with Gin router

```go
w := httptest.NewRecorder()
req, _ := http.NewRequest(http.MethodGet, "/health", nil)
router.ServeHTTP(w, req)
```

**Table-driven tests**: Multiple scenarios with `tests := []struct{...}`

**Concurrency**: Goroutines + channels for thread-safety verification

## Contributing Tests

1. Follow naming: `Test<FunctionName>_<Scenario>`
2. Organize by function with section markers
3. Use table-driven tests for multiple scenarios
4. Account for JWT second precision in timing tests
5. Clean up resources with `defer` or `t.Cleanup()`
6. Verify: `go test -cover ./...`
