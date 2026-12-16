package models

import (
	"path/filepath"
	"testing"

	"simple-api/config"
)

func connect(t *testing.T) {
	t.Helper()

	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", filepath.Join(t.TempDir(), "models.sqlite"))
	config.Reset()
	Reset()
	t.Cleanup(func() {
		Reset()
		config.Reset()
	})
}

func TestSetupReturnsSingleton(t *testing.T) {
	connect(t)

	first, err := Setup()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if first == nil || DB != first {
		t.Fatal("Setup must store the connection in DB")
	}

	second, err := Setup()
	if err != nil {
		t.Fatalf("second setup: %v", err)
	}
	if second != first {
		t.Fatal("Setup must reuse the open database instead of connecting again")
	}
}

func TestResetClosesAndClears(t *testing.T) {
	connect(t)

	if _, err := Setup(); err != nil {
		t.Fatalf("setup: %v", err)
	}
	Reset()

	if DB != nil {
		t.Fatal("Reset must clear DB")
	}

	// Reset must leave the package usable: the next Setup opens a new connection.
	reopened, err := Setup()
	if err != nil {
		t.Fatalf("setup after reset: %v", err)
	}
	if reopened == nil {
		t.Fatal("Setup after Reset returned nil")
	}
}

func TestResetIsSafeWhenNotConnected(t *testing.T) {
	Reset()
	Reset()
	if DB != nil {
		t.Fatal("Reset on an idle package must keep DB nil")
	}
}
