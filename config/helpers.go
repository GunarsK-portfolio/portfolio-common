package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

// GetEnv returns environment variable value or default if not set
func GetEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// GetEnvRequired returns environment variable value or exits the process if not set
func GetEnvRequired(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("Required environment variable %s is not set", key)
	}
	return value
}

// splitList splits a comma-separated value, dropping blank entries.
func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	list := make([]string, 0, len(parts))
	for _, entry := range parts {
		if trimmed := strings.TrimSpace(entry); trimmed != "" {
			list = append(list, trimmed)
		}
	}
	return list
}

// GetEnvBool returns environment variable as boolean (true/false/1/0) or default if not set; any other value panics.
func GetEnvBool(key string, defaultValue bool) bool {
	return parsedEnv(key, defaultValue, parseBool)
}

// parseBool accepts case-insensitive true/false/1/0, narrower than strconv.ParseBool to shrink the typo surface.
func parseBool(val string) (bool, error) {
	switch strings.ToLower(val) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	return false, errors.New("accepted: true, false, 1, 0")
}

// GetEnvInt returns environment variable as integer or default if not set
func GetEnvInt(key string, defaultValue int) int {
	val := GetEnv(key, "")
	if val == "" {
		return defaultValue
	}
	intVal, err := strconv.Atoi(val)
	if err != nil {
		log.Printf("Warning: invalid integer value for %s, using default %d", key, defaultValue)
		return defaultValue
	}
	return intVal
}

// GetEnvInt64 returns environment variable as int64 or default if not set
func GetEnvInt64(key string, defaultValue int64) int64 {
	val := GetEnv(key, "")
	if val == "" {
		return defaultValue
	}
	intVal, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		log.Printf("Warning: invalid int64 value for %s, using default %d", key, defaultValue)
		return defaultValue
	}
	return intVal
}

// GetEnvDuration returns environment variable as time.Duration or default if not set.
// Expected format: Go duration strings (e.g., "15m", "1h30m", "24h", "168h").
// See https://pkg.go.dev/time#ParseDuration for full format specification.
func GetEnvDuration(key string, defaultValue time.Duration) time.Duration {
	val := GetEnv(key, "")
	if val == "" {
		return defaultValue
	}
	duration, err := time.ParseDuration(val)
	if err != nil {
		log.Printf("Warning: invalid duration value for %s, using default %v", key, defaultValue)
		return defaultValue
	}
	return duration
}

// parsedEnv parses key, defaulting when unset or blank and panicking when unparseable.
func parsedEnv[T any](key string, defaultValue T, parse func(string) (T, error)) T {
	val := strings.TrimSpace(GetEnv(key, ""))
	if val == "" {
		return defaultValue
	}
	parsed, err := parse(val)
	if err != nil {
		panic(fmt.Sprintf("Invalid value for %s: %q (%v)", key, val, err))
	}
	return parsed
}
