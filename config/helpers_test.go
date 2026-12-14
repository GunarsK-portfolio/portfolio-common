package config

import (
	"os"
	"strings"
	"testing"
)

// assertPanicNames runs fn and fails unless it panics with a message naming want.
func assertPanicNames(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("no panic, want one naming %s", want)
		}
		if msg, ok := r.(string); !ok || !strings.Contains(msg, want) {
			t.Errorf("panic = %v, want it to name %s", r, want)
		}
	}()
	fn()
}

// =============================================================================
// GetEnvBool Tests
// =============================================================================

func TestGetEnvBool(t *testing.T) {
	tests := []struct {
		name         string
		value        string
		set          bool
		defaultValue bool
		expected     bool
	}{
		{"unset returns default true", "", false, true, true},
		{"unset returns default false", "", false, false, false},
		{"empty returns default", "", true, true, true},
		{"whitespace only returns default", "   ", true, true, true},
		{"lowercase true", "true", true, false, true},
		{"uppercase TRUE", "TRUE", true, false, true},
		{"mixed case True", "True", true, false, true},
		{"one", "1", true, false, true},
		{"surrounding whitespace trimmed", " true ", true, false, true},
		{"lowercase false", "false", true, true, false},
		{"uppercase FALSE", "FALSE", true, true, false},
		{"zero", "0", true, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Setenv first so the shell's value is restored after the test.
			t.Setenv("TEST_BOOL_VAR", tt.value)
			if !tt.set {
				if err := os.Unsetenv("TEST_BOOL_VAR"); err != nil {
					t.Fatalf("unset TEST_BOOL_VAR: %v", err)
				}
			}

			if got := GetEnvBool("TEST_BOOL_VAR", tt.defaultValue); got != tt.expected {
				t.Errorf("GetEnvBool(%q, %v) = %v, want %v", tt.value, tt.defaultValue, got, tt.expected)
			}
		})
	}
}

func TestGetEnvBool_InvalidValuesPanic(t *testing.T) {
	// strconv.ParseBool's single-letter t/f forms are deliberately rejected.
	for _, value := range []string{"yes", "no", "on", "off", "t", "f", "2"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("TEST_BOOL_VAR", value)

			assertPanicNames(t, "TEST_BOOL_VAR", func() { GetEnvBool("TEST_BOOL_VAR", false) })
		})
	}
}
