package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func proxyTestEngine(limiter *LoginLimiter) *gin.Engine {
	gin.SetMode(gin.TestMode)

	engine := gin.New()
	engine.Use(limiter.Middleware())
	engine.POST("/login", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	return engine
}

func serveLogin(engine *gin.Engine, remoteAddr, forwardedFor string) {
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = remoteAddr
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	engine.ServeHTTP(httptest.NewRecorder(), req)
}

func TestLoginLimiterTrustsForwardedForFromTrustedProxy(t *testing.T) {
	limiter := NewLoginLimiter(100, time.Minute)
	limiter.SetTrustedProxies([]string{"10.0.0.5"})
	engine := proxyTestEngine(limiter)

	serveLogin(engine, "10.0.0.5:1111", "203.0.113.1")
	serveLogin(engine, "10.0.0.5:2222", "203.0.113.2")

	if got := limiter.Count(); got != 2 {
		t.Fatalf("two client IPs behind one trusted proxy should be two keys, got %d", got)
	}
}

func TestLoginLimiterIgnoresForwardedForFromUntrustedProxy(t *testing.T) {
	limiter := NewLoginLimiter(100, time.Minute)
	limiter.SetTrustedProxies([]string{"10.0.0.5"})
	engine := proxyTestEngine(limiter)

	serveLogin(engine, "198.51.100.9:1111", "203.0.113.1")
	serveLogin(engine, "198.51.100.9:2222", "203.0.113.2")

	if got := limiter.Count(); got != 1 {
		t.Fatalf("spoofed X-Forwarded-For from untrusted peer must stay one key, got %d", got)
	}
}

func TestLoginLimiterWithoutTrustedProxyIgnoresForwardedFor(t *testing.T) {
	limiter := NewLoginLimiter(100, time.Minute)
	limiter.SetTrustedProxies(nil)
	engine := proxyTestEngine(limiter)

	serveLogin(engine, "198.51.100.9:1111", "203.0.113.1")
	serveLogin(engine, "198.51.100.9:2222", "203.0.113.2")

	if got := limiter.Count(); got != 1 {
		t.Fatalf("no trusted proxy means RemoteAddr only, got %d keys", got)
	}
}
