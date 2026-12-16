package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"simple-api/boostrap/module/env"
	"simple-api/boostrap/module/logger"
)

type AppConfig struct {
	Config
	Value *IAppConfig
}

type IAppConfig struct {
	APP_NAME            string
	APP_ENV             string
	APP_PORT            string
	APP_PUBLIC          string
	APP_ACTIVE_LOGGING  bool
	LOG_CHANNEL         string
	APP_TRUSTED_PROXIES []string
	APP_SECRET_KEY      string
	APP_JWT_TTL_MINUTES int
}

// LocalSecretKey is a development-only default.
const LocalSecretKey = "larago-local-secret"

// MinProductionSecretLength is the minimum APP_SECRET_KEY length in production.
const MinProductionSecretLength = 32

// MinJWTMinutes and MaxJWTMinutes bound the token lifetime: 1 minute to 7 days.
const (
	MinJWTMinutes     = 1
	MaxJWTMinutes     = 10080
	DefaultJWTMinutes = 60
)

// ValidateProduction rejects config combinations that are unsafe for production:
// short/default secret, unknown DB_CONNECTION, empty DB credentials,
// sqlite :memory:, or APP_PORT outside :1..65535.
func ValidateProduction(app *IAppConfig, db *IDatabaseConfig) error {
	if app.APP_ENV != "production" {
		return nil
	}

	if len(app.APP_SECRET_KEY) < MinProductionSecretLength || app.APP_SECRET_KEY == LocalSecretKey {
		return fmt.Errorf("APP_ENV=production requires APP_SECRET_KEY of at least %d characters; set a random secret in .env", MinProductionSecretLength)
	}

	if db == nil {
		return fmt.Errorf("APP_ENV=production requires a database config")
	}

	switch db.DB_CONNECTION {
	case "sqlite":
		if db.DB_DATABASE == ":memory:" {
			return fmt.Errorf("APP_ENV=production cannot use DB_DATABASE=:memory: with sqlite")
		}
	case "mysql", "postgres":
		missing := make([]string, 0, 5)
		if strings.TrimSpace(db.DB_HOST) == "" {
			missing = append(missing, "DB_HOST")
		}
		if strings.TrimSpace(db.DB_PORT) == "" {
			missing = append(missing, "DB_PORT")
		}
		if strings.TrimSpace(db.DB_DATABASE) == "" {
			missing = append(missing, "DB_DATABASE")
		}
		if strings.TrimSpace(db.DB_USERNAME) == "" {
			missing = append(missing, "DB_USERNAME")
		}
		if strings.TrimSpace(db.DB_PASSWORD) == "" {
			missing = append(missing, "DB_PASSWORD")
		}
		if len(missing) > 0 {
			return fmt.Errorf("APP_ENV=production requires %s for DB_CONNECTION=%s", strings.Join(missing, ", "), db.DB_CONNECTION)
		}
		if !validPortNumber(db.DB_PORT) {
			return fmt.Errorf("APP_ENV=production requires DB_PORT 1..65535 for DB_CONNECTION=%s, got %q", db.DB_CONNECTION, db.DB_PORT)
		}
	case "":
		return fmt.Errorf("APP_ENV=production requires DB_CONNECTION sqlite|mysql|postgres, got empty value")
	default:
		return fmt.Errorf("APP_ENV=production requires DB_CONNECTION sqlite|mysql|postgres, got %q", db.DB_CONNECTION)
	}

	if !validPort(app.APP_PORT) {
		return fmt.Errorf("APP_ENV=production requires APP_PORT in the form :1..65535, got %q", app.APP_PORT)
	}

	return nil
}

// validPortNumber accepts a port number 1..65535 without a colon.
func validPortNumber(port string) bool {
	n, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil {
		return false
	}
	return n >= 1 && n <= 65535
}

// validPort accepts only the form ":1" through ":65535".
func validPort(port string) bool {
	if !strings.HasPrefix(port, ":") || len(port) < 2 {
		return false
	}
	n, err := strconv.Atoi(port[1:])
	if err != nil {
		return false
	}
	return n >= 1 && n <= 65535
}

// ValidateJWT refuses boot when the token TTL is outside 1..10080 minutes.
func ValidateJWT(cfg *IAppConfig) error {
	if cfg.APP_JWT_TTL_MINUTES < MinJWTMinutes || cfg.APP_JWT_TTL_MINUTES > MaxJWTMinutes {
		return fmt.Errorf("APP_JWT_TTL_MINUTES must be %d..%d minutes, got %d", MinJWTMinutes, MaxJWTMinutes, cfg.APP_JWT_TTL_MINUTES)
	}
	return nil
}

var AppConfigInstance *AppConfig = nil

func AppInstance() *IAppConfig {
	return NewAppConfig().Load()
}

func NewAppConfig() *AppConfig {
	if AppConfigInstance != nil {
		return AppConfigInstance
	}

	AppConfigInstance = &AppConfig{}

	return AppConfigInstance
}

func (config *AppConfig) Load() *IAppConfig {
	if config.Value != nil {
		return config.Value
	}

	config.Value = &IAppConfig{}

	env := env.Load()

	appEnv := strings.ToLower(strings.TrimSpace(env.Get("APP_ENV", "local")))

	config.Value = &IAppConfig{
		APP_NAME:            env.Get("APP_NAME", "larago"),
		APP_ENV:             appEnv,
		APP_PORT:            env.Get("APP_PORT", ":8080"),
		APP_PUBLIC:          env.Get("APP_PUBLIC", "public"),
		APP_ACTIVE_LOGGING:  env.GetBool("APP_ACTIVE_LOGGING", true),
		LOG_CHANNEL:         resolveLogChannel(appEnv, os.Getenv),
		APP_TRUSTED_PROXIES: env.GetStringArray("APP_TRUSTED_PROXIES", []string{}),
		APP_SECRET_KEY:      env.Get("APP_SECRET_KEY", LocalSecretKey),
		APP_JWT_TTL_MINUTES: parseTTL(env.Get("APP_JWT_TTL_MINUTES", "60")),
	}

	return config.Value
}

// resolveLogChannel reads LOG_CHANNEL. APP_ACTIVE_LOGGING is used only when
// LOG_CHANNEL is empty (false = none), so old .env files keep working.
func resolveLogChannel(appEnv string, get func(string) string) string {
	if raw := strings.TrimSpace(get("LOG_CHANNEL")); raw != "" {
		return strings.ToLower(raw)
	}

	fallback := logger.ChannelFile
	if appEnv == "production" {
		fallback = logger.ChannelStdout
	}

	if raw := strings.TrimSpace(get("APP_ACTIVE_LOGGING")); raw != "" {
		if on, err := strconv.ParseBool(raw); err == nil && !on {
			return logger.ChannelNone
		}
	}

	return fallback
}

func parseTTL(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return n
}
