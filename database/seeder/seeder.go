package seeder

import (
	"errors"

	"simple-api/app/models"

	"gorm.io/gorm"
)

// Options configures seeded data. An empty Password keeps the local
// development default ("password"); the CLI requires APP_SEED_PASSWORD in
// every environment except local.
type Options struct {
	Password string
}

const (
	adminEmail           = "admin@larago.test"
	defaultAdminPassword = "password"
)

// Run seeds initial data. Safe to run repeatedly: data is checked first.
func Run(db *gorm.DB, options ...Options) error {
	password := defaultAdminPassword
	if len(options) > 0 && options[0].Password != "" {
		password = options[0].Password
	}

	var admin models.User
	err := db.Where("email = ?", adminEmail).First(&admin).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		admin = models.User{Name: "Admin", Email: adminEmail}
		if err := admin.SetPassword(password); err != nil {
			return err
		}
		if err := db.Create(&admin).Error; err != nil {
			return err
		}
	case err != nil:
		return err
	}

	var count int64
	if err := db.Model(&models.Car{}).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		cars := []models.Car{
			{Name: "Toyota Avanza", Plate: "B 1234 XY", UserID: admin.ID},
			{Name: "Honda Civic", Plate: "B 5678 ZA", UserID: admin.ID},
		}
		if err := db.Create(&cars).Error; err != nil {
			return err
		}
	}

	return nil
}
