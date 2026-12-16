package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"simple-api/routes"

	"github.com/gin-gonic/gin"
)

func TestNewServerStartsWithNoGlobalMiddleware(t *testing.T) {
	srv := NewServer()
	if srv.Engine == nil {
		t.Fatal("NewServer returned a nil engine")
	}
	if len(srv.Engine.Handlers) != 0 {
		t.Fatalf("global handlers = %d, want 0 (app.Boot installs them)", len(srv.Engine.Handlers))
	}
}

func TestSetupRoutesServesAPIPing(t *testing.T) {
	srv := NewServer().SetupRoutes(routes.NewApi())

	recorder := httptest.NewRecorder()
	srv.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/ping", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/ping = %d, want 200", recorder.Code)
	}
}

func TestStaticSkipsMissingDirectory(t *testing.T) {
	srv := NewServer()
	missing := filepath.Join(t.TempDir(), "missing")

	if got := srv.Static("/public", missing); got != srv {
		t.Fatal("Static must return the same server when the folder is missing")
	}
}

func TestStaticServesExistingFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := NewServer().Static("/public", dir)
	recorder := httptest.NewRecorder()
	srv.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/public/hello.txt", nil))

	if recorder.Code != http.StatusOK || recorder.Body.String() != "hi" {
		t.Fatalf("GET /public/hello.txt = %d %q, want 200 hi", recorder.Code, recorder.Body.String())
	}
}

func TestLoadHTMLGlobRendersTemplates(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("hello {{.}}"), 0o644); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	srv := NewServer().LoadHTMLGlob(filepath.Join(dir, "*.html"))
	srv.GET("/render", func(c *gin.Context) {
		c.HTML(http.StatusOK, "index.html", "world")
	})

	recorder := httptest.NewRecorder()
	srv.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/render", nil))

	if recorder.Code != http.StatusOK || recorder.Body.String() != "hello world" {
		t.Fatalf("rendered = %d %q, want 200 hello world", recorder.Code, recorder.Body.String())
	}
}
