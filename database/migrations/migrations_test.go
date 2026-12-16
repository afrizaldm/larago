package migrations

import (
	"path/filepath"
	"testing"

	"simple-api/app/models"
	"simple-api/database/migrator"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestUpThenDownRoundTrips(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "migrate.sqlite")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	if _, err := migrator.Up(db, All()); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	if !db.Migrator().HasColumn(&models.Car{}, "user_id") {
		t.Fatal("cars.user_id is missing after migrate")
	}

	rolled, err := migrator.Down(db, All())
	if err != nil {
		t.Fatalf("migrate down: %v", err)
	}
	if len(rolled) != len(All()) {
		t.Fatalf("down rolled %d migrations, want %d", len(rolled), len(All()))
	}

	for _, model := range []any{&models.User{}, &models.Car{}} {
		if db.Migrator().HasTable(model) {
			t.Fatalf("down left table %T behind", model)
		}
	}
}
