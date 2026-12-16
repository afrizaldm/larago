package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// Forget is what the login handlers call after a correct password. It must
// drop that client's counter without touching anyone else's.
func TestForgetClearsOnlyOneClientKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	limiter := NewLoginLimiter(1, time.Minute)
	engine := gin.New()
	engine.Use(limiter.Middleware())
	engine.GET("/", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	hit := func(addr string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec.Code
	}

	if got := hit("198.51.100.1:1000"); got != http.StatusOK {
		t.Fatalf("first hit = %d, want 200", got)
	}
	if got := hit("198.51.100.1:1001"); got != http.StatusTooManyRequests {
		t.Fatalf("second hit for the same client = %d, want 429", got)
	}
	if got := hit("198.51.100.2:1000"); got != http.StatusOK {
		t.Fatalf("first hit for another client = %d, want 200", got)
	}

	limiter.Forget("198.51.100.1")

	if got := hit("198.51.100.1:1002"); got != http.StatusOK {
		t.Fatalf("hit after Forget = %d, want 200", got)
	}
	if got := hit("198.51.100.2:1001"); got != http.StatusTooManyRequests {
		t.Fatalf("other client counter changed by Forget: got %d, want 429", got)
	}
}

// ResetLoginAttempts reads the limiter and key that the middleware stored on the
// request. On its own it must do nothing rather than panic.
func TestResetLoginAttemptsWithoutLimiterIsSafe(t *testing.T) {
	gin.SetMode(gin.TestMode)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	ResetLoginAttempts(c)
}
