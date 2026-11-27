package database

import (
	"os"
	"testing"
	"time"
)

func TestParseEnvInt(t *testing.T) {
	key := "TEST_ENV_INT_KEY"
	defer os.Unsetenv(key)

	// Case 1: Unset key -> default
	os.Unsetenv(key)
	if val := parseEnvInt(key, 5, 1); val != 5 {
		t.Fatalf("expected 5 for unset key, got %d", val)
	}

	// Case 2: Valid integer above min
	os.Setenv(key, "10")
	if val := parseEnvInt(key, 5, 1); val != 10 {
		t.Fatalf("expected 10, got %d", val)
	}

	// Case 3: Zero when minVal is 0
	os.Setenv(key, "0")
	if val := parseEnvInt(key, 2, 0); val != 0 {
		t.Fatalf("expected 0, got %d", val)
	}

	// Case 4: Value below minVal -> fallback to default
	os.Setenv(key, "0")
	if val := parseEnvInt(key, 5, 1); val != 5 {
		t.Fatalf("expected 5 for value below min, got %d", val)
	}

	// Case 5: Invalid string -> default
	os.Setenv(key, "not-a-number")
	if val := parseEnvInt(key, 5, 1); val != 5 {
		t.Fatalf("expected 5 for invalid string, got %d", val)
	}
}

func TestParseEnvDuration(t *testing.T) {
	key := "TEST_ENV_DURATION_KEY"
	defer os.Unsetenv(key)

	// Case 1: Unset key -> default
	os.Unsetenv(key)
	if val := parseEnvDuration(key, 5*time.Minute); val != 5*time.Minute {
		t.Fatalf("expected 5m for unset key, got %v", val)
	}

	// Case 2: Valid duration
	os.Setenv(key, "10m")
	if val := parseEnvDuration(key, 5*time.Minute); val != 10*time.Minute {
		t.Fatalf("expected 10m, got %v", val)
	}

	// Case 3: Zero or negative -> default
	os.Setenv(key, "0s")
	if val := parseEnvDuration(key, 5*time.Minute); val != 5*time.Minute {
		t.Fatalf("expected 5m for 0s duration, got %v", val)
	}

	// Case 4: Invalid format -> default
	os.Setenv(key, "invalid-duration")
	if val := parseEnvDuration(key, 5*time.Minute); val != 5*time.Minute {
		t.Fatalf("expected 5m for invalid duration, got %v", val)
	}
}
