package controllers

import (
	"net/http"

	"github.com/gin-contrib/sessions"
)

// SessionLogoutOptions expires the session cookie. Options replaces every
// attribute, so it must repeat the values set at boot (app.Boot); otherwise the
// deletion cookie loses Secure and SameSite.
func SessionLogoutOptions(production bool) sessions.Options {
	return sessions.Options{
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   production,
		SameSite: http.SameSiteLaxMode,
	}
}
