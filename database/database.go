package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"simple-api/config"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// PingTimeout bounds the boot ping so it fails fast instead of hanging.
const PingTimeout = 5 * time.Second

// SQLite is forced to one connection: WAL still handles concurrent reads, but
// writing through one connection avoids database is locked.
const (
	sqliteMaxOpenConns = 1
	sqliteMaxIdleConns = 1
	sqliteConnLifetime = 0 // unlimited
)

type Database struct {
	*gorm.DB
}

func NewDatabase() (*Database, error) {
	d := &Database{}
	return d.Connect()
}

func (d *Database) Connect() (*Database, error) {
	var DBConfig = config.NewDatabaseConfig().Load()

	var db *gorm.DB
	var err error
	driver := DBConfig.DB_CONNECTION

	switch driver {
	case "sqlite":
		dbName := DBConfig.DB_DATABASE
		if dbName == "" {
			dbName = "database.sqlite"
		}
		filename := "database/" + dbName
		if dbName == ":memory:" || filepath.IsAbs(dbName) {
			filename = dbName
		}
		if dbName != ":memory:" {
			if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
				return nil, fmt.Errorf("database: create sqlite dir %q: %w", filepath.Dir(filename), err)
			}
		}
		db, err = gorm.Open(sqlite.Open(sqliteDSN(filename)), gormConfig())
		if err != nil {
			return nil, fmt.Errorf("database: connect sqlite %q: %w", filename, err)
		}

	case "mysql":
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8&parseTime=True&loc=Local",
			DBConfig.DB_USERNAME,
			DBConfig.DB_PASSWORD,
			DBConfig.DB_HOST,
			DBConfig.DB_PORT,
			DBConfig.DB_DATABASE,
		)
		db, err = gorm.Open(mysql.Open(dsn), gormConfig())
		if err != nil {
			return nil, fmt.Errorf("database: connect mysql: %w", err)
		}

	case "postgres":
		dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
			DBConfig.DB_HOST,
			DBConfig.DB_USERNAME,
			DBConfig.DB_PASSWORD,
			DBConfig.DB_DATABASE,
			DBConfig.DB_PORT,
			DBConfig.DB_SSLMODE,
		)
		db, err = gorm.Open(postgres.Open(dsn), gormConfig())
		if err != nil {
			return nil, fmt.Errorf("database: connect postgres: %w", err)
		}

	default:
		return nil, fmt.Errorf("database: unknown DB_CONNECTION %q (want sqlite|mysql|postgres)", DBConfig.DB_CONNECTION)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("database: pool %s: %w", driver, err)
	}

	if driver == "sqlite" {
		sqlDB.SetMaxOpenConns(sqliteMaxOpenConns)
		sqlDB.SetMaxIdleConns(sqliteMaxIdleConns)
		sqlDB.SetConnMaxLifetime(sqliteConnLifetime)
	} else {
		sqlDB.SetMaxOpenConns(DBConfig.DB_MAX_OPEN_CONNS)
		sqlDB.SetMaxIdleConns(DBConfig.DB_MAX_IDLE_CONNS)
		sqlDB.SetConnMaxLifetime(DBConfig.DB_CONN_MAX_LIFETIME)
	}

	if err := ping(sqlDB, driver); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}

	d.DB = db

	return d, nil
}

// gormConfig sends SQL logs to stderr, not stdout: production stdout contains
// only JSON request lines. Record not found is not logged because it is a normal flow.
// DisableAutomaticPing turns off the ping built into gorm.Open so the only
// liveness decider is the explicit ping() with a 5s context in
// Connect; a "connect" error stays reserved for failing to open the pool/driver.
func gormConfig() *gorm.Config {
	return &gorm.Config{
		DisableAutomaticPing: true,
		Logger: gormlogger.New(log.New(os.Stderr, "", log.LstdFlags), gormlogger.Config{
			SlowThreshold:             500 * time.Millisecond,
			LogLevel:                  gormlogger.Warn,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
			// Never print bound parameters (email, hash) for a slow query.
			ParameterizedQueries: true,
		}),
	}
}

// sqliteDSN adds the WAL pragma and busy_timeout, except for an in-memory
// database, which has no file for WAL.
func sqliteDSN(filename string) string {
	if filename == ":memory:" || strings.Contains(filename, "?") {
		return filename
	}
	return filename + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
}

// ping makes sure the connection is alive before the server accepts requests.
func ping(db *sql.DB, driver string) error {
	ctx, cancel := context.WithTimeout(context.Background(), PingTimeout)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("database: ping %s failed: %w", driver, err)
	}
	return nil
}
