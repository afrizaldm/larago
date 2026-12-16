package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"simple-api/app/http/controllers"
	"simple-api/app/http/middlewares"
	"simple-api/app/models"
	"simple-api/boostrap/module/logger"
	"simple-api/config"
	"simple-api/database/migrations"
	"simple-api/database/migrator"

	"github.com/gin-gonic/gin"
)

type apiResponse struct {
	Message      string              `json:"message"`
	Token        string              `json:"token"`
	RefreshToken string              `json:"refresh_token"`
	Errors       map[string][]string `json:"errors"`
	User         json.RawMessage     `json:"user"`
	Car          struct {
		ID    uint   `json:"id"`
		Name  string `json:"name"`
		Plate string `json:"plate"`
	} `json:"car"`
	Cars  []json.RawMessage `json:"cars"`
	Users []struct {
		Email string `json:"email"`
	} `json:"users"`
	Count   int `json:"count"`
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
}

func setup(t *testing.T) *httptest.Server {
	t.Helper()

	t.Setenv("APP_ENV", "test")
	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DATABASE", filepath.Join(t.TempDir(), "test.sqlite"))
	t.Setenv("APP_SECRET_KEY", "test-secret")
	t.Setenv("APP_PUBLIC", "public")
	t.Setenv("APP_ACTIVE_LOGGING", "false")
	t.Setenv("LOG_CHANNEL", "")
	gin.SetMode(gin.TestMode)

	config.Reset()
	models.Reset()
	logger.Reset()
	middlewares.DefaultLoginLimiter.Reset()

	srv, err := Boot()
	if err != nil {
		t.Fatalf("boot: %v", err)
	}

	if _, err := migrator.Up(models.DB.DB, migrations.All()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	t.Cleanup(func() {
		models.Reset()
		logger.Reset()
	})

	return httptest.NewServer(srv.Engine)
}

func doJSON(t *testing.T, method, url string, body any, token string) (*http.Response, apiResponse) {
	t.Helper()

	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}

	req, err := http.NewRequest(method, url, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	var decoded apiResponse
	json.NewDecoder(resp.Body).Decode(&decoded)
	resp.Body.Close()

	return resp, decoded
}

func TestAuthPathsAndCarCRUD(t *testing.T) {
	server := setup(t)
	defer server.Close()

	resp, _ := doJSON(t, http.MethodGet, server.URL+"/api/ping", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ping: expected 200, got %d", resp.StatusCode)
	}

	resp, _ = doJSON(t, http.MethodGet, server.URL+"/api/cars", nil, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cars without token: expected 401, got %d", resp.StatusCode)
	}

	resp, _ = doJSON(t, http.MethodPost, server.URL+"/api/auth/register", map[string]string{
		"name": "Rina", "email": "Rina@Example.test", "password": "secret123",
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d", resp.StatusCode)
	}

	resp, login := doJSON(t, http.MethodPost, server.URL+"/api/auth/login", map[string]string{
		"email": "rina@example.test", "password": "wrong-pass",
	}, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: expected 401, got %d", resp.StatusCode)
	}

	resp, login = doJSON(t, http.MethodPost, server.URL+"/api/auth/login", map[string]string{
		"email": "rina@example.test", "password": "secret123",
	}, "")
	if resp.StatusCode != http.StatusOK || login.Token == "" {
		t.Fatalf("login: expected 200 with token, got %d token=%q", resp.StatusCode, login.Token)
	}
	if login.RefreshToken != "" {
		t.Fatalf("login: refresh_token should be absent, got %q", login.RefreshToken)
	}

	// The old aliases are still alive.
	resp, alias := doJSON(t, http.MethodPost, server.URL+"/api/login", map[string]string{
		"email": "rina@example.test", "password": "secret123",
	}, "")
	if resp.StatusCode != http.StatusOK || alias.Token == "" {
		t.Fatalf("old login alias: expected 200 with token, got %d", resp.StatusCode)
	}

	resp, invalid := doJSON(t, http.MethodPost, server.URL+"/api/cars", map[string]string{}, login.Token)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid car: expected 422, got %d", resp.StatusCode)
	}
	if invalid.Message != "The given data was invalid." || len(invalid.Errors["name"]) == 0 {
		t.Fatalf("invalid car envelope: %#v", invalid)
	}

	resp, created := doJSON(t, http.MethodPost, server.URL+"/api/cars", map[string]string{
		"name": "Toyota Avanza", "plate": "B 1234 XY",
	}, login.Token)
	if resp.StatusCode != http.StatusCreated || created.Car.ID == 0 {
		t.Fatalf("create car: expected 201 with id, got %d", resp.StatusCode)
	}

	resp, missing := doJSON(t, http.MethodGet, server.URL+"/api/cars/999", nil, login.Token)
	if resp.StatusCode != http.StatusNotFound || missing.Message != "Car not found" {
		t.Fatalf("missing car: expected 404 Car not found, got %d %q", resp.StatusCode, missing.Message)
	}

	resp, updated := doJSON(t, http.MethodPut, server.URL+"/api/cars/1", map[string]string{
		"name": "Toyota Innova", "plate": "B 4321 XY",
	}, login.Token)
	if resp.StatusCode != http.StatusOK || updated.Car.Name != "Toyota Innova" {
		t.Fatalf("update car: expected 200 updated name, got %d %q", resp.StatusCode, updated.Car.Name)
	}

	resp, _ = doJSON(t, http.MethodDelete, server.URL+"/api/cars/1", nil, login.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete car: expected 200, got %d", resp.StatusCode)
	}
}

func TestUnknownRouteReturnsJSON404(t *testing.T) {
	server := setup(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/nope")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d body=%s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("expected JSON 404, got Content-Type %q body=%s", ct, body)
	}
	payload := map[string]string{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("expected JSON body: %v", err)
	}
	if payload["message"] != "Not found" {
		t.Fatalf("expected message Not found, got %q", payload["message"])
	}
}

func TestSessionAuthWithoutViews(t *testing.T) {
	server := setup(t)
	defer server.Close()

	resp, _ := doJSON(t, http.MethodPost, server.URL+"/api/auth/register", map[string]string{
		"name": "Session User", "email": "session@example.test", "password": "secret123",
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d", resp.StatusCode)
	}

	form := url.Values{"email": {"  SESSION@Example.test "}, "password": {"secret123"}}
	resp, err := http.PostForm(server.URL+"/auth/login", form)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session login: expected 200, got %d", resp.StatusCode)
	}

	cookies := resp.Cookies()
	if len(cookies) == 0 {
		t.Fatal("session login did not set a cookie")
	}

	req, _ := http.NewRequest(http.MethodGet, server.URL+"/auth/check", nil)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	check, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Body.Close()
	if check.StatusCode != http.StatusOK {
		t.Fatalf("auth check with session: expected 200, got %d", check.StatusCode)
	}

	root, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Body.Close()
	if root.StatusCode != http.StatusOK {
		t.Fatalf("root: expected 200 without views, got %d", root.StatusCode)
	}
	if !strings.HasPrefix(root.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("root: expected JSON, got %q", root.Header.Get("Content-Type"))
	}
}

func TestWebLogoutOnlyAcceptsPost(t *testing.T) {
	server := setup(t)
	defer server.Close()

	resp, _ := doJSON(t, http.MethodPost, server.URL+"/api/auth/register", map[string]string{
		"name": "Logout User", "email": "logout@example.test", "password": "secret123",
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d", resp.StatusCode)
	}

	form := url.Values{"email": {"logout@example.test"}, "password": {"secret123"}}
	resp, err := http.PostForm(server.URL+"/auth/login", form)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session login: expected 200, got %d", resp.StatusCode)
	}
	cookies := resp.Cookies()
	if len(cookies) == 0 {
		t.Fatal("session login did not set a cookie")
	}

	getResp, err := http.Get(server.URL + "/auth/logout")
	if err != nil {
		t.Fatal(err)
	}
	getBody, _ := io.ReadAll(getResp.Body)
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /auth/logout: expected 405, got %d body=%s", getResp.StatusCode, getBody)
	}

	logoutReq, err := http.NewRequest(http.MethodPost, server.URL+"/auth/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range cookies {
		logoutReq.AddCookie(cookie)
	}

	postResp, err := http.DefaultClient.Do(logoutReq)
	if err != nil {
		t.Fatal(err)
	}
	postBody, _ := io.ReadAll(postResp.Body)
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /auth/logout: expected 200, got %d body=%s", postResp.StatusCode, postBody)
	}

	var payload map[string]string
	if err := json.Unmarshal(postBody, &payload); err != nil {
		t.Fatalf("POST /auth/logout: expected JSON, got %q: %v", postBody, err)
	}
	if payload["message"] != "Logout successful" {
		t.Fatalf("POST /auth/logout: expected logout message, got %q", payload["message"])
	}

	cleared := false
	for _, cookie := range postResp.Cookies() {
		if cookie.Name != "larago-session" {
			continue
		}
		cleared = cookie.MaxAge < 0 || cookie.Value == ""
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
			t.Fatalf("logout cookie lost attributes: HttpOnly=%v SameSite=%v", cookie.HttpOnly, cookie.SameSite)
		}
	}
	if !cleared {
		t.Fatalf("POST /auth/logout: expected a clearing session cookie, got %v", postResp.Cookies())
	}
}

func TestAPILogoutExpiresSessionCookieWithAttributes(t *testing.T) {
	server := setup(t)
	defer server.Close()

	_, token := registerAndLogin(t, server, "API Logout", "api-logout@example.test", "secret123")

	resp, body := doJSON(t, http.MethodPost, server.URL+"/api/auth/logout", nil, token)
	if resp.StatusCode != http.StatusOK || body.Message != "Logged out" {
		t.Fatalf("POST /api/auth/logout: expected 200 Logged out, got %d %q", resp.StatusCode, body.Message)
	}

	for _, cookie := range resp.Cookies() {
		if cookie.Name != "larago-session" {
			continue
		}
		if cookie.MaxAge >= 0 {
			t.Fatalf("API logout cookie not expired: MaxAge=%d", cookie.MaxAge)
		}
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
			t.Fatalf("API logout cookie lost attributes: HttpOnly=%v SameSite=%v", cookie.HttpOnly, cookie.SameSite)
		}
		return
	}
	t.Fatalf("POST /api/auth/logout: no session cookie, got %v", resp.Cookies())
}

func TestVersionEndpoint(t *testing.T) {
	server := setup(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/version")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("version: expected 200, got %d", resp.StatusCode)
	}
	payload := map[string]string{}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("version: expected JSON: %v", err)
	}
	if _, ok := payload["version"]; !ok {
		t.Fatalf("version: missing version field: %#v", payload)
	}
	if _, ok := payload["build_time"]; !ok {
		t.Fatalf("version: missing build_time field: %#v", payload)
	}
}

func TestRequestIDHeaderPresent(t *testing.T) {
	server := setup(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/ping")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("X-Request-ID") == "" {
		t.Fatal("expected X-Request-ID header")
	}

	req, _ := http.NewRequest(http.MethodGet, server.URL+"/api/ping", nil)
	req.Header.Set("X-Request-ID", "test-123")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.Header.Get("X-Request-ID") != "test-123" {
		t.Fatalf("expected forwarded request id, got %q", resp2.Header.Get("X-Request-ID"))
	}
}

func TestSecurityHeadersOnAPI(t *testing.T) {
	server := setup(t)
	defer server.Close()

	for _, path := range []string{"/api/ping", "/api/nope"} {
		resp, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s: missing nosniff header", path)
		}
		if resp.Header.Get("X-Frame-Options") != "DENY" {
			t.Fatalf("%s: missing DENY header", path)
		}
	}
}

// Liveness must not depend on the database: closing the pool keeps /health at
// 200, while readiness reports the dependency as down.
func TestHealthLivenessSurvivesClosedDatabase(t *testing.T) {
	server := setup(t)
	defer server.Close()

	sqlDB, err := models.DB.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(server.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("liveness with closed database: expected 200, got %d", resp.StatusCode)
	}
	payload := map[string]string{}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("liveness: expected JSON: %v", err)
	}
	if payload["status"] != "ok" || len(payload) != 1 {
		t.Fatalf("liveness with closed database = %#v, want only status ok", payload)
	}

	ready, err := http.Get(server.URL + "/health/ready")
	if err != nil {
		t.Fatal(err)
	}
	defer ready.Body.Close()
	if ready.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("readiness with closed database: expected 503, got %d", ready.StatusCode)
	}
	var readiness struct {
		Status string            `json:"status"`
		Checks map[string]string `json:"checks"`
	}
	if err := json.NewDecoder(ready.Body).Decode(&readiness); err != nil {
		t.Fatalf("readiness: expected JSON: %v", err)
	}
	if readiness.Status != "error" || readiness.Checks["database"] != "down" || readiness.Checks["migrations"] != "unknown" {
		t.Fatalf("readiness with closed database = %#v, want error with database down", readiness)
	}
}

func TestHealthEndpoint(t *testing.T) {
	server := setup(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health: expected 200, got %d", resp.StatusCode)
	}
	payload := map[string]string{}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("health: expected JSON: %v", err)
	}
	if payload["status"] != "ok" {
		t.Fatalf("health: expected ok, got %#v", payload)
	}
}

func registerAndLogin(t *testing.T, server *httptest.Server, name, email, password string) (uint, string) {
	t.Helper()

	resp, body := doJSON(t, http.MethodPost, server.URL+"/api/auth/register", map[string]string{
		"name": name, "email": email, "password": password,
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register %s: expected 201, got %d (%s)", email, resp.StatusCode, body.Message)
	}

	var created struct {
		ID uint `json:"id"`
	}
	if err := json.Unmarshal(body.User, &created); err != nil {
		t.Fatalf("register %s: decode user: %v", email, err)
	}

	resp, login := doJSON(t, http.MethodPost, server.URL+"/api/auth/login", map[string]string{
		"email": email, "password": password,
	}, "")
	if resp.StatusCode != http.StatusOK || login.Token == "" {
		t.Fatalf("login %s: expected 200 with token, got %d", email, resp.StatusCode)
	}

	return created.ID, login.Token
}

// An id that is not a number must be a 404, never SQL. Before the fix
// "0 OR 1=1" went through GORM as a raw string and returned another row.
func TestUserShowOnlyAcceptsOwnNumericID(t *testing.T) {
	server := setup(t)
	defer server.Close()

	aliceID, aliceToken := registerAndLogin(t, server, "Alice", "alice@example.test", "secret123")
	bobID, _ := registerAndLogin(t, server, "Bob", "bob@example.test", "secret123")

	for _, param := range []string{
		"0%20OR%201=1",
		"0%20OR%20email%20LIKE%20'%25'",
		"abc",
		"1.5",
		fmt.Sprintf("%d", bobID),
	} {
		resp, body := doJSON(t, http.MethodGet, server.URL+"/api/users/"+param, nil, aliceToken)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET /api/users/%s: expected 404, got %d body=%s", param, resp.StatusCode, body.Message)
		}
	}

	resp, body := doJSON(t, http.MethodGet, fmt.Sprintf("%s/api/users/%d", server.URL, aliceID), nil, aliceToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET own user: expected 200, got %d", resp.StatusCode)
	}
	var shown struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(body.User, &shown); err != nil {
		t.Fatalf("GET own user: decode: %v", err)
	}
	if shown.Email != "alice@example.test" {
		t.Fatalf("GET own user: got email %q", shown.Email)
	}

	resp, list := doJSON(t, http.MethodGet, server.URL+"/api/users", nil, aliceToken)
	if resp.StatusCode != http.StatusOK || list.Count != 1 || len(list.Users) != 1 {
		t.Fatalf("GET /api/users: expected only the caller, got %d count=%d", resp.StatusCode, list.Count)
	}
	if list.Users[0].Email != "alice@example.test" {
		t.Fatalf("GET /api/users: leaked %q", list.Users[0].Email)
	}
}

func TestRegisterPasswordLongerThanBcryptLimitIsRejected(t *testing.T) {
	server := setup(t)
	defer server.Close()

	tooLong := strings.Repeat("a", 73)
	resp, body := doJSON(t, http.MethodPost, server.URL+"/api/auth/register", map[string]string{
		"name": "Long", "email": "long@example.test", "password": tooLong,
	}, "")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("73-byte password: expected 422, got %d", resp.StatusCode)
	}
	if len(body.Errors["password"]) == 0 {
		t.Fatalf("73-byte password: expected a password error, got %#v", body.Errors)
	}

	atLimit := strings.Repeat("a", 72)
	resp, _ = doJSON(t, http.MethodPost, server.URL+"/api/auth/register", map[string]string{
		"name": "Limit", "email": "limit@example.test", "password": atLimit,
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("72-byte password: expected 201, got %d", resp.StatusCode)
	}

	// 18 emoji (4 bytes each) plus 8 letters = 26 runes, 80 bytes: the rune
	// validator passes it, so the byte check must answer 422, not let bcrypt fail with 500.
	multibyte := strings.Repeat("🚀", 18) + "abcdefgh"
	if len(multibyte) <= 72 {
		t.Fatalf("test password must exceed 72 bytes, got %d", len(multibyte))
	}
	resp, body = doJSON(t, http.MethodPost, server.URL+"/api/auth/register", map[string]string{
		"name": "Emoji", "email": "emoji@example.test", "password": multibyte,
	}, "")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("80-byte multibyte password: expected 422, got %d", resp.StatusCode)
	}
	if len(body.Errors["password"]) == 0 {
		t.Fatalf("80-byte multibyte password: expected a password error, got %#v", body.Errors)
	}

	resp, _ = doJSON(t, http.MethodPost, server.URL+"/api/auth/login", map[string]string{
		"email": "limit@example.test", "password": multibyte,
	}, "")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("long multibyte login: expected 422, got %d", resp.StatusCode)
	}
}

// User A must not read, update or delete user B's cars.
func TestCarOwnershipIsolation(t *testing.T) {
	server := setup(t)
	defer server.Close()

	_, aliceToken := registerAndLogin(t, server, "Alice", "alice@example.test", "secret123")
	resp, created := doJSON(t, http.MethodPost, server.URL+"/api/cars", map[string]string{
		"name": "Alice Car", "plate": "B 1 A",
	}, aliceToken)
	if resp.StatusCode != http.StatusCreated || created.Car.ID == 0 {
		t.Fatalf("create car: expected 201 with id, got %d", resp.StatusCode)
	}

	_, bobToken := registerAndLogin(t, server, "Bob", "bob@example.test", "secret123")
	carURL := fmt.Sprintf("%s/api/cars/%d", server.URL, created.Car.ID)

	if resp, list := doJSON(t, http.MethodGet, server.URL+"/api/cars", nil, bobToken); resp.StatusCode != http.StatusOK || list.Count != 0 {
		t.Fatalf("bob index: expected 0 cars, got %d count=%d", resp.StatusCode, list.Count)
	}

	checks := []struct {
		method string
		body   any
	}{
		{http.MethodGet, nil},
		{http.MethodPut, map[string]string{"name": "Hijacked", "plate": "B 9 Z"}},
		{http.MethodDelete, nil},
	}
	for _, check := range checks {
		resp, body := doJSON(t, check.method, carURL, check.body, bobToken)
		if resp.StatusCode != http.StatusNotFound || body.Message != "Car not found" {
			t.Fatalf("%s another user's car: expected 404 Car not found, got %d %q", check.method, resp.StatusCode, body.Message)
		}
	}

	resp, own := doJSON(t, http.MethodGet, carURL, nil, aliceToken)
	if resp.StatusCode != http.StatusOK || own.Car.Name != "Alice Car" {
		t.Fatalf("alice show: expected her unchanged car, got %d %q", resp.StatusCode, own.Car.Name)
	}
}

func TestCarIndexIsPaginated(t *testing.T) {
	server := setup(t)
	defer server.Close()

	_, token := registerAndLogin(t, server, "Paginated", "pages@example.test", "secret123")
	for i := 1; i <= 3; i++ {
		resp, _ := doJSON(t, http.MethodPost, server.URL+"/api/cars", map[string]string{
			"name": fmt.Sprintf("Car %d", i), "plate": fmt.Sprintf("B %d X", i),
		}, token)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create car %d: expected 201, got %d", i, resp.StatusCode)
		}
	}

	resp, first := doJSON(t, http.MethodGet, server.URL+"/api/cars?per_page=2&page=1", nil, token)
	if resp.StatusCode != http.StatusOK || len(first.Cars) != 2 || first.Count != 3 || first.Page != 1 || first.PerPage != 2 {
		t.Fatalf("page 1: got %d cars=%d count=%d page=%d per_page=%d", resp.StatusCode, len(first.Cars), first.Count, first.Page, first.PerPage)
	}

	_, second := doJSON(t, http.MethodGet, server.URL+"/api/cars?per_page=2&page=2", nil, token)
	if len(second.Cars) != 1 {
		t.Fatalf("page 2: expected 1 car, got %d", len(second.Cars))
	}

	_, capped := doJSON(t, http.MethodGet, server.URL+"/api/cars?per_page=1000", nil, token)
	if capped.PerPage != 100 || len(capped.Cars) != 3 {
		t.Fatalf("per_page cap: got per_page=%d cars=%d", capped.PerPage, len(capped.Cars))
	}

	// A page past MaxPage is clamped; it must not overflow the offset and wrap
	// back to the first rows (or fail on MySQL/Postgres).
	_, huge := doJSON(t, http.MethodGet, server.URL+"/api/cars?page=9223372036854775807&per_page=100", nil, token)
	if huge.Page != controllers.MaxPage || len(huge.Cars) != 0 || huge.Count != 3 {
		t.Fatalf("huge page: got page=%d cars=%d count=%d, want page=%d cars=0", huge.Page, len(huge.Cars), huge.Count, controllers.MaxPage)
	}
}

func TestWrongMethodReturnsJSON405(t *testing.T) {
	server := setup(t)
	defer server.Close()

	for _, tc := range []struct{ method, path string }{
		{http.MethodDelete, "/api/users"},
		{http.MethodPost, "/api/ping"},
	} {
		resp, body := doJSON(t, tc.method, server.URL+tc.path, nil, "")
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s: expected 405, got %d", tc.method, tc.path, resp.StatusCode)
		}
		if body.Message != "Method not allowed" {
			t.Fatalf("%s %s: expected Method not allowed, got %q", tc.method, tc.path, body.Message)
		}
	}
}
