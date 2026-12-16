package models

import (
	"simple-api/database"
)

var DB *database.Database = nil

// Setup only opens the database connection. The schema is written only by `goat migrate`.
// Returns an error when the connection fails; Boot decides whether that is fatal.
func Setup() (*database.Database, error) {
	if DB != nil {
		return DB, nil
	}

	db, err := database.NewDatabase()
	if err != nil {
		return nil, err
	}

	DB = db

	return DB, nil
}

// Reset closes the connection and clears the singleton, for tests.
func Reset() {
	if DB != nil {
		if sqlDB, err := DB.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	DB = nil
}
