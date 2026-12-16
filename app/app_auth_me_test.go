package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// GET /api/auth/me is the endpoint a JWT client uses to read the profile.
// It must return the caller's own row and never the password hash.
func TestAPIMeReturnsCurrentUser(t *testing.T) {
	server := setup(t)
	defer server.Close()

	userID, token := registerAndLogin(t, server, "Me User", "me@example.test", "secret123")

	resp, body := doJSON(t, http.MethodGet, server.URL+"/api/auth/me", nil, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/auth/me = %d, want 200 (%s)", resp.StatusCode, body.Message)
	}

	var user struct {
		ID    uint   `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(body.User, &user); err != nil {
		t.Fatalf("decode user: %v (raw %s)", err, body.User)
	}
	if user.ID != userID {
		t.Fatalf("me.id = %d, want %d", user.ID, userID)
	}
	if user.Email != "me@example.test" {
		t.Fatalf("me.email = %q, want me@example.test", user.Email)
	}

	raw := strings.ToLower(string(body.User))
	if strings.Contains(raw, "password") || strings.Contains(raw, "$2") {
		t.Fatalf("me leaked credential fields: %s", body.User)
	}
}

func TestAPIMeWithoutTokenIsUnauthorized(t *testing.T) {
	server := setup(t)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/auth/me")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/auth/me without token = %d, want 401", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("401 content-type = %q, want JSON", ct)
	}
}

// /auth/ping sits behind the session guard: no cookie means 401, a real
// session means the literal "pong" the docs promise.
func TestAuthPingNeedsSession(t *testing.T) {
	server := setup(t)
	defer server.Close()

	anonymous, err := http.Get(server.URL + "/auth/ping")
	if err != nil {
		t.Fatal(err)
	}
	defer anonymous.Body.Close()
	if anonymous.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /auth/ping without session = %d, want 401", anonymous.StatusCode)
	}

	resp, _ := doJSON(t, http.MethodPost, server.URL+"/api/auth/register", map[string]string{
		"name": "Ping User", "email": "ping@example.test", "password": "secret123",
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d", resp.StatusCode)
	}

	form := url.Values{"email": {"ping@example.test"}, "password": {"secret123"}}
	login, err := http.PostForm(server.URL+"/auth/login", form)
	if err != nil {
		t.Fatal(err)
	}
	defer login.Body.Close()
	if login.StatusCode != http.StatusOK {
		t.Fatalf("session login: expected 200, got %d", login.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, server.URL+"/auth/ping", nil)
	for _, cookie := range login.Cookies() {
		req.AddCookie(cookie)
	}
	ping, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer ping.Body.Close()

	payload, err := io.ReadAll(ping.Body)
	if err != nil {
		t.Fatal(err)
	}
	if ping.StatusCode != http.StatusOK || string(payload) != "pong" {
		t.Fatalf("GET /auth/ping = %d %q, want 200 pong", ping.StatusCode, payload)
	}
}
