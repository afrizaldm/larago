package server

import (
	"path/filepath"
	"testing"

	"simple-api/app/models"
	"simple-api/config"
	"simple-api/database"
)

// closeDB runs on every shutdown, including a boot that failed before the
// database existed. It must never panic on a nil pool.
func TestCloseDBIgnoresNilDatabase(t *testing.T) {
	models.Reset()
	t.Cleanup(models.Reset)

	closeDB()
}

// after a real pool is attached, closeDB must actually close it so no
// connection is left hanging on SIGTERM.
func TestCloseDBClosesAttachedPool(t *testing.T) {
	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", filepath.Join(t.TempDir(), "close.sqlite"))
	config.Reset()
	t.Cleanup(config.Reset)

	db, err := database.NewDatabase()
	if err != nil {
		t.Fatalf("connect sqlite: %v", err)
	}

	models.DB = db
	t.Cleanup(models.Reset)

	sqlDB, err := db.DB.DB()
	if err != nil {
		t.Fatalf("sql handle: %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		t.Fatalf("pool should be usable before closeDB: %v", err)
	}

	closeDB()

	if err := sqlDB.Ping(); err == nil {
		t.Fatal("pool still answers after closeDB, want closed")
	}
}
