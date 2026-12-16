package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"simple-api/boostrap/module/env"
)

// Database pool defaults. Negative or invalid values fall back to the default.
const (
	DefaultMaxOpenConns    = 10
	DefaultMaxIdleConns    = 5
	DefaultConnMaxLifetime = 30 * time.Minute
)

type DatabaseConfig struct {
	Config
	Value *IDatabaseConfig
}

type IDatabaseConfig struct {
	DB_CONNECTION        string
	DB_HOST              string
	DB_PORT              string
	DB_DATABASE          string
	DB_USERNAME          string
	DB_PASSWORD          string
	DB_SSLMODE           string
	DB_MAX_OPEN_CONNS    int
	DB_MAX_IDLE_CONNS    int
	DB_CONN_MAX_LIFETIME time.Duration
}

var DatabaseConfigInstance *DatabaseConfig = nil

func DatabaseInstance() *IDatabaseConfig {
	return NewDatabaseConfig().Load()
}

func NewDatabaseConfig() *DatabaseConfig {

	if DatabaseConfigInstance != nil {
		return DatabaseConfigInstance
	}

	DatabaseConfigInstance = &DatabaseConfig{}

	return DatabaseConfigInstance
}

func (config *DatabaseConfig) Load() *IDatabaseConfig {

	// Check if Config is already initialized
	if config.Value != nil {
		return config.Value
	}

	// Initialize ENV
	config.Value = &IDatabaseConfig{}

	env := env.Load()

	// An empty DB_CONNECTION (env present but set to "") must not fall back to
	// sqlite silently: only an unset env uses the default.
	connection := "sqlite"
	if value, ok := os.LookupEnv("DB_CONNECTION"); ok {
		connection = value
	}

	config.Value = &IDatabaseConfig{
		DB_CONNECTION: connection,
		// Host/port/user/database have no default: MySQL/Postgres must set them,
		// and sqlite uses database/database.sqlite when database is empty.
		DB_HOST:              env.Get("DB_HOST", ""),
		DB_PORT:              env.Get("DB_PORT", ""),
		DB_DATABASE:          env.Get("DB_DATABASE", ""),
		DB_USERNAME:          env.Get("DB_USERNAME", ""),
		DB_PASSWORD:          env.Get("DB_PASSWORD", ""),
		DB_SSLMODE:           env.Get("DB_SSLMODE", "disable"),
		DB_MAX_OPEN_CONNS:    parsePoolSize(env.Get("DB_MAX_OPEN_CONNS", ""), DefaultMaxOpenConns),
		DB_MAX_IDLE_CONNS:    parsePoolSize(env.Get("DB_MAX_IDLE_CONNS", ""), DefaultMaxIdleConns),
		DB_CONN_MAX_LIFETIME: parseLifetime(env.Get("DB_CONN_MAX_LIFETIME", "")),
	}

	return config.Value
}

// parsePoolSize accepts a positive number; empty, negative, zero, or non-numeric
// values fall back to the default so the pool stays bounded.
func parsePoolSize(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

// parseLifetime accepts a Go duration such as "30m" or "1h". Empty, negative,
// or invalid values fall back to the default; "0" means unlimited.
func parseLifetime(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultConnMaxLifetime
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 {
		return DefaultConnMaxLifetime
	}
	return d
}
