package commands

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"simple-api/app/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// The CLI commands read configuration and open their own pool through
// database.NewDatabase, so the honest test is the real goat binary with a
// throwaway SQLite file. A pool left open inside the test process would block
// the temp-dir cleanup on Windows, which is why this runs out of process.
var goatBinary string

func TestMain(m *testing.M) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		os.Exit(1)
	}
	root := filepath.Join(filepath.Dir(file), "..", "..")

	dir, err := os.MkdirTemp("", "goat-cli-test-")
	if err != nil {
		os.Exit(1)
	}

	name := "goat"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	goatBinary = filepath.Join(dir, name)

	build := exec.Command("go", "build", "-o", goatBinary, "simple-api/cmd/goat")
	build.Dir = root
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func runGoat(t *testing.T, dbPath, appEnv string, args ...string) (string, string, int) {
	t.Helper()
	return runGoatInput(t, dbPath, appEnv, "", args...)
}

// runGoatInput runs goat with the given stdin. An empty string models a
// non-interactive run: the child sees EOF instead of a terminal.
func runGoatInput(t *testing.T, dbPath, appEnv, stdin string, args ...string) (string, string, int) {
	t.Helper()
	return runGoatWithEnv(t, dbPath, appEnv, stdin, nil, args...)
}

// runGoatWithEnv adds extra variables on top of the base test environment.
// APP_SEED_PASSWORD is cleared by default so a developer shell cannot make a
// guard test pass by accident.
func runGoatWithEnv(t *testing.T, dbPath, appEnv, stdin string, extra map[string]string, args ...string) (string, string, int) {
	t.Helper()

	cmd := exec.Command(goatBinary, args...)
	cmd.Env = append(os.Environ(),
		"APP_ENV="+appEnv,
		"DB_CONNECTION=sqlite",
		"DB_DATABASE="+dbPath,
		"APP_SECRET_KEY=test-secret",
		"APP_ACTIVE_LOGGING=false",
		"LOG_CHANNEL=",
		"APP_SEED_PASSWORD=",
	)
	for key, value := range extra {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	cmd.Stdin = strings.NewReader(stdin)

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	code := 0
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run goat %v: %v", args, err)
		}
		code = exitErr.ExitCode()
	}

	return stdout.String(), stderr.String(), code
}

// seededAdmin reads the admin row out of process, after goat has exited.
func seededAdmin(t *testing.T, dbPath string) models.User {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatalf("open seeded database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql pool: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	var admin models.User
	if err := db.Where("email = ?", "admin@larago.test").First(&admin).Error; err != nil {
		t.Fatalf("read seeded admin: %v", err)
	}
	return admin
}

// Outside local there is no fallback password: the command must refuse before
// it opens or writes the database.
func TestGoatSeedRefusesStagingWithoutPassword(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "seed-staging.sqlite")

	stdout, stderr, code := runGoat(t, dbPath, "staging", "db:seed")
	if code == 0 {
		t.Fatalf("goat db:seed in staging without APP_SEED_PASSWORD exited 0, want failure (stdout=%q)", stdout)
	}
	if !strings.Contains(stderr+stdout, "APP_SEED_PASSWORD") {
		t.Fatalf("refusal should name APP_SEED_PASSWORD, got stdout=%q stderr=%q", stdout, stderr)
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("refused seed still created the database: %v", err)
	}
}

// A supplied password is enough outside local; only production also needs
// --force.
func TestGoatSeedUsesPasswordInStaging(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "seed-staging-password.sqlite")

	if _, stderr, code := runGoat(t, dbPath, "staging", "migrate"); code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}

	_, stderr, code := runGoatWithEnv(t, dbPath, "staging", "", map[string]string{
		"APP_SEED_PASSWORD": "plain-staging-password",
	}, "db:seed")
	if code != 0 {
		t.Fatalf("goat db:seed in staging with APP_SEED_PASSWORD = exit %d, stderr=%s", code, stderr)
	}

	admin := seededAdmin(t, dbPath)
	if !admin.CheckPassword("plain-staging-password") {
		t.Fatal("seeded admin should use APP_SEED_PASSWORD in staging")
	}
	if admin.CheckPassword("password") {
		t.Fatal("staging admin must not keep the development password")
	}
}

// Local development keeps the old one-command flow.
func TestGoatSeedKeepsLocalDefault(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "seed-local.sqlite")

	if _, stderr, code := runGoat(t, dbPath, "local", "migrate"); code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}
	if _, stderr, code := runGoat(t, dbPath, "local", "db:seed"); code != 0 {
		t.Fatalf("goat db:seed in local = exit %d, stderr=%s", code, stderr)
	}

	admin := seededAdmin(t, dbPath)
	if !admin.CheckPassword("password") {
		t.Fatal("local seed should keep the development password")
	}
}

func TestGoatMigrateIsIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "migrate.sqlite")

	stdout, stderr, code := runGoat(t, dbPath, "test", "migrate")
	if code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "Migrated:") {
		t.Fatalf("first migrate output = %q, want a Migrated line", stdout)
	}

	stdout, stderr, code = runGoat(t, dbPath, "test", "migrate")
	if code != 0 {
		t.Fatalf("second goat migrate = exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "Nothing to migrate") {
		t.Fatalf("second migrate output = %q, want Nothing to migrate", stdout)
	}
}

func TestGoatMigrateStatusMovesFromPendingToApplied(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "status.sqlite")

	stdout, _, code := runGoat(t, dbPath, "test", "migrate:status")
	if code != 0 {
		t.Fatalf("goat migrate:status before = exit %d", code)
	}
	if !strings.Contains(stdout, "pending") || strings.Contains(stdout, "applied") {
		t.Fatalf("fresh database status = %q, want only pending rows", stdout)
	}

	if _, stderr, code := runGoat(t, dbPath, "test", "migrate"); code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}

	stdout, _, code = runGoat(t, dbPath, "test", "migrate:status")
	if code != 0 {
		t.Fatalf("goat migrate:status after = exit %d", code)
	}
	if !strings.Contains(stdout, "applied") || strings.Contains(stdout, "pending") {
		t.Fatalf("status after migrate = %q, want only applied rows", stdout)
	}
}

func TestGoatRollbackUndoesLastBatch(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "rollback.sqlite")

	if _, stderr, code := runGoat(t, dbPath, "test", "migrate"); code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}

	stdout, stderr, code := runGoatInput(t, dbPath, "test", "y\n", "migrate:rollback")
	if code != 0 {
		t.Fatalf("goat migrate:rollback = exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "Rolled back:") {
		t.Fatalf("rollback output = %q, want a Rolled back line", stdout)
	}

	stdout, _, code = runGoatInput(t, dbPath, "test", "y\n", "migrate:rollback")
	if code != 0 {
		t.Fatalf("second rollback = exit %d", code)
	}
	if !strings.Contains(stdout, "Nothing to roll back") {
		t.Fatalf("second rollback output = %q, want Nothing to roll back", stdout)
	}

	stdout, _, code = runGoat(t, dbPath, "test", "migrate:status")
	if code != 0 {
		t.Fatalf("status after rollback = exit %d", code)
	}
	if strings.Contains(stdout, "applied") {
		t.Fatalf("status after rollback = %q, want no applied rows", stdout)
	}
}

func TestGoatMigrateRefusesProductionWithoutForce(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "production.sqlite")

	stdout, stderr, code := runGoat(t, dbPath, "production", "migrate")
	if code == 0 {
		t.Fatalf("goat migrate in production without --force = exit 0, want failure (stdout=%q)", stdout)
	}
	if !strings.Contains(stderr+stdout, "--force") {
		t.Fatalf("refusal should name --force, got stdout=%q stderr=%q", stdout, stderr)
	}

	// The refusal must happen before any schema change.
	statusOut, _, code := runGoat(t, dbPath, "test", "migrate:status")
	if code != 0 {
		t.Fatalf("status after refusal = exit %d", code)
	}
	if strings.Contains(statusOut, "applied") {
		t.Fatalf("production refusal still migrated: %q", statusOut)
	}
}

func TestGoatMigrateForceRunsInProduction(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "production-force.sqlite")

	stdout, stderr, code := runGoat(t, dbPath, "production", "migrate", "--force")
	if code != 0 {
		t.Fatalf("goat migrate --force = exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "Migrated:") {
		t.Fatalf("forced migrate output = %q, want a Migrated line", stdout)
	}
}

// A rollback deletes schema, so it asks first. Answering "n" must leave the
// database untouched instead of rolling back the last batch anyway.
func TestGoatRollbackCancelsOnNo(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "rollback-no.sqlite")

	if _, stderr, code := runGoat(t, dbPath, "test", "migrate"); code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}

	stdout, stderr, code := runGoatInput(t, dbPath, "test", "n\n", "migrate:rollback")
	if code != 0 {
		t.Fatalf("goat migrate:rollback with n = exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "cancelled") {
		t.Fatalf("rollback output = %q, want a cancellation line", stdout)
	}

	status, _, code := runGoat(t, dbPath, "test", "migrate:status")
	if code != 0 {
		t.Fatalf("status after cancelled rollback = exit %d", code)
	}
	if !strings.Contains(status, "applied") {
		t.Fatalf("cancelled rollback still changed the schema: %q", status)
	}
}

func TestGoatRollbackProceedsOnYes(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "rollback-yes.sqlite")

	if _, stderr, code := runGoat(t, dbPath, "test", "migrate"); code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}

	stdout, stderr, code := runGoatInput(t, dbPath, "test", "yes\n", "migrate:rollback")
	if code != 0 {
		t.Fatalf("goat migrate:rollback with yes = exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "Rolled back:") {
		t.Fatalf("rollback output = %q, want a Rolled back line", stdout)
	}

	status, _, code := runGoat(t, dbPath, "test", "migrate:status")
	if code != 0 {
		t.Fatalf("status after rollback = exit %d", code)
	}
	if strings.Contains(status, "applied") {
		t.Fatalf("confirmed rollback left applied rows: %q", status)
	}
}

// --force is the non-interactive path, including in production where the
// existing guard also uses it.
func TestGoatRollbackForceSkipsPrompt(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "rollback-force.sqlite")

	if _, stderr, code := runGoat(t, dbPath, "test", "migrate"); code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}

	stdout, stderr, code := runGoatInput(t, dbPath, "test", "", "migrate:rollback", "--force")
	if code != 0 {
		t.Fatalf("goat migrate:rollback --force = exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "Rolled back:") {
		t.Fatalf("forced rollback output = %q, want a Rolled back line", stdout)
	}
	if strings.Contains(stdout, "[y/N]") {
		t.Fatalf("--force still prompted: %q", stdout)
	}
}

// Without a terminal and without --force, rollback must refuse rather than wait
// forever for an answer nothing will send.
func TestGoatRollbackWithoutStdinRefuses(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "rollback-eof.sqlite")

	if _, stderr, code := runGoat(t, dbPath, "test", "migrate"); code != 0 {
		t.Fatalf("goat migrate = exit %d, stderr=%s", code, stderr)
	}

	stdout, stderr, code := runGoatInput(t, dbPath, "test", "", "migrate:rollback")
	if code == 0 {
		t.Fatalf("rollback with closed stdin = exit 0, want refusal (stdout=%q)", stdout)
	}
	if !strings.Contains(stderr+stdout, "--force") {
		t.Fatalf("refusal should name --force, got stdout=%q stderr=%q", stdout, stderr)
	}

	status, _, code := runGoat(t, dbPath, "test", "migrate:status")
	if code != 0 {
		t.Fatalf("status after refused rollback = exit %d", code)
	}
	if !strings.Contains(status, "applied") {
		t.Fatalf("refused rollback still changed the schema: %q", status)
	}
}

// In production --force is still the way through, for both migrate and rollback.
func TestGoatRollbackForceRunsInProduction(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "production-rollback.sqlite")

	if _, stderr, code := runGoat(t, dbPath, "production", "migrate", "--force"); code != 0 {
		t.Fatalf("goat migrate --force = exit %d, stderr=%s", code, stderr)
	}

	stdout, stderr, code := runGoatInput(t, dbPath, "production", "", "migrate:rollback", "--force")
	if code != 0 {
		t.Fatalf("goat migrate:rollback --force in production = exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "Rolled back:") {
		t.Fatalf("production rollback output = %q, want a Rolled back line", stdout)
	}
}
