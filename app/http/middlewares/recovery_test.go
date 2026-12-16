package middlewares

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"simple-api/boostrap/module/logger"

	"github.com/gin-gonic/gin"
)

func captureErrorLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	previous := logger.ErrorWriter
	buffer := &bytes.Buffer{}
	logger.ErrorWriter = buffer
	t.Cleanup(func() { logger.ErrorWriter = previous })

	return buffer
}

func TestRecoveryReturns500JSONWithoutDetails(t *testing.T) {
	logged := captureErrorLog(t)
	gin.SetMode(gin.TestMode)

	engine := gin.New()
	engine.Use(RequestID())
	engine.Use(Recovery())
	engine.GET("/boom", func(c *gin.Context) {
		panic("db password leaked")
	})

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set(RequestIDHeader, "req-123")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if w.Header().Get(RequestIDHeader) != "req-123" {
		t.Fatalf("expected request id header, got %q", w.Header().Get(RequestIDHeader))
	}

	var payload map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("expected JSON body, got %q: %v", w.Body.String(), err)
	}
	if payload["message"] != "Server error" {
		t.Fatalf("expected message Server error, got %q", payload["message"])
	}
	if strings.Contains(w.Body.String(), "db password leaked") {
		t.Fatalf("response leaked panic detail: %s", w.Body.String())
	}

	line := strings.TrimSpace(logged.String())
	if line == "" {
		t.Fatal("expected one error log line on stderr")
	}
	if strings.Count(line, "\n") != 0 {
		t.Fatalf("expected single line log, got %q", line)
	}

	var entry map[string]interface{}
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		t.Fatalf("expected JSON log line, got %q: %v", line, err)
	}
	if entry["level"] != "error" {
		t.Fatalf("expected level error, got %v", entry["level"])
	}
	if entry["request_id"] != "req-123" {
		t.Fatalf("expected request_id req-123, got %v", entry["request_id"])
	}
	if !strings.Contains(entry["error"].(string), "db password leaked") {
		t.Fatalf("expected error field with panic value, got %v", entry["error"])
	}
	if entry["stack"] == "" || entry["stack"] == nil {
		t.Fatalf("expected stack field, got %v", entry["stack"])
	}
}

func TestRecoveryDoesNotOverwriteSentResponse(t *testing.T) {
	logged := captureErrorLog(t)
	gin.SetMode(gin.TestMode)

	engine := gin.New()
	engine.Use(Recovery())
	engine.GET("/partial", func(c *gin.Context) {
		c.String(http.StatusOK, "partial")
		panic("after write")
	})

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/partial", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 kept, got %d", w.Code)
	}
	if w.Body.String() != "partial" {
		t.Fatalf("expected partial body kept, got %q", w.Body.String())
	}
	if !strings.Contains(logged.String(), "after write") {
		t.Fatalf("expected panic logged, got %q", logged.String())
	}
}
