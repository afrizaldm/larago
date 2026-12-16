package web

import (
	"context"
	"net/http"
	"sync"
	"time"

	"simple-api/app/models"
	"simple-api/database"
	"simple-api/database/migrations"
	"simple-api/database/migrator"

	"github.com/gin-gonic/gin"
)

// readinessProbeTimeout bounds the database ping and the pending-migration
// query together, so a slow database cannot hold the probe until the server
// write timeout.
const readinessProbeTimeout = 2 * time.Second

// readinessCacheTTL keeps /health/ready from running two queries per request.
// Docker polls every 30 seconds, so a 5 second cache costs a few queries a
// minute and still notices migrations shortly after they change.
var readinessCacheTTL = 5 * time.Second

type readinessResult struct {
	status int
	body   gin.H
}

var readinessCache struct {
	mu      sync.Mutex
	db      *database.Database
	expires time.Time
	result  *readinessResult
}

// Ready is the readiness probe: the database must answer and every migration
// must be applied. It returns 503 when either check fails, so a load balancer
// stops sending traffic to an instance that cannot serve CRUD requests.
func Ready(c *gin.Context) {
	// The probe is cached, so its result must not depend on one client still
	// listening: a cancelled request would otherwise cache a false "database
	// down" 503 for the whole TTL.
	result := readinessProbe(context.WithoutCancel(c.Request.Context()))
	c.JSON(result.status, result.body)
}

// readinessProbe caches the last answer for readinessCacheTTL. The mutex is
// held while probing, so concurrent requests for an empty cache run one probe
// and the rest reuse its result.
func readinessProbe(ctx context.Context) readinessResult {
	readinessCache.mu.Lock()
	defer readinessCache.mu.Unlock()

	// A new *database.Database (tests, or a future reconnect) must never read
	// the previous pool's answer.
	if readinessCache.db == models.DB && readinessCache.result != nil && time.Now().Before(readinessCache.expires) {
		return *readinessCache.result
	}

	result := probeReadiness(ctx)
	readinessCache.db = models.DB
	readinessCache.result = &result
	readinessCache.expires = time.Now().Add(readinessCacheTTL)

	return result
}

// migrationsStatus reads applied migrations. It is a variable so a test can
// simulate a failing status query while the database ping still succeeds.
var migrationsStatus = migrator.Status

func probeReadiness(parent context.Context) readinessResult {
	databaseDown := readinessResult{
		status: http.StatusServiceUnavailable,
		body: gin.H{
			"status": "error",
			"checks": gin.H{"database": "down", "migrations": "unknown"},
		},
	}

	if models.DB == nil || models.DB.DB == nil {
		return databaseDown
	}
	sqlDB, err := models.DB.DB.DB()
	if err != nil {
		return databaseDown
	}

	ctx, cancel := context.WithTimeout(parent, readinessProbeTimeout)
	defer cancel()

	if err := sqlDB.PingContext(ctx); err != nil {
		return databaseDown
	}

	entries, err := migrationsStatus(models.DB.DB.WithContext(ctx), migrations.All())
	if err != nil {
		// Without a reliable status the instance must not be marked ready.
		return readinessResult{
			status: http.StatusServiceUnavailable,
			body: gin.H{
				"status": "error",
				"checks": gin.H{"database": "ok", "migrations": "unknown"},
			},
		}
	}

	pending := make([]string, 0)
	for _, entry := range entries {
		if !entry.Applied {
			pending = append(pending, entry.Version)
		}
	}
	if len(pending) > 0 {
		return readinessResult{
			status: http.StatusServiceUnavailable,
			body: gin.H{
				"status":  "error",
				"checks":  gin.H{"database": "ok", "migrations": "pending"},
				"pending": pending,
			},
		}
	}

	return readinessResult{
		status: http.StatusOK,
		body: gin.H{
			"status": "ok",
			"checks": gin.H{"database": "ok", "migrations": "ok"},
		},
	}
}

// resetReadinessCache drops the cached answer, for tests that change the schema
// inside the TTL window.
func resetReadinessCache() {
	readinessCache.mu.Lock()
	defer readinessCache.mu.Unlock()
	readinessCache.db = nil
	readinessCache.result = nil
	readinessCache.expires = time.Time{}
}
