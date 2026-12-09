# config

Configuration management with validation and environment variable helpers.

## Usage

```go
import "github.com/GunarsK-portfolio/portfolio-common/config"

// Service configuration
cfg := config.NewServiceConfig("8080")

// Database configuration
dbCfg := config.NewDatabaseConfig()

// Environment helpers
value := config.GetEnv("KEY", "default")
required := config.GetEnvRequired("KEY")
boolVal := config.GetEnvBool("FEATURE_FLAG", false)
intVal := config.GetEnvInt("PORT", 8080)
```

### Boolean values

`GetEnvBool` and the boolean configuration variables accept case-insensitive
`true`, `false`, `1`, or `0` (surrounding whitespace ignored). Empty or
whitespace-only values keep the default. Anything else (e.g. `yes`, `on`,
`t`) panics at startup instead of silently reading as false.

## Configuration Types

- `ServiceConfig` - Port, environment, allowed origins
- `DatabaseConfig` - PostgreSQL connection settings
- `JWTConfig` - JWT secret and expiration
- `RedisConfig` - Redis connection settings
- `S3Config` - S3 storage settings
- `SQSConfig` - SQS queue, retry ladder and consumer settings
- `CookieConfig` - httpOnly cookie settings for authentication

## Environment Variables

### ServiceConfig

- `PORT` - Server port (default from constructor)
- `ENVIRONMENT` - development, staging, production
- `ALLOWED_ORIGINS` - CORS origins (required, comma-separated)

### DatabaseConfig

- `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` - Required
- `DB_SSLMODE` - Optional (disable, require, verify-ca, verify-full)

### RedisConfig

- `REDIS_HOST`, `REDIS_PORT` - Required
- Optional: `REDIS_PASSWORD`, `REDIS_TLS` (default false)

### S3Config

- `S3_ENDPOINT` - Storage endpoint URL (required)
- `S3_BUCKET` - The one bucket holding every file type (required)
- `S3_ACCESS_KEY`, `S3_SECRET_KEY` - Both or neither; omit to use AWS IAM role credentials
- `S3_USE_SSL` - Optional (default false)

### SQSConfig

- `SQS_QUEUE_URL`, `SQS_DLQ_URL`, `SQS_REGION` - Required
- Optional: `SQS_ENDPOINT`, `SQS_RETRY_DELAYS`, `SQS_RETRY_JITTER`,
  `SQS_MAX_MESSAGES`, `SQS_WAIT_TIME_SECONDS`, `SQS_VISIBILITY_TIMEOUT`,
  `SQS_CONSUMER_CONCURRENCY`

See the `queue` package README for defaults, credentials and limits.

### CookieConfig

- `COOKIE_DOMAIN` - Cookie domain (e.g., ".example.com" for prod, "" for local)
- `COOKIE_SECURE` - true for HTTPS only (default: false)
- `COOKIE_SAMESITE` - Strict, Lax, or None (default: Lax)
- `COOKIE_PATH` - Access token cookie path (default: "/")
- `COOKIE_REFRESH_PATH` - Refresh token cookie path (default: "/"). Must match
  the refresh endpoint URL as seen by the browser (e.g., "/auth/v1/refresh" for
  dev, "/api/v1/auth/refresh" for prod)
