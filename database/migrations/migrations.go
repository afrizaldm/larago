package migrations

import (
	"simple-api/app/models"
	"simple-api/database/migrator"

	"gorm.io/gorm"
)

// Snapshot is the table definition for one migration. AutoMigrate creates
// columns/indexes from the struct; Down drops the same table.
type Snapshot struct {
	ID     string
	Models []any
}

func (s Snapshot) Name() string { return s.ID }

func (s Snapshot) Up(tx *gorm.DB) error {
	return tx.AutoMigrate(s.Models...)
}

func (s Snapshot) Down(tx *gorm.DB) error {
	for i := len(s.Models) - 1; i >= 0; i-- {
		if err := tx.Migrator().DropTable(s.Models[i]); err != nil {
			return err
		}
	}
	return nil
}

// Column adds columns from a model's struct to an existing table. Down drops
// only those columns, so rolling back does not delete the table.
type Column struct {
	ID      string
	Model   any
	Columns []string
}

func (c Column) Name() string { return c.ID }

func (c Column) Up(tx *gorm.DB) error {
	return tx.AutoMigrate(c.Model)
}

func (c Column) Down(tx *gorm.DB) error {
	for _, column := range c.Columns {
		if err := tx.Migrator().DropColumn(c.Model, column); err != nil {
			return err
		}
	}
	return nil
}

// All is the v1 migration list, ordered by name.
func All() []migrator.Migration {
	return []migrator.Migration{
		Snapshot{
			ID:     "0001_create_users_table",
			Models: []any{&models.User{}},
		},
		Snapshot{
			ID:     "0002_create_cars_table",
			Models: []any{&models.Car{}},
		},
		Column{
			ID:      "0003_add_user_id_to_cars_table",
			Model:   &models.Car{},
			Columns: []string{"UserID"},
		},
	}
}
