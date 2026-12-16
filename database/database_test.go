package database

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"simple-api/config"
)

func connectTestSQLite(t *testing.T) *Database {
	t.Helper()

	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", filepath.Join(t.TempDir(), "test.sqlite"))
	t.Setenv("DB_MAX_OPEN_CONNS", "50")
	t.Setenv("DB_MAX_IDLE_CONNS", "50")

	config.Reset()
	t.Cleanup(config.Reset)

	db, err := NewDatabase()
	if err != nil {
		t.Fatalf("connect sqlite: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	return db
}

func TestSQLitePoolForcedToOneWithWAL(t *testing.T) {
	db := connectTestSQLite(t)

	sqlDB, err := db.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	if got := sqlDB.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("sqlite max open conns = %d, want 1 even with DB_MAX_OPEN_CONNS=50", got)
	}

	var journal string
	if err := db.Raw("PRAGMA journal_mode").Row().Scan(&journal); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if !strings.EqualFold(journal, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journal)
	}

	var busyTimeout int
	if err := db.Raw("PRAGMA busy_timeout").Row().Scan(&busyTimeout); err != nil {
		t.Fatalf("read busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", busyTimeout)
	}
}

func TestSQLiteMemorySkipsWALPragma(t *testing.T) {
	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", ":memory:")

	config.Reset()
	t.Cleanup(config.Reset)

	db, err := NewDatabase()
	if err != nil {
		t.Fatalf("connect :memory:: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	sqlDB, err := db.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	if got := sqlDB.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf(":memory: max open conns = %d, want 1", got)
	}

	var journal string
	if err := db.Raw("PRAGMA journal_mode").Row().Scan(&journal); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if strings.EqualFold(journal, "wal") {
		t.Fatalf(":memory: must not use WAL, got %q", journal)
	}
}

func TestPostgresPingFailureUsesPingMessage(t *testing.T) {
	t.Setenv("DB_CONNECTION", "postgres")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_PORT", "1")
	t.Setenv("DB_DATABASE", "larago")
	t.Setenv("DB_USERNAME", "larago")
	t.Setenv("DB_PASSWORD", "secret")

	config.Reset()
	t.Cleanup(config.Reset)

	_, err := NewDatabase()
	if err == nil {
		t.Fatal("expected connect to unreachable postgres to fail")
	}
	if !strings.Contains(err.Error(), "database: ping postgres failed: ") {
		t.Fatalf("expected explicit ping failure, got %v", err)
	}
}

func TestSQLiteEmptyDatabaseUsesDefaultFile(t *testing.T) {
	dir := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })

	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", "")

	config.Reset()
	t.Cleanup(config.Reset)

	db, err := NewDatabase()
	if err != nil {
		t.Fatalf("connect sqlite with empty DB_DATABASE: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	if _, err := os.Stat(filepath.Join(dir, "database", "database.sqlite")); err != nil {
		t.Fatalf("expected default file database/database.sqlite, got %v", err)
	}
}

func TestPingErrorNamesDriver(t *testing.T) {
	db := connectTestSQLite(t)

	sqlDB, err := db.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	err = ping(sqlDB, "sqlite")
	if err == nil {
		t.Fatal("expected ping error for closed database")
	}
	if !strings.HasPrefix(err.Error(), "database: ping sqlite failed: ") {
		t.Fatalf("unexpected ping error message: %v", err)
	}
}

func TestSQLiteDSNAddsPragmasOnlyForFiles(t *testing.T) {
	dsn := sqliteDSN("database/database.sqlite")
	if !strings.Contains(dsn, "_pragma=journal_mode(WAL)") || !strings.Contains(dsn, "_pragma=busy_timeout(5000)") {
		t.Fatalf("file DSN missing pragmas: %q", dsn)
	}
	if got := sqliteDSN(":memory:"); got != ":memory:" {
		t.Fatalf("memory DSN changed: %q", got)
	}
}
