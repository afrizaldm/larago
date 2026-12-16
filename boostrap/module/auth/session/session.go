package session

import (
	"github.com/gin-contrib/sessions/cookie"
)

var Store cookie.Store = nil

// secret holds the secret currently used by Store. If Create is called
// with a different secret (e.g. a second Boot in tests), the store is rebuilt so
// cookies are not signed with the old secret.
var secret string

func Create(secretKey string) cookie.Store {

	if Store != nil && secret == secretKey {
		return Store
	}

	Store = cookie.NewStore([]byte(secretKey))
	secret = secretKey

	return Store
}

// Reset drops the store, for tests that change the secret.
func Reset() {
	Store = nil
	secret = ""
}
