package migrator_test

import (
	"testing"

	"simple-api/database/migrations"
	"simple-api/database/migrator"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestUpStatusRollback(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	list := migrations.All()

	entries, err := migrator.Status(db, list)
	if err != nil {
		t.Fatalf("status before migrate: %v", err)
	}
	if len(entries) != len(list) {
		t.Fatalf("expected %d migrations, got %d", len(list), len(entries))
	}
	for _, entry := range entries {
		if entry.Applied {
			t.Fatalf("%s should be pending before migrate", entry.Version)
		}
	}

	ran, err := migrator.Up(db, list)
	if err != nil {
		t.Fatalf("up: %v", err)
	}
	if len(ran) != len(list) {
		t.Fatalf("expected %d migrations applied, got %d", len(list), len(ran))
	}

	ran, err = migrator.Up(db, list)
	if err != nil {
		t.Fatalf("second up: %v", err)
	}
	if len(ran) != 0 {
		t.Fatalf("expected no pending migrations, got %d", len(ran))
	}

	entries, err = migrator.Status(db, list)
	if err != nil {
		t.Fatalf("status after migrate: %v", err)
	}
	for _, entry := range entries {
		if !entry.Applied || entry.Batch != 1 {
			t.Fatalf("expected %s applied in batch 1, got %#v", entry.Version, entry)
		}
	}

	rolled, err := migrator.Down(db, list)
	if err != nil {
		t.Fatalf("down: %v", err)
	}
	want := []string{"0003_add_user_id_to_cars_table", "0002_create_cars_table", "0001_create_users_table"}
	if len(rolled) != len(want) {
		t.Fatalf("expected batch 1 rolled back in reverse order, got %v", rolled)
	}
	for i, version := range want {
		if rolled[i] != version {
			t.Fatalf("rollback order = %v, want %v", rolled, want)
		}
	}

	entries, err = migrator.Status(db, list)
	if err != nil {
		t.Fatalf("status after rollback: %v", err)
	}
	for _, entry := range entries {
		if entry.Applied {
			t.Fatalf("expected %s pending after batch rollback, got %#v", entry.Version, entry)
		}
	}
}
