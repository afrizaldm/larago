package config

import (
	"os"
	"strings"
	"testing"
)

func validProductionApp() *IAppConfig {
	return &IAppConfig{
		APP_ENV:        "production",
		APP_SECRET_KEY: strings.Repeat("s", MinProductionSecretLength),
		APP_PORT:       ":8080",
	}
}

func validProductionDB() *IDatabaseConfig {
	return &IDatabaseConfig{
		DB_CONNECTION: "sqlite",
		DB_DATABASE:   "database.sqlite",
	}
}

func TestValidateProductionRejectsDefaultSecret(t *testing.T) {
	cases := []struct {
		name    string
		env     string
		secret  string
		wantErr bool
	}{
		{"production default secret rejected", "production", LocalSecretKey, true},
		{"production empty secret rejected", "production", "", true},
		{"production short secret rejected", "production", strings.Repeat("s", MinProductionSecretLength-1), true},
		{"production minimum secret accepted", "production", strings.Repeat("s", MinProductionSecretLength), false},
		{"production valid secret accepted", "production", "random-production-secret-with-32-chars", false},
		{"local default secret allowed", "local", LocalSecretKey, false},
		{"test env not restricted", "test", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := validProductionApp()
			app.APP_ENV = tc.env
			app.APP_SECRET_KEY = tc.secret

			err := ValidateProduction(app, validProductionDB())
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateProduction(%q, %q) err=%v, wantErr=%v", tc.env, tc.secret, err, tc.wantErr)
			}
		})
	}
}

func TestValidateProductionDatabaseAndPort(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*IAppConfig, *IDatabaseConfig)
		wantErr bool
	}{
		{
			name:    "sqlite file accepted",
			mutate:  func(*IAppConfig, *IDatabaseConfig) {},
			wantErr: false,
		},
		{
			name:    "sqlite memory rejected",
			mutate:  func(_ *IAppConfig, db *IDatabaseConfig) { db.DB_DATABASE = ":memory:" },
			wantErr: true,
		},
		{
			name:    "unknown driver rejected",
			mutate:  func(_ *IAppConfig, db *IDatabaseConfig) { db.DB_CONNECTION = "oracle" },
			wantErr: true,
		},
		{
			name:    "empty driver rejected",
			mutate:  func(_ *IAppConfig, db *IDatabaseConfig) { db.DB_CONNECTION = "" },
			wantErr: true,
		},
		{
			name: "mysql credentials accepted",
			mutate: func(_ *IAppConfig, db *IDatabaseConfig) {
				db.DB_CONNECTION = "mysql"
				db.DB_HOST = "db"
				db.DB_PORT = "3306"
				db.DB_DATABASE = "larago"
				db.DB_USERNAME = "larago"
				db.DB_PASSWORD = "secret"
			},
			wantErr: false,
		},
		{
			name: "mysql empty password rejected",
			mutate: func(_ *IAppConfig, db *IDatabaseConfig) {
				db.DB_CONNECTION = "mysql"
				db.DB_HOST = "db"
				db.DB_PORT = "3306"
				db.DB_DATABASE = "larago"
				db.DB_USERNAME = "larago"
				db.DB_PASSWORD = ""
			},
			wantErr: true,
		},
		{
			name: "postgres empty host rejected",
			mutate: func(_ *IAppConfig, db *IDatabaseConfig) {
				db.DB_CONNECTION = "postgres"
				db.DB_HOST = ""
				db.DB_PORT = "5432"
				db.DB_DATABASE = "larago"
				db.DB_USERNAME = "postgres"
				db.DB_PASSWORD = "secret"
			},
			wantErr: true,
		},
		{
			name: "mysql non numeric port rejected",
			mutate: func(_ *IAppConfig, db *IDatabaseConfig) {
				db.DB_CONNECTION = "mysql"
				db.DB_HOST = "db"
				db.DB_PORT = "abc"
				db.DB_DATABASE = "larago"
				db.DB_USERNAME = "larago"
				db.DB_PASSWORD = "secret"
			},
			wantErr: true,
		},
		{
			name: "mysql port zero rejected",
			mutate: func(_ *IAppConfig, db *IDatabaseConfig) {
				db.DB_CONNECTION = "mysql"
				db.DB_HOST = "db"
				db.DB_PORT = "0"
				db.DB_DATABASE = "larago"
				db.DB_USERNAME = "larago"
				db.DB_PASSWORD = "secret"
			},
			wantErr: true,
		},
		{
			name: "postgres port over range rejected",
			mutate: func(_ *IAppConfig, db *IDatabaseConfig) {
				db.DB_CONNECTION = "postgres"
				db.DB_HOST = "db"
				db.DB_PORT = "70000"
				db.DB_DATABASE = "larago"
				db.DB_USERNAME = "larago"
				db.DB_PASSWORD = "secret"
			},
			wantErr: true,
		},
		{
			name:    "port without colon rejected",
			mutate:  func(app *IAppConfig, _ *IDatabaseConfig) { app.APP_PORT = "8080" },
			wantErr: true,
		},
		{
			name:    "port zero rejected",
			mutate:  func(app *IAppConfig, _ *IDatabaseConfig) { app.APP_PORT = ":0" },
			wantErr: true,
		},
		{
			name:    "port over range rejected",
			mutate:  func(app *IAppConfig, _ *IDatabaseConfig) { app.APP_PORT = ":65536" },
			wantErr: true,
		},
		{
			name:    "port non numeric rejected",
			mutate:  func(app *IAppConfig, _ *IDatabaseConfig) { app.APP_PORT = ":http" },
			wantErr: true,
		},
		{
			name:    "port maximum accepted",
			mutate:  func(app *IAppConfig, _ *IDatabaseConfig) { app.APP_PORT = ":65535" },
			wantErr: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := validProductionApp()
			db := validProductionDB()
			tc.mutate(app, db)

			err := ValidateProduction(app, db)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateProduction err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateProductionNilDatabaseRejected(t *testing.T) {
	if err := ValidateProduction(validProductionApp(), nil); err == nil {
		t.Fatal("expected error for nil database config in production")
	}
}

func TestValidateProductionRejectsMissingCredentialsLoadedFromEnv(t *testing.T) {
	cases := []struct {
		name       string
		connection string
		key        string
	}{
		{"mysql empty host", "mysql", "DB_HOST"},
		{"mysql empty port", "mysql", "DB_PORT"},
		{"mysql empty database", "mysql", "DB_DATABASE"},
		{"mysql empty username", "mysql", "DB_USERNAME"},
		{"postgres empty host", "postgres", "DB_HOST"},
		{"postgres empty port", "postgres", "DB_PORT"},
		{"postgres empty database", "postgres", "DB_DATABASE"},
		{"postgres empty username", "postgres", "DB_USERNAME"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_ENV", "production")
			t.Setenv("APP_SECRET_KEY", strings.Repeat("s", MinProductionSecretLength))
			t.Setenv("APP_PORT", ":8080")
			t.Setenv("DB_CONNECTION", tc.connection)
			t.Setenv("DB_HOST", "db.example.test")
			t.Setenv("DB_PORT", "5432")
			t.Setenv("DB_DATABASE", "larago")
			t.Setenv("DB_USERNAME", "larago")
			t.Setenv("DB_PASSWORD", "secret")
			t.Setenv(tc.key, "")

			Reset()
			t.Cleanup(Reset)

			err := ValidateProduction(AppInstance(), DatabaseInstance())
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("expected error mentioning %s from env config, got %v", tc.key, err)
			}
		})
	}
}

func TestValidateProductionNormalizesAppEnv(t *testing.T) {
	t.Setenv("APP_ENV", " Production ")
	t.Setenv("APP_SECRET_KEY", LocalSecretKey)
	t.Setenv("APP_PORT", ":8080")
	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", "database.sqlite")
	t.Setenv("LOG_CHANNEL", "")
	t.Setenv("APP_ACTIVE_LOGGING", "")

	Reset()
	t.Cleanup(Reset)

	app := AppInstance()
	if app.APP_ENV != "production" {
		t.Fatalf("APP_ENV should be normalized, got %q", app.APP_ENV)
	}
	if app.LOG_CHANNEL != "stdout" {
		t.Fatalf("normalized production should log to stdout, got %q", app.LOG_CHANNEL)
	}

	err := ValidateProduction(app, DatabaseInstance())
	if err == nil || !strings.Contains(err.Error(), "APP_SECRET_KEY") {
		t.Fatalf("expected default secret to be rejected with a normalized env, got %v", err)
	}
}

func TestValidateProductionRejectsEmptyDBConnectionFromEnv(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("APP_SECRET_KEY", strings.Repeat("s", MinProductionSecretLength))
	t.Setenv("APP_PORT", ":8080")
	t.Setenv("DB_CONNECTION", "")

	Reset()
	t.Cleanup(Reset)

	db := DatabaseInstance()
	if db.DB_CONNECTION != "" {
		t.Fatalf("DB_CONNECTION= must stay empty, got %q", db.DB_CONNECTION)
	}

	err := ValidateProduction(AppInstance(), db)
	if err == nil || !strings.Contains(err.Error(), "DB_CONNECTION") {
		t.Fatalf("expected empty DB_CONNECTION to be rejected, got %v", err)
	}
}

func TestValidateProductionSkipsNonProduction(t *testing.T) {
	app := &IAppConfig{APP_ENV: "local", APP_SECRET_KEY: LocalSecretKey, APP_PORT: "bad"}
	if err := ValidateProduction(app, &IDatabaseConfig{}); err != nil {
		t.Fatalf("local env should skip production checks, got %v", err)
	}
}

func TestValidateJWTRejectsOutOfRange(t *testing.T) {
	cases := []struct {
		name    string
		ttl     int
		wantErr bool
	}{
		{"zero rejected", 0, true},
		{"negative rejected", -5, true},
		{"non-numeric rejected", parseTTL("abc"), true},
		{"empty rejected", parseTTL(""), true},
		{"minimum accepted", 1, false},
		{"default accepted", 60, false},
		{"maximum accepted", 10080, false},
		{"over maximum rejected", 10081, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateJWT(&IAppConfig{APP_JWT_TTL_MINUTES: tc.ttl})
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateJWT(%d) err=%v, wantErr=%v", tc.ttl, err, tc.wantErr)
			}
		})
	}
}

func TestResolveLogChannel(t *testing.T) {
	cases := []struct {
		name    string
		env     string
		channel string
		active  string
		want    string
	}{
		{"production defaults to stdout", "production", "", "", "stdout"},
		{"local defaults to file", "local", "", "", "file"},
		{"explicit channel wins", "production", "file", "", "file"},
		{"channel is lowercased", "local", "STDOUT", "", "stdout"},
		{"channel wins over deprecated flag", "local", "stdout", "false", "stdout"},
		{"deprecated false disables logging", "local", "", "false", "none"},
		{"deprecated true keeps env default", "production", "", "true", "stdout"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LOG_CHANNEL", tc.channel)
			t.Setenv("APP_ACTIVE_LOGGING", tc.active)

			if got := resolveLogChannel(tc.env, os.Getenv); got != tc.want {
				t.Fatalf("resolveLogChannel(%q) = %q, want %q", tc.env, got, tc.want)
			}
		})
	}
}
