package middlewares

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type attempt struct {
	count int
	reset time.Time
}

// Keys used to pass the active limiter and client key from the middleware to
// the login handler through the gin context.
const (
	loginLimiterContextKey   = "login_limiter"
	loginClientKeyContextKey = "login_limiter_client_key"
)

// LoginLimiter limits login attempts to 10 per minute per IP, in memory.
// No new library; good enough for a single v1 instance.
type LoginLimiter struct {
	mu        sync.Mutex
	hits      map[string]*attempt
	limit     int
	window    time.Duration
	nowFunc   func() time.Time
	trusted   map[string]bool
	maxKeys   int
	lastSweep time.Time
}

func NewLoginLimiter(limit int, window time.Duration) *LoginLimiter {
	return &LoginLimiter{
		hits:    map[string]*attempt{},
		limit:   limit,
		window:  window,
		nowFunc: time.Now,
		trusted: map[string]bool{},
		maxKeys: 10000,
	}
}

// SetTrustedProxies limits which proxies may be trusted for ClientIP.
// Empty = no trusted proxy, key on RemoteAddr directly.
func (l *LoginLimiter) SetTrustedProxies(proxies []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.trusted = map[string]bool{}
	for _, p := range proxies {
		l.trusted[p] = true
	}
}

// key picks the client identity: RemoteAddr when there is no trusted proxy,
// ClientIP (X-Forwarded-For) only when RemoteAddr is a trusted proxy.
func (l *LoginLimiter) key(c *gin.Context) string {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		host = c.Request.RemoteAddr
	}

	l.mu.Lock()
	trusted := l.trusted[host]
	l.mu.Unlock()

	if trusted {
		if ip := c.ClientIP(); ip != "" {
			return ip
		}
	}
	if host != "" {
		return host
	}
	return c.Request.RemoteAddr
}

func (l *LoginLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	l.lastSweep = now
	for k, a := range l.hits {
		if now.After(a.reset) {
			delete(l.hits, k)
		}
	}
	if len(l.hits) > l.maxKeys {
		for k := range l.hits {
			delete(l.hits, k)
			if len(l.hits) <= l.maxKeys {
				break
			}
		}
	}
}

// Middleware rejects the 11th+ request within a minute with 429 JSON.
func (l *LoginLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := l.key(c)

		// Remember the instance and key for this request so a login handler
		// can clear the counter once the credentials are known to be right.
		c.Set(loginLimiterContextKey, l)
		c.Set(loginClientKeyContextKey, key)

		l.mu.Lock()
		now := l.nowFunc()
		l.sweep(now)
		a, ok := l.hits[key]
		if !ok || now.After(a.reset) {
			a = &attempt{count: 0, reset: now.Add(l.window)}
			l.hits[key] = a
		}
		a.count++
		over := a.count > l.limit
		l.mu.Unlock()

		if over {
			c.JSON(http.StatusTooManyRequests, gin.H{"message": "Too many attempts"})
			c.Abort()
			return
		}

		c.Next()
	}
}

// Count returns the number of stored keys, for tests.
func (l *LoginLimiter) Count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.hits)
}

// Forget drops the counter for one client key, so a successful login does not
// count against later attempts from the same client.
func (l *LoginLimiter) Forget(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

// Reset clears the counters, for tests.
func (l *LoginLimiter) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hits = map[string]*attempt{}
}

// ResetLoginAttempts clears the limiter entry for the client of this request.
// Call it only after the password has been verified: a valid login must not
// spend the failed-attempt budget of the next request, while wrong passwords
// keep counting toward the 429.
func ResetLoginAttempts(c *gin.Context) {
	value, ok := c.Get(loginLimiterContextKey)
	if !ok {
		return
	}
	limiter, ok := value.(*LoginLimiter)
	if !ok {
		return
	}
	key, ok := c.Get(loginClientKeyContextKey)
	if !ok {
		return
	}
	keyString, ok := key.(string)
	if !ok {
		return
	}
	limiter.Forget(keyString)
}

var DefaultLoginLimiter = NewLoginLimiter(10, time.Minute)

// LoginRateLimit is used by the API and web login routes.
func LoginRateLimit() gin.HandlerFunc {
	return DefaultLoginLimiter.Middleware()
}
