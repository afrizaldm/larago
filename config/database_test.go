package config

import (
	"os"
	"testing"
	"time"
)

func TestParsePoolSizeFallsBackToDefault(t *testing.T) {
	cases := map[string]int{
		"":      DefaultMaxOpenConns,
		"  ":    DefaultMaxOpenConns,
		"-5":    DefaultMaxOpenConns,
		"0":     DefaultMaxOpenConns,
		"abc":   DefaultMaxOpenConns,
		"7":     7,
		" 12  ": 12,
	}

	for raw, want := range cases {
		if got := parsePoolSize(raw, DefaultMaxOpenConns); got != want {
			t.Errorf("parsePoolSize(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestParseLifetimeFallsBackToDefault(t *testing.T) {
	cases := map[string]time.Duration{
		"":      DefaultConnMaxLifetime,
		"-5m":   DefaultConnMaxLifetime,
		"abc":   DefaultConnMaxLifetime,
		"1h":    time.Hour,
		"0":     0,
		"2h30m": 2*time.Hour + 30*time.Minute,
	}

	for raw, want := range cases {
		if got := parseLifetime(raw); got != want {
			t.Errorf("parseLifetime(%q) = %s, want %s", raw, got, want)
		}
	}
}

func TestDatabaseConfigHasNoCredentialDefaults(t *testing.T) {
	for _, key := range []string{"DB_HOST", "DB_PORT", "DB_DATABASE", "DB_USERNAME", "DB_PASSWORD"} {
		t.Setenv(key, "")
	}
	t.Setenv("DB_CONNECTION", "mysql")

	Reset()
	t.Cleanup(Reset)

	db := DatabaseInstance()
	if db.DB_HOST != "" || db.DB_PORT != "" || db.DB_DATABASE != "" || db.DB_USERNAME != "" || db.DB_PASSWORD != "" {
		t.Fatalf("DB_* must have no defaults, got host=%q port=%q database=%q username=%q password=%q",
			db.DB_HOST, db.DB_PORT, db.DB_DATABASE, db.DB_USERNAME, db.DB_PASSWORD)
	}
}

func TestDatabaseConnectionUsesLookupEnv(t *testing.T) {
	previous, had := os.LookupEnv("DB_CONNECTION")
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("DB_CONNECTION", previous)
		} else {
			_ = os.Unsetenv("DB_CONNECTION")
		}
		Reset()
	})

	if err := os.Unsetenv("DB_CONNECTION"); err != nil {
		t.Fatal(err)
	}
	Reset()
	if got := DatabaseInstance().DB_CONNECTION; got != "sqlite" {
		t.Fatalf("unset DB_CONNECTION should default to sqlite, got %q", got)
	}

	if err := os.Setenv("DB_CONNECTION", ""); err != nil {
		t.Fatal(err)
	}
	Reset()
	if got := DatabaseInstance().DB_CONNECTION; got != "" {
		t.Fatalf("empty DB_CONNECTION must not fall back to sqlite, got %q", got)
	}
}

func TestDatabaseConfigDefaults(t *testing.T) {
	t.Setenv("DB_MAX_OPEN_CONNS", "")
	t.Setenv("DB_MAX_IDLE_CONNS", "")
	t.Setenv("DB_CONN_MAX_LIFETIME", "")
	t.Setenv("DB_SSLMODE", "")
	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", "database.sqlite")

	Reset()
	t.Cleanup(Reset)

	db := DatabaseInstance()
	if db.DB_MAX_OPEN_CONNS != DefaultMaxOpenConns {
		t.Errorf("DB_MAX_OPEN_CONNS = %d, want %d", db.DB_MAX_OPEN_CONNS, DefaultMaxOpenConns)
	}
	if db.DB_MAX_IDLE_CONNS != DefaultMaxIdleConns {
		t.Errorf("DB_MAX_IDLE_CONNS = %d, want %d", db.DB_MAX_IDLE_CONNS, DefaultMaxIdleConns)
	}
	if db.DB_CONN_MAX_LIFETIME != DefaultConnMaxLifetime {
		t.Errorf("DB_CONN_MAX_LIFETIME = %s, want %s", db.DB_CONN_MAX_LIFETIME, DefaultConnMaxLifetime)
	}
	if db.DB_SSLMODE != "disable" {
		t.Errorf("DB_SSLMODE = %q, want disable", db.DB_SSLMODE)
	}
}
