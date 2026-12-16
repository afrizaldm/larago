package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"simple-api/app/http/middlewares"
)

// registerUser creates one account through the public endpoint so the login
// tests can use real credentials. The limiter is reset afterwards: the
// register call itself counts as an attempt from 127.0.0.1, and these tests
// need to observe the login counter from zero.
func registerUser(t *testing.T, serverURL, name, email, password string) {
	t.Helper()

	resp, body := doJSON(t, http.MethodPost, serverURL+"/api/auth/register", map[string]string{
		"name": name, "email": email, "password": password,
	}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register %s = %d, want 201 (%s)", email, resp.StatusCode, body.Message)
	}
	resetLoginLimiter()
}

// A successful login proves the client is not guessing, so it must clear the
// failed-attempt counter. Ten good logins in one minute are common for scripts
// and office NAT; the eleventh must still work.
func TestAPILoginRepeatedSuccessIsNotRateLimited(t *testing.T) {
	server := setup(t)
	defer server.Close()

	registerUser(t, server.URL, "Repeat User", "repeat@example.test", "secret123")

	for attempt := 1; attempt <= 12; attempt++ {
		resp, body := doJSON(t, http.MethodPost, server.URL+"/api/auth/login", map[string]string{
			"email": "repeat@example.test", "password": "secret123",
		}, "")
		if resp.StatusCode != http.StatusOK || body.Token == "" {
			t.Fatalf("successful login %d = %d, want 200 with token", attempt, resp.StatusCode)
		}
	}
}

// The reset must not loosen the failure budget: wrong passwords keep counting
// and the eleventh one is still rejected with 429.
func TestAPILoginFailedAttemptsStayLimited(t *testing.T) {
	server := setup(t)
	defer server.Close()

	registerUser(t, server.URL, "Limited User", "limited@example.test", "secret123")

	for attempt := 1; attempt <= 10; attempt++ {
		resp, _ := doJSON(t, http.MethodPost, server.URL+"/api/auth/login", map[string]string{
			"email": "limited@example.test", "password": "wrong-password",
		}, "")
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("wrong password %d = %d, want 401", attempt, resp.StatusCode)
		}
	}

	resp, body := doJSON(t, http.MethodPost, server.URL+"/api/auth/login", map[string]string{
		"email": "limited@example.test", "password": "wrong-password",
	}, "")
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("eleventh wrong password = %d, want 429 (%s)", resp.StatusCode, body.Message)
	}
}

// The web login shares the limiter and must reset it the same way.
func TestWebLoginRepeatedSuccessIsNotRateLimited(t *testing.T) {
	server := setup(t)
	defer server.Close()

	registerUser(t, server.URL, "Web Repeat", "webrepeat@example.test", "secret123")

	form := url.Values{"email": {"webrepeat@example.test"}, "password": {"secret123"}}
	for attempt := 1; attempt <= 12; attempt++ {
		resp, err := http.PostForm(server.URL+"/auth/login", form)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("successful web login %d = %d, want 200", attempt, resp.StatusCode)
		}
	}
}

// /api routes authenticate with the JWT. A session cookie from the API login
// would also sign the same browser in to the web routes, which is not its job.
func TestAPILoginDoesNotSetSessionCookie(t *testing.T) {
	server := setup(t)
	defer server.Close()

	registerUser(t, server.URL, "Cookie User", "cookie@example.test", "secret123")

	resp, body := doJSON(t, http.MethodPost, server.URL+"/api/auth/login", map[string]string{
		"email": "cookie@example.test", "password": "secret123",
	}, "")
	if resp.StatusCode != http.StatusOK || body.Token == "" {
		t.Fatalf("login = %d, want 200 with token", resp.StatusCode)
	}
	if cookies := resp.Cookies(); len(cookies) != 0 {
		t.Fatalf("API login set cookies %v, want none", cookies)
	}
	if header := resp.Header.Get("Set-Cookie"); header != "" {
		t.Fatalf("API login set Set-Cookie %q, want none", header)
	}
}

// The web login is the opposite case: the session cookie is how it stays
// signed in, so this guards that removing the API write did not remove this one.
func TestWebLoginStillSetsSessionCookie(t *testing.T) {
	server := setup(t)
	defer server.Close()

	registerUser(t, server.URL, "Web Cookie", "webcookie@example.test", "secret123")

	resp, err := http.PostForm(server.URL+"/auth/login", url.Values{
		"email": {"webcookie@example.test"}, "password": {"secret123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("web login = %d, want 200", resp.StatusCode)
	}

	seenSession := false
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "larago-session" {
			seenSession = true
		}
	}
	if !seenSession {
		t.Fatalf("web login cookies = %v, want a session cookie", resp.Cookies())
	}
	if header := resp.Header.Get("Set-Cookie"); !strings.Contains(header, "larago-session=") {
		t.Fatalf("Set-Cookie = %q, want a session cookie", header)
	}
}

func resetLoginLimiter() {
	middlewares.DefaultLoginLimiter.Reset()
}
