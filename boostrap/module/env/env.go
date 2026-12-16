package env

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type IENV struct {
	APP_NAME             string
	APP_PORT             string
	APP_PUBLIC           string
	APP_ACTIVE_LOGGING   string
	LOG_CHANNEL          string
	APP_TRUSTED_PROXIES  string
	APP_SECRET_KEY       string
	DB_CONNECTION        string
	DB_HOST              string
	DB_PORT              string
	DB_DATABASE          string
	DB_USERNAME          string
	DB_PASSWORD          string
	DB_SSLMODE           string
	DB_MAX_OPEN_CONNS    string
	DB_MAX_IDLE_CONNS    string
	DB_CONN_MAX_LIFETIME string
}

var ENV *IENV = nil

func Instance() *IENV {
	if ENV != nil {
		return ENV
	}

	ENV = &IENV{}
	Load()

	return ENV
}

// Load reads .env when present. A missing file is not an error: every value
// has a default in package config.
func Load() *IENV {
	ENV = &IENV{}

	_ = godotenv.Load()

	ENV.APP_NAME = os.Getenv("APP_NAME")
	ENV.APP_PORT = os.Getenv("APP_PORT")
	ENV.APP_PUBLIC = os.Getenv("APP_PUBLIC")
	ENV.APP_ACTIVE_LOGGING = os.Getenv("APP_ACTIVE_LOGGING")
	ENV.LOG_CHANNEL = os.Getenv("LOG_CHANNEL")
	ENV.APP_TRUSTED_PROXIES = os.Getenv("APP_TRUSTED_PROXIES")
	ENV.APP_SECRET_KEY = os.Getenv("APP_SECRET_KEY")
	ENV.DB_CONNECTION = os.Getenv("DB_CONNECTION")
	ENV.DB_HOST = os.Getenv("DB_HOST")
	ENV.DB_PORT = os.Getenv("DB_PORT")
	ENV.DB_DATABASE = os.Getenv("DB_DATABASE")
	ENV.DB_USERNAME = os.Getenv("DB_USERNAME")
	ENV.DB_PASSWORD = os.Getenv("DB_PASSWORD")
	ENV.DB_SSLMODE = os.Getenv("DB_SSLMODE")
	ENV.DB_MAX_OPEN_CONNS = os.Getenv("DB_MAX_OPEN_CONNS")
	ENV.DB_MAX_IDLE_CONNS = os.Getenv("DB_MAX_IDLE_CONNS")
	ENV.DB_CONN_MAX_LIFETIME = os.Getenv("DB_CONN_MAX_LIFETIME")

	return ENV
}

func (ienv *IENV) Get(key string, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func (ienv *IENV) GetStringArray(key string, defaultValue []string) []string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return strings.Split(value, "|")
}

func (ienv *IENV) GetBool(key string, defaultValue bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return ienv.ParseBool(value)
}

func (ienv *IENV) GetInt(key string, defaultValue int) int {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return ienv.Atoi(value)
}

func (ienv *IENV) GetFloat64(key string, defaultValue float64) float64 {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return ienv.ParseFloat64(value)
}

func (ienv *IENV) ParseBool(value string) bool {
	result, err := strconv.ParseBool(value)
	if err != nil {
		return false
	}
	return result
}

func (ienv *IENV) Atoi(value string) int {
	result, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return result
}

func (ienv *IENV) ParseFloat64(value string) float64 {
	result, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return result
}
