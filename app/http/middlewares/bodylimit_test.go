package middlewares

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"simple-api/app/http/controllers"

	"github.com/gin-gonic/gin"
)

func newBodyLimitEngine(limit int64) *gin.Engine {
	gin.SetMode(gin.TestMode)

	engine := gin.New()
	engine.Use(ValidatePostSize(limit))
	engine.POST("/json", func(c *gin.Context) {
		var payload struct {
			Name string `json:"name"`
		}
		if err := c.ShouldBindJSON(&payload); err != nil {
			controllers.ValidationFailed(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"name": payload.Name})
	})
	engine.POST("/any", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	return engine
}

func TestValidatePostSizeRejectsContentLength(t *testing.T) {
	engine := newBodyLimitEngine(1024)

	body := bytes.Repeat([]byte("a"), 2048)
	req := httptest.NewRequest(http.MethodPost, "/any", bytes.NewReader(body))
	if req.ContentLength != int64(len(body)) {
		t.Fatalf("test setup: ContentLength=%d", req.ContentLength)
	}

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d body=%s", w.Code, w.Body.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("expected JSON body, got %q: %v", w.Body.String(), err)
	}
	if payload["message"] != MessageRequestTooLarge {
		t.Fatalf("expected message %q, got %q", MessageRequestTooLarge, payload["message"])
	}
}

func TestValidatePostSizeRejectsChunkedBodyOnBind(t *testing.T) {
	engine := newBodyLimitEngine(1024)

	body := `{"name":"` + strings.Repeat("a", 2048) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/json", strings.NewReader(body))
	req.ContentLength = -1 // force the chunked / no Content-Length path
	req.Header.Set("Transfer-Encoding", "chunked")

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized chunked body, got %d body=%s", w.Code, w.Body.String())
	}

	var payload map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("expected JSON body, got %q: %v", w.Body.String(), err)
	}
	if payload["message"] != MessageRequestTooLarge {
		t.Fatalf("expected message %q, got %q", MessageRequestTooLarge, payload["message"])
	}
}

func TestValidatePostSizeAllowsBodyUnderLimit(t *testing.T) {
	engine := newBodyLimitEngine(1024)

	req := httptest.NewRequest(http.MethodPost, "/json", strings.NewReader(`{"name":"ok"}`))
	req.ContentLength = -1

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestDefaultMaxBodySizeIsOneMiB(t *testing.T) {
	if DefaultMaxBodySize != 1024*1024 {
		t.Fatalf("DefaultMaxBodySize = %d, want 1048576", DefaultMaxBodySize)
	}
}
