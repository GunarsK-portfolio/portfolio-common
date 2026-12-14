package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
)

// SQS ceilings; the retry cap stops an hour short since visibility counts from ReceiveMessage.
const (
	MaxVisibilityTimeout = 12 * time.Hour
	MaxRetryDelay        = 11 * time.Hour
)

// Default values for optional SQS settings.
const (
	DefaultMaxNumberOfMessages = 1
	DefaultWaitTimeSeconds     = 20
	DefaultVisibilityTimeout   = 30 * time.Second
	DefaultConsumerConcurrency = 1
)

// SQSConfig holds SQS queue configuration.
type SQSConfig struct {
	QueueURL string `validate:"required,url"`
	DLQURL   string `validate:"required,url"`
	Region   string `validate:"required"`

	// Endpoint overrides the AWS endpoint for LocalStack; development only.
	Endpoint string

	// RetryDelays is the retry ladder, applied as visibility timeout and indexed by the handler's attempt.
	RetryDelays []time.Duration

	// RetryJitter randomly shortens each retry delay by up to this fraction (0 to 1); 0 disables it.
	RetryJitter float64 `validate:"min=0,max=1"`

	// MaxNumberOfMessages is the receive batch size; SQS caps it at 10.
	MaxNumberOfMessages int `validate:"omitempty,min=1,max=10"`

	// WaitTimeSeconds is the long-poll wait; SQS caps it at 20.
	WaitTimeSeconds int `validate:"min=0,max=20"`

	// VisibilityTimeout hides a received message; it must exceed the handler timeout since SQS resets it per receive.
	VisibilityTimeout time.Duration

	// ConsumerConcurrency is the number of messages Consume processes in parallel.
	ConsumerConcurrency int `validate:"omitempty,min=1"`
}

// WithDefaults returns a copy with zero-valued optional fields replaced by their defaults.
func (c SQSConfig) WithDefaults() SQSConfig {
	if c.MaxNumberOfMessages <= 0 {
		c.MaxNumberOfMessages = DefaultMaxNumberOfMessages
	}
	if c.WaitTimeSeconds <= 0 {
		c.WaitTimeSeconds = DefaultWaitTimeSeconds
	}
	if c.VisibilityTimeout <= 0 {
		c.VisibilityTimeout = DefaultVisibilityTimeout
	}
	if c.ConsumerConcurrency <= 0 {
		c.ConsumerConcurrency = DefaultConsumerConcurrency
	}
	return c
}

// defaultRetryDelays is the retry ladder used when SQS_RETRY_DELAYS is unset.
var defaultRetryDelays = []time.Duration{
	1 * time.Minute,  // Transient network issues
	5 * time.Minute,  // Service temporarily unavailable
	30 * time.Minute, // Longer outage
	2 * time.Hour,    // Extended issue
	11 * time.Hour,   // Major outage, last retry before permanent failure
}

// DefaultRetryDelays returns a copy of the default retry delays
func DefaultRetryDelays() []time.Duration {
	return append([]time.Duration(nil), defaultRetryDelays...)
}

// NewSQSConfig loads SQS configuration from environment variables, exiting when one is missing and panicking when invalid.
func NewSQSConfig() SQSConfig {
	cfg := SQSConfig{
		QueueURL:    GetEnvRequired("SQS_QUEUE_URL"),
		DLQURL:      GetEnvRequired("SQS_DLQ_URL"),
		Region:      strings.TrimSpace(GetEnvRequired("SQS_REGION")),
		Endpoint:    GetEnv("SQS_ENDPOINT", ""),
		RetryDelays: parseRetryDelays(GetEnv("SQS_RETRY_DELAYS", "")),
		RetryJitter: parsedEnv("SQS_RETRY_JITTER", 0, func(s string) (float64, error) {
			return strconv.ParseFloat(s, 64)
		}),
		MaxNumberOfMessages: parsedEnv("SQS_MAX_MESSAGES", DefaultMaxNumberOfMessages, strconv.Atoi),
		WaitTimeSeconds:     parsedEnv("SQS_WAIT_TIME_SECONDS", DefaultWaitTimeSeconds, strconv.Atoi),
		VisibilityTimeout:   parsedEnv("SQS_VISIBILITY_TIMEOUT", DefaultVisibilityTimeout, time.ParseDuration),
		ConsumerConcurrency: parsedEnv("SQS_CONSUMER_CONCURRENCY", DefaultConsumerConcurrency, strconv.Atoi),
	}

	validate := validator.New()
	if err := validate.Struct(cfg); err != nil {
		panic(fmt.Sprintf("Invalid SQS configuration: %v", err))
	}
	if cfg.VisibilityTimeout <= 0 || cfg.VisibilityTimeout > MaxVisibilityTimeout {
		panic(fmt.Sprintf("SQS_VISIBILITY_TIMEOUT (%s) must be greater than 0 and at most %s",
			cfg.VisibilityTimeout, MaxVisibilityTimeout))
	}
	// A stray LocalStack endpoint would redirect deployed traffic away from AWS.
	if cfg.Endpoint != "" && GetEnv("ENVIRONMENT", "development") != "development" {
		panic("SQS_ENDPOINT is only allowed when ENVIRONMENT is development")
	}

	return cfg
}

// parseRetryDelays parses comma-separated durations ("5s,30s,5m"), each at most MaxRetryDelay.
func parseRetryDelays(s string) []time.Duration {
	parts := splitList(s)
	delays := make([]time.Duration, 0, len(parts))

	for _, part := range parts {
		d, err := time.ParseDuration(part)
		if err != nil {
			panic(fmt.Sprintf("Invalid retry delay %q: %v", part, err))
		}
		if d <= 0 {
			panic(fmt.Sprintf("Retry delay must be positive, got %q", part))
		}
		if d > MaxRetryDelay {
			panic(fmt.Sprintf("Retry delay must be at most %s, got %q", MaxRetryDelay, part))
		}
		delays = append(delays, d)
	}

	if len(delays) == 0 {
		return DefaultRetryDelays()
	}

	return delays
}
