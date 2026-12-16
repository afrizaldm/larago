package migrator

import (
	"fmt"
	"regexp"
	"sort"
	"time"

	"gorm.io/gorm"
)

// Migration is one schema step. Up and Down receive a transaction from the
// migrator, so a failure mid-step does not leave a half-applied schema.
type Migration interface {
	Name() string
	Up(tx *gorm.DB) error
	Down(tx *gorm.DB) error
}

type Entry struct {
	Version   string
	Applied   bool
	Batch     int
	AppliedAt time.Time
}

type record struct {
	Version   string `gorm:"primaryKey"`
	Batch     int
	AppliedAt time.Time
}

func (record) TableName() string { return "schema_migrations" }

var namePattern = regexp.MustCompile(`^\d{4}_[a-z0-9_]+$`)

// Up runs migrations that are not applied yet, ordered by name.
func Up(db *gorm.DB, list []Migration) ([]string, error) {
	if err := ensureTable(db); err != nil {
		return nil, err
	}

	migrations, err := normalize(list)
	if err != nil {
		return nil, err
	}

	applied, batch, err := appliedSet(db)
	if err != nil {
		return nil, err
	}

	var ran []string
	for _, m := range migrations {
		if applied[m.Name()] {
			continue
		}

		err := db.Transaction(func(tx *gorm.DB) error {
			if err := m.Up(tx); err != nil {
				return fmt.Errorf("%s: %w", m.Name(), err)
			}
			return tx.Create(&record{
				Version:   m.Name(),
				Batch:     batch + 1,
				AppliedAt: time.Now(),
			}).Error
		})
		if err != nil {
			return ran, err
		}

		applied[m.Name()] = true
		ran = append(ran, m.Name())
	}

	return ran, nil
}

// Down rolls back all migrations in the highest batch, in reverse order,
// just like Laravel `migrate:rollback`.
func Down(db *gorm.DB, list []Migration) ([]string, error) {
	if err := ensureTable(db); err != nil {
		return nil, err
	}

	migrations, err := normalize(list)
	if err != nil {
		return nil, err
	}

	targetByName := map[string]Migration{}
	for _, m := range migrations {
		targetByName[m.Name()] = m
	}

	var latest record
	err = db.Order("batch desc").First(&latest).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var rows []record
	if err := db.Where("batch = ?", latest.Batch).Order("version desc").Find(&rows).Error; err != nil {
		return nil, err
	}

	var rolled []string
	err = db.Transaction(func(tx *gorm.DB) error {
		for _, r := range rows {
			target, ok := targetByName[r.Version]
			if !ok {
				return fmt.Errorf("migration %s is not registered", r.Version)
			}
			if err := target.Down(tx); err != nil {
				return fmt.Errorf("%s: %w", target.Name(), err)
			}
			if err := tx.Delete(&record{}, "version = ?", target.Name()).Error; err != nil {
				return err
			}
			rolled = append(rolled, target.Name())
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return rolled, nil
}

// Status reads status without writing the schema. A new database without
// schema_migrations is treated as having no applied migrations.
func Status(db *gorm.DB, list []Migration) ([]Entry, error) {
	migrations, err := normalize(list)
	if err != nil {
		return nil, err
	}

	records := map[string]record{}
	hasTable := db.Migrator().HasTable(&record{})
	if hasTable {
		var rows []record
		if err := db.Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			records[r.Version] = r
		}
	}

	entries := make([]Entry, 0, len(migrations))
	for _, m := range migrations {
		r, ok := records[m.Name()]
		entries = append(entries, Entry{
			Version:   m.Name(),
			Applied:   ok,
			Batch:     r.Batch,
			AppliedAt: r.AppliedAt,
		})
	}

	return entries, nil
}

func normalize(list []Migration) ([]Migration, error) {
	migrations := make([]Migration, len(list))
	copy(migrations, list)
	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Name() < migrations[j].Name()
	})

	seen := map[string]bool{}
	for _, m := range migrations {
		if !namePattern.MatchString(m.Name()) {
			return nil, fmt.Errorf("invalid migration name %q: use NNNN_name", m.Name())
		}
		if seen[m.Name()] {
			return nil, fmt.Errorf("duplicate migration %s", m.Name())
		}
		seen[m.Name()] = true
	}

	return migrations, nil
}

func ensureTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&record{}) {
		return nil
	}
	return db.AutoMigrate(&record{})
}

func appliedSet(db *gorm.DB) (map[string]bool, int, error) {
	var records []record
	if err := db.Find(&records).Error; err != nil {
		return nil, 0, err
	}

	applied := map[string]bool{}
	maxBatch := 0
	for _, r := range records {
		applied[r.Version] = true
		if r.Batch > maxBatch {
			maxBatch = r.Batch
		}
	}

	return applied, maxBatch, nil
}
