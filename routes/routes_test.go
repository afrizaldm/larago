package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"simple-api/app/http/controllers"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
)

func TestResourceParameterIsSingular(t *testing.T) {
	cases := map[string]string{
		"/cars":       "car",
		"/users":      "user",
		"/categories": "category",
	}

	for uri, want := range cases {
		if got := resourceParameter(uri); got != want {
			t.Errorf("resourceParameter(%q) = %q, want %q", uri, got, want)
		}
	}
}

func newTestEngine() *Engine {
	gin.SetMode(gin.TestMode)
	engine := &Engine{Engine: gin.New()}
	engine.MethodNotAllowed()
	return engine
}

func serve(engine *Engine, method, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder
}

func TestAPIRoutesAreRegistered(t *testing.T) {
	engine := newTestEngine()
	NewApi().Setup(engine)

	cases := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/api/", http.StatusOK},
		{http.MethodGet, "/api/ping", http.StatusOK},
		{http.MethodGet, "/api/cars", http.StatusUnauthorized},
		{http.MethodGet, "/api/cars/1", http.StatusUnauthorized},
		{http.MethodGet, "/api/users", http.StatusUnauthorized},
		{http.MethodGet, "/api/users/1", http.StatusUnauthorized},
		{http.MethodGet, "/api/auth/me", http.StatusUnauthorized},
	}

	for _, tc := range cases {
		if got := serve(engine, tc.method, tc.path).Code; got != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestWebRoutesAreRegistered(t *testing.T) {
	engine := newTestEngine()
	store := cookie.NewStore([]byte("test-session-secret"))
	engine.Use(sessions.Sessions("larago-session", store))
	NewWeb().Setup(engine)

	cases := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/", http.StatusOK},
		{http.MethodGet, "/ping", http.StatusOK},
		// No database is booted in this package, so readiness reports it down.
		{http.MethodGet, "/health", http.StatusOK},
		{http.MethodGet, "/health/ready", http.StatusServiceUnavailable},
		{http.MethodPost, "/auth/logout", http.StatusUnauthorized},
		{http.MethodGet, "/auth/check", http.StatusUnauthorized},
	}

	for _, tc := range cases {
		if got := serve(engine, tc.method, tc.path).Code; got != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestWrongMethodAnswersJSON405(t *testing.T) {
	engine := newTestEngine()
	NewApi().Setup(engine)

	recorder := serve(engine, http.MethodDelete, "/api/users")
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE /api/users = %d, want 405", recorder.Code)
	}

	var payload map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("405 body is not JSON: %q", recorder.Body.String())
	}
	if payload["message"] != "Method not allowed" {
		t.Fatalf("405 message = %q", payload["message"])
	}
}

func TestResourceRoutesIncludeCreateAndEdit(t *testing.T) {
	engine := newTestEngine()
	engine.RESOURCES("/photos", &controllers.ControllerResources{})

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/photos"},
		{http.MethodGet, "/photos/create"},
		{http.MethodPost, "/photos"},
		{http.MethodGet, "/photos/7"},
		{http.MethodGet, "/photos/7/edit"},
		{http.MethodPut, "/photos/7"},
		{http.MethodPatch, "/photos/7"},
		{http.MethodDelete, "/photos/7"},
	}

	for _, tc := range cases {
		if got := serve(engine, tc.method, tc.path).Code; got != http.StatusOK {
			t.Errorf("%s %s = %d, want 200", tc.method, tc.path, got)
		}
	}
}

func TestAPIResourceRoutesSkipCreateAndEdit(t *testing.T) {
	engine := newTestEngine()
	engine.API_RESOURCES("/items", &controllers.ControllerResources{})

	paths := map[string]bool{}
	for _, route := range engine.Routes() {
		paths[route.Method+" "+route.Path] = true
	}

	for _, missing := range []string{"GET /items/create", "GET /items/:item/edit"} {
		if paths[missing] {
			t.Errorf("API resource must not register %s", missing)
		}
	}
	for _, present := range []string{
		"GET /items", "POST /items", "GET /items/:item",
		"PUT /items/:item", "PATCH /items/:item", "DELETE /items/:item",
	} {
		if !paths[present] {
			t.Errorf("API resource is missing %s", present)
		}
	}
}

func TestGroupResourceRoutes(t *testing.T) {
	engine := newTestEngine()
	engine.Group("/admin").RESOURCES("/photos", &controllers.ControllerResources{})

	if got := serve(engine, http.MethodGet, "/admin/photos").Code; got != http.StatusOK {
		t.Errorf("GET /admin/photos = %d, want 200", got)
	}
	if got := serve(engine, http.MethodGet, "/admin/photos/create").Code; got != http.StatusOK {
		t.Errorf("GET /admin/photos/create = %d, want 200", got)
	}
}
