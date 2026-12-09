# Portfolio Common

![CI](https://github.com/GunarsK-portfolio/portfolio-common/workflows/CI/badge.svg)
[![Go Report Card](https://goreportcard.com/badge/github.com/GunarsK-portfolio/portfolio-common)](https://goreportcard.com/report/github.com/GunarsK-portfolio/portfolio-common)
[![codecov](https://codecov.io/gh/GunarsK-portfolio/portfolio-common/graph/badge.svg)](https://codecov.io/gh/GunarsK-portfolio/portfolio-common)
[![CodeRabbit](https://img.shields.io/coderabbit/prs/github/GunarsK-portfolio/portfolio-common?label=CodeRabbit&color=2ea44f)](https://coderabbit.ai)

Shared Go package for common code across portfolio microservices.

## Prerequisites

- Go 1.27.5+
- Node.js 22+ and npm 11.10+

## Packages

| Package | Description |
| ------- | ----------- |
| [config](config/) | Configuration management and environment helpers |
| [database](database/) | PostgreSQL connection with GORM |
| [jwt](jwt/) | Local JWT validation and generation |
| [middleware](middleware/) | Auth and security middleware for Gin |
| [models](models/) | Shared GORM database models |
| [audit](audit/) | Security event logging |
| [repository](repository/) | Shared repository implementations |
| [handlers](handlers/) | Common HTTP handler utilities |
| [logger](logger/) | Structured logging with slog |
| [metrics](metrics/) | Prometheus metrics collection |
| [server](server/) | HTTP server with graceful shutdown |
| [utils](utils/) | Common utility functions |
| [queue](queue/) | SQS publish/consume with a retry ladder and DLQ quarantine |
| [health](health/) | Dependency health checking |

## Quick Start

```go
import (
    "log"
    "strconv"
    "time"

    "github.com/GunarsK-portfolio/portfolio-common/config"
    "github.com/GunarsK-portfolio/portfolio-common/database"
    "github.com/GunarsK-portfolio/portfolio-common/health"
    "github.com/GunarsK-portfolio/portfolio-common/jwt"
    "github.com/GunarsK-portfolio/portfolio-common/middleware"
)

// Database
dbCfg := config.NewDatabaseConfig()
db, err := database.Connect(database.PostgresConfig{
    Host:     dbCfg.Host,
    Port:     strconv.Itoa(dbCfg.Port),
    User:     dbCfg.User,
    Password: dbCfg.Password,
    DBName:   dbCfg.Name,
    SSLMode:  dbCfg.SSLMode,
})
if err != nil {
    log.Fatal(err)
}
defer database.CloseDB(db)

// Auth middleware
jwtService, err := jwt.NewValidatorOnly(config.GetEnvRequired("JWT_SECRET"))
if err != nil {
    log.Fatal(err)
}
authMiddleware := middleware.NewAuthMiddleware(jwtService)

// Health checks
healthAgg := health.NewAggregator(3 * time.Second)
healthAgg.Register(health.NewPostgresChecker(db))
router.GET("/health", healthAgg.Handler())
```

## Development

```bash
task ci:all              # Install tools, format, tidy, vet, then ci:checks
task ci:checks           # Run the CI checks in parallel
task ci:fix              # Auto-fix formatting, go.mod and Markdown
task test                # Run tests
task lint                # Run linter
task format              # Format code
```

## Services Using This Module

- `admin-api` - Admin dashboard backend
- `auth-service` - Authentication and sessions
- `files-api` - File upload/download with MinIO
- `messaging-api` - Contact form and message queue
- `messaging-service` - Email delivery worker
- `public-api` - Public read-only portfolio data

## Version

See [CHANGELOG.md](CHANGELOG.md) for each release's changes and migration
guides.

## License

[MIT](LICENSE)
