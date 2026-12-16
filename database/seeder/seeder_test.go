package seeder

import (
	"path/filepath"
	"testing"

	"simple-api/app/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "seed.sqlite")), &gorm.Config{
		Logger: gormlogger.Discard,
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&models.User{}, &models.Car{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestRunIsIdempotentAndOwnsItsCars(t *testing.T) {
	db := testDB(t)

	if err := Run(db); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := Run(db); err != nil {
		t.Fatalf("second run: %v", err)
	}

	var users []models.User
	if err := db.Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 {
		t.Fatalf("expected 1 seeded user, got %d", len(users))
	}
	if !users[0].CheckPassword("password") {
		t.Fatal("seeded admin should use the development password by default")
	}

	var cars []models.Car
	if err := db.Find(&cars).Error; err != nil {
		t.Fatal(err)
	}
	if len(cars) != 2 {
		t.Fatalf("expected 2 seeded cars after two runs, got %d", len(cars))
	}
	for _, car := range cars {
		if car.UserID != users[0].ID {
			t.Fatalf("seeded car %q has user_id %d, want %d", car.Name, car.UserID, users[0].ID)
		}
	}
}

func TestRunUsesConfiguredPassword(t *testing.T) {
	db := testDB(t)

	if err := Run(db, Options{Password: "from-env-secret"}); err != nil {
		t.Fatalf("run: %v", err)
	}

	var admin models.User
	if err := db.Where("email = ?", adminEmail).First(&admin).Error; err != nil {
		t.Fatal(err)
	}
	if !admin.CheckPassword("from-env-secret") {
		t.Fatal("seeded admin should use the configured password")
	}
	if admin.CheckPassword("password") {
		t.Fatal("configured password must replace the default")
	}
}
