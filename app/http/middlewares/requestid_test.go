package middlewares

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func requestIDEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)

	engine := gin.New()
	engine.Use(RequestID())
	engine.GET("/ping", func(c *gin.Context) {
		c.String(http.StatusOK, GetRequestID(c))
	})

	return engine
}

func requestWithID(value string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	if value != "" {
		req.Header.Set(RequestIDHeader, value)
	}
	w := httptest.NewRecorder()
	requestIDEngine().ServeHTTP(w, req)
	return w
}

func TestRequestIDAcceptsValidClientValue(t *testing.T) {
	want := "trace-abc_1.2:3"
	w := requestWithID(want)

	if got := w.Header().Get(RequestIDHeader); got != want {
		t.Fatalf("expected forwarded id %q, got %q", want, got)
	}
	if w.Body.String() != want {
		t.Fatalf("expected context id %q, got %q", want, w.Body.String())
	}
}

func TestRequestIDRejectsInvalidClientValues(t *testing.T) {
	cases := map[string]string{
		"too long": strings.Repeat("a", 129),
		"space":    "bad id with spaces",
		"newline":  "id\ninjected",
		"empty":    "",
	}

	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			w := requestWithID(raw)
			got := w.Header().Get(RequestIDHeader)

			if got == "" {
				t.Fatal("expected generated request id")
			}
			if raw != "" && got == raw {
				t.Fatalf("invalid id %q was forwarded", raw)
			}
			if !requestIDPattern.MatchString(got) {
				t.Fatalf("generated id %q does not match the allowed pattern", got)
			}
			if strings.ContainsAny(w.Body.String(), " \n") {
				t.Fatalf("invalid chars reached the context: %q", w.Body.String())
			}
		})
	}
}
