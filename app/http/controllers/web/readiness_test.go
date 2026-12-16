package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"

	"simple-api/app/models"
	"simple-api/database"
	"simple-api/database/migrations"
	"simple-api/database/migrator"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func readinessEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/health", Health)
	engine.GET("/health/ready", Ready)
	return engine
}

func getPath(engine *gin.Engine, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

// assertJSON compares the decoded body, so key order does not matter but every
// field, nesting level and array element does.
func assertJSON(t *testing.T, recorder *httptest.ResponseRecorder, want string) {
	t.Helper()

	var got, expected any
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not JSON: %v (%s)", err, recorder.Body.String())
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatalf("test expectation is not JSON: %v", err)
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("body = %s, want %s", recorder.Body.String(), want)
	}
}

// useTestDatabase points the global model at a throwaway SQLite file. No
// config or env is read, which keeps these tests focused on the probe.
func useTestDatabase(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "ready.sqlite")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	models.DB = &database.Database{DB: db}
	resetReadinessCache()

	t.Cleanup(func() {
		models.Reset()
		resetReadinessCache()
	})

	return db
}

func TestHealthIsLivenessOnly(t *testing.T) {
	models.Reset()
	resetReadinessCache()
	t.Cleanup(func() {
		models.Reset()
		resetReadinessCache()
	})

	recorder := getPath(readinessEngine(), "/health")
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /health without a database = %d, want 200", recorder.Code)
	}
	assertJSON(t, recorder, `{"status":"ok"}`)
}

func TestReadyWithoutDatabaseIs503(t *testing.T) {
	models.Reset()
	resetReadinessCache()
	t.Cleanup(func() {
		models.Reset()
		resetReadinessCache()
	})

	recorder := getPath(readinessEngine(), "/health/ready")
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/ready without a database = %d, want 503", recorder.Code)
	}
	assertJSON(t, recorder, `{"status":"error","checks":{"database":"down","migrations":"unknown"}}`)
}

func TestReadyReportsPendingMigrations(t *testing.T) {
	db := useTestDatabase(t)

	list := migrations.All()
	if len(list) < 2 {
		t.Fatalf("need at least two migrations for this test, got %d", len(list))
	}
	if _, err := migrator.Up(db, list[:1]); err != nil {
		t.Fatalf("apply first migration: %v", err)
	}

	recorder := getPath(readinessEngine(), "/health/ready")
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/ready with pending migrations = %d, want 503", recorder.Code)
	}

	pending := make([]string, 0, len(list)-1)
	for _, migration := range list[1:] {
		pending = append(pending, migration.Name())
	}
	want, err := json.Marshal(map[string]any{
		"status":  "error",
		"checks":  map[string]string{"database": "ok", "migrations": "pending"},
		"pending": pending,
	})
	if err != nil {
		t.Fatal(err)
	}

	assertJSON(t, recorder, string(want))
}

func TestReadyIsOKWhenSchemaIsCurrent(t *testing.T) {
	db := useTestDatabase(t)

	if _, err := migrator.Up(db, migrations.All()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	recorder := getPath(readinessEngine(), "/health/ready")
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /health/ready on a migrated database = %d, want 200", recorder.Code)
	}
	assertJSON(t, recorder, `{"status":"ok","checks":{"database":"ok","migrations":"ok"}}`)
}

// The probe must not run two queries per request: a migration applied inside
// the 5 second window stays invisible until the cache expires.
func TestReadyCachesTheProbeForFiveSeconds(t *testing.T) {
	db := useTestDatabase(t)

	list := migrations.All()
	if _, err := migrator.Up(db, list[:1]); err != nil {
		t.Fatalf("apply first migration: %v", err)
	}

	first := getPath(readinessEngine(), "/health/ready")
	if first.Code != http.StatusServiceUnavailable {
		t.Fatalf("first probe = %d, want 503 (pending)", first.Code)
	}

	if _, err := migrator.Up(db, list); err != nil {
		t.Fatalf("apply remaining migrations: %v", err)
	}

	// Schema is complete now, but the cached answer must still say pending.
	cached := getPath(readinessEngine(), "/health/ready")
	if cached.Code != http.StatusServiceUnavailable {
		t.Fatalf("probe inside the TTL = %d, want the cached 503", cached.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(cached.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	checks, _ := body["checks"].(map[string]any)
	if checks["migrations"] != "pending" {
		t.Fatalf("cached probe = %s, want migrations pending", cached.Body.String())
	}

	resetReadinessCache()

	fresh := getPath(readinessEngine(), "/health/ready")
	if fresh.Code != http.StatusOK {
		t.Fatalf("probe after cache reset = %d, want 200 (%s)", fresh.Code, fresh.Body.String())
	}
}

// A client that disconnects must not poison the cache: the probe runs on a
// context without cancellation, so a healthy database still yields 200 and the
// cached answer stays healthy for the next request.
func TestReadyIgnoresACancelledClientContext(t *testing.T) {
	db := useTestDatabase(t)

	if _, err := migrator.Up(db, migrations.All()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	request := httptest.NewRequest(http.MethodGet, "/health/ready", nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	readinessEngine().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /health/ready with a cancelled client context = %d, want 200 (%s)", recorder.Code, recorder.Body.String())
	}
	assertJSON(t, recorder, `{"status":"ok","checks":{"database":"ok","migrations":"ok"}}`)

	// Closing the pool proves the 200 above was cached: a re-probe would now
	// report the database as down.
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql pool: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close pool: %v", err)
	}

	if cached := getPath(readinessEngine(), "/health/ready"); cached.Code != http.StatusOK {
		t.Fatalf("cached readiness after client cancellation = %d, want the healthy 200 (%s)", cached.Code, cached.Body.String())
	}
}

// A status query that fails is not "no pending migrations": the instance must
// report unknown and stay out of rotation.
func TestReadyTreatsStatusErrorAsUnknown(t *testing.T) {
	useTestDatabase(t)

	original := migrationsStatus
	migrationsStatus = func(*gorm.DB, []migrator.Migration) ([]migrator.Entry, error) {
		return nil, errors.New("status query failed")
	}
	t.Cleanup(func() { migrationsStatus = original })

	recorder := getPath(readinessEngine(), "/health/ready")
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/ready with a failing status query = %d, want 503", recorder.Code)
	}
	assertJSON(t, recorder, `{"status":"error","checks":{"database":"ok","migrations":"unknown"}}`)
}
