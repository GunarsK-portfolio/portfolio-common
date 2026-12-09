package config

import (
	"testing"
	"time"
)

func TestDefaultRetryDelays(t *testing.T) {
	delays := DefaultRetryDelays()

	if len(delays) != 5 {
		t.Errorf("DefaultRetryDelays() returned %d delays, want 5", len(delays))
	}

	expected := []time.Duration{
		1 * time.Minute,
		5 * time.Minute,
		30 * time.Minute,
		2 * time.Hour,
		11 * time.Hour,
	}

	for i, want := range expected {
		if delays[i] != want {
			t.Errorf("DefaultRetryDelays()[%d] = %v, want %v", i, delays[i], want)
		}
	}

	delays[0] = 999 * time.Hour
	newDelays := DefaultRetryDelays()
	if newDelays[0] == 999*time.Hour {
		t.Error("DefaultRetryDelays() should return a copy, not the original slice")
	}
}

func TestParseRetryDelays(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantLen  int
		wantVals []time.Duration
	}{
		{
			name:    "empty string returns defaults",
			input:   "",
			wantLen: 5,
		},
		{
			name:     "single duration",
			input:    "30s",
			wantLen:  1,
			wantVals: []time.Duration{30 * time.Second},
		},
		{
			name:     "multiple durations",
			input:    "1m,5m,30m",
			wantLen:  3,
			wantVals: []time.Duration{1 * time.Minute, 5 * time.Minute, 30 * time.Minute},
		},
		{
			name:     "with spaces",
			input:    "1m, 5m, 30m",
			wantLen:  3,
			wantVals: []time.Duration{1 * time.Minute, 5 * time.Minute, 30 * time.Minute},
		},
		{
			name:     "hours up to the ceiling",
			input:    "1h,2h,11h",
			wantLen:  3,
			wantVals: []time.Duration{1 * time.Hour, 2 * time.Hour, 11 * time.Hour},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			delays := parseRetryDelays(tt.input)

			if len(delays) != tt.wantLen {
				t.Errorf("parseRetryDelays(%q) returned %d delays, want %d", tt.input, len(delays), tt.wantLen)
				return
			}

			if tt.wantVals != nil {
				for i, want := range tt.wantVals {
					if delays[i] != want {
						t.Errorf("parseRetryDelays(%q)[%d] = %v, want %v", tt.input, i, delays[i], want)
					}
				}
			}
		})
	}
}

func TestParseRetryDelays_Panics(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"invalid duration format", "invalid", `"invalid"`},
		{"negative duration", "-5m", `"-5m"`},
		{"zero duration", "0s", `"0s"`},
		// 12h is the SQS ceiling from receipt, unreachable once a handler has run.
		{"delay above the retry ceiling", "1m,12h", `"12h"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertPanicNames(t, tt.want, func() { parseRetryDelays(tt.input) })
		})
	}
}

func TestWithDefaults_FillsZeroValues(t *testing.T) {
	cfg := SQSConfig{}.WithDefaults()

	if cfg.MaxNumberOfMessages != 1 {
		t.Errorf("MaxNumberOfMessages = %d, want 1", cfg.MaxNumberOfMessages)
	}
	if cfg.WaitTimeSeconds != 20 {
		t.Errorf("WaitTimeSeconds = %d, want 20", cfg.WaitTimeSeconds)
	}
	if cfg.VisibilityTimeout != 30*time.Second {
		t.Errorf("VisibilityTimeout = %v, want 30s", cfg.VisibilityTimeout)
	}
	if cfg.ConsumerConcurrency != 1 {
		t.Errorf("ConsumerConcurrency = %d, want 1", cfg.ConsumerConcurrency)
	}
}

func TestWithDefaults_KeepsExplicitValues(t *testing.T) {
	cfg := SQSConfig{
		MaxNumberOfMessages: 10,
		WaitTimeSeconds:     5,
		VisibilityTimeout:   6 * time.Minute,
		ConsumerConcurrency: 4,
	}.WithDefaults()

	if cfg.MaxNumberOfMessages != 10 {
		t.Errorf("MaxNumberOfMessages = %d, want 10", cfg.MaxNumberOfMessages)
	}
	if cfg.WaitTimeSeconds != 5 {
		t.Errorf("WaitTimeSeconds = %d, want 5", cfg.WaitTimeSeconds)
	}
	if cfg.VisibilityTimeout != 6*time.Minute {
		t.Errorf("VisibilityTimeout = %v, want 6m", cfg.VisibilityTimeout)
	}
	if cfg.ConsumerConcurrency != 4 {
		t.Errorf("ConsumerConcurrency = %d, want 4", cfg.ConsumerConcurrency)
	}
}

// setBaseSQSEnv sets the required variables and blanks the optional ones, so the shell's environment cannot leak in.
func setBaseSQSEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("SQS_QUEUE_URL", "http://sqs.local/000000000000/base_queue")
	t.Setenv("SQS_DLQ_URL", "http://sqs.local/000000000000/base_queue_dlq")
	t.Setenv("SQS_REGION", "eu-west-1")
	for _, key := range []string{
		"SQS_ENDPOINT", "SQS_RETRY_DELAYS", "SQS_RETRY_JITTER", "SQS_MAX_MESSAGES",
		"SQS_WAIT_TIME_SECONDS", "SQS_VISIBILITY_TIMEOUT", "SQS_CONSUMER_CONCURRENCY",
	} {
		t.Setenv(key, "")
	}
}

func TestNewSQSConfig_Defaults(t *testing.T) {
	setBaseSQSEnv(t)

	cfg := NewSQSConfig()

	if cfg.Endpoint != "" {
		t.Errorf("Endpoint = %q, want empty", cfg.Endpoint)
	}
	if len(cfg.RetryDelays) != 5 {
		t.Errorf("RetryDelays = %v, want the 5 defaults", cfg.RetryDelays)
	}
	if cfg.RetryJitter != 0 {
		t.Errorf("RetryJitter = %v, want 0", cfg.RetryJitter)
	}
	if cfg.MaxNumberOfMessages != 1 {
		t.Errorf("MaxNumberOfMessages = %d, want 1", cfg.MaxNumberOfMessages)
	}
	if cfg.WaitTimeSeconds != 20 {
		t.Errorf("WaitTimeSeconds = %d, want 20", cfg.WaitTimeSeconds)
	}
	if cfg.VisibilityTimeout != 30*time.Second {
		t.Errorf("VisibilityTimeout = %v, want 30s", cfg.VisibilityTimeout)
	}
	if cfg.ConsumerConcurrency != 1 {
		t.Errorf("ConsumerConcurrency = %d, want 1", cfg.ConsumerConcurrency)
	}
}

func TestNewSQSConfig_FieldsFromEnv(t *testing.T) {
	setBaseSQSEnv(t)
	t.Setenv("SQS_ENDPOINT", "http://localstack:4566")
	t.Setenv("SQS_RETRY_DELAYS", "30s,2m,10m")
	t.Setenv("SQS_RETRY_JITTER", "0.25")
	t.Setenv("SQS_MAX_MESSAGES", "5")
	t.Setenv("SQS_WAIT_TIME_SECONDS", "10")
	t.Setenv("SQS_VISIBILITY_TIMEOUT", "6m")
	t.Setenv("SQS_CONSUMER_CONCURRENCY", "4")

	cfg := NewSQSConfig()

	if cfg.Endpoint != "http://localstack:4566" {
		t.Errorf("Endpoint = %q, want the LocalStack endpoint", cfg.Endpoint)
	}
	if len(cfg.RetryDelays) != 3 || cfg.RetryDelays[2] != 10*time.Minute {
		t.Errorf("RetryDelays = %v, want [30s 2m 10m]", cfg.RetryDelays)
	}
	if cfg.RetryJitter != 0.25 {
		t.Errorf("RetryJitter = %v, want 0.25", cfg.RetryJitter)
	}
	if cfg.MaxNumberOfMessages != 5 {
		t.Errorf("MaxNumberOfMessages = %d, want 5", cfg.MaxNumberOfMessages)
	}
	if cfg.WaitTimeSeconds != 10 {
		t.Errorf("WaitTimeSeconds = %d, want 10", cfg.WaitTimeSeconds)
	}
	if cfg.VisibilityTimeout != 6*time.Minute {
		t.Errorf("VisibilityTimeout = %v, want 6m", cfg.VisibilityTimeout)
	}
	if cfg.ConsumerConcurrency != 4 {
		t.Errorf("ConsumerConcurrency = %d, want 4", cfg.ConsumerConcurrency)
	}
}

func TestNewSQSConfig_InvalidValuesPanic(t *testing.T) {
	tests := []struct {
		name        string
		envVar      string
		value       string
		wantInPanic string
	}{
		{"queue url is not a url", "SQS_QUEUE_URL", "emails", "QueueURL"},
		{"whitespace-only region", "SQS_REGION", "   ", "Region"},
		{"jitter above one", "SQS_RETRY_JITTER", "1.5", "RetryJitter"},
		{"batch size above the SQS cap", "SQS_MAX_MESSAGES", "11", "MaxNumberOfMessages"},
		{"long poll above the SQS cap", "SQS_WAIT_TIME_SECONDS", "21", "WaitTimeSeconds"},
		{"negative concurrency", "SQS_CONSUMER_CONCURRENCY", "-1", "ConsumerConcurrency"},
		{"non-numeric batch size", "SQS_MAX_MESSAGES", "ten", "SQS_MAX_MESSAGES"},
		{"non-numeric long poll", "SQS_WAIT_TIME_SECONDS", "20s", "SQS_WAIT_TIME_SECONDS"},
		{"visibility without a unit", "SQS_VISIBILITY_TIMEOUT", "90", "SQS_VISIBILITY_TIMEOUT"},
		{"non-numeric concurrency", "SQS_CONSUMER_CONCURRENCY", "four", "SQS_CONSUMER_CONCURRENCY"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBaseSQSEnv(t)
			t.Setenv(tt.envVar, tt.value)

			assertPanicNames(t, tt.wantInPanic, func() { NewSQSConfig() })
		})
	}
}

func TestNewSQSConfig_VisibilityTimeoutBounds(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		wantPanic bool
	}{
		{"at the SQS ceiling", "12h", false},
		{"above the SQS ceiling", "12h1s", true},
		{"zero", "0s", true},
		{"negative", "-1s", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBaseSQSEnv(t)
			t.Setenv("SQS_VISIBILITY_TIMEOUT", tt.value)

			if tt.wantPanic {
				assertPanicNames(t, "SQS_VISIBILITY_TIMEOUT", func() { NewSQSConfig() })
				return
			}
			NewSQSConfig()
		})
	}
}

func TestNewSQSConfig_EndpointOutsideDevelopmentPanics(t *testing.T) {
	tests := []struct {
		environment string
		wantPanic   bool
	}{
		{"development", false},
		{"staging", true},
		{"production", true},
	}

	for _, tt := range tests {
		t.Run(tt.environment, func(t *testing.T) {
			setBaseSQSEnv(t)
			t.Setenv("ENVIRONMENT", tt.environment)
			t.Setenv("SQS_ENDPOINT", "http://localstack:4566")

			if tt.wantPanic {
				assertPanicNames(t, "SQS_ENDPOINT", func() { NewSQSConfig() })
				return
			}
			NewSQSConfig()
		})
	}
}
