package jwt

import (
	"strings"
	"sync"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret-key"

func TestGenerateValidateRoundTrip(t *testing.T) {
	service := &JWTService{}

	token, err := service.Generate(7, "user@example.test", testSecret, 60)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if token == "" {
		t.Fatal("generate returned an empty token")
	}

	claims, err := service.Validate(testSecret, token)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if claims.UserID != 7 || claims.Email != "user@example.test" {
		t.Fatalf("claims = %#v, want user 7 / user@example.test", claims)
	}
	if claims.ExpiresAt == nil || claims.IssuedAt == nil {
		t.Fatalf("missing timestamps: %#v", claims.RegisteredClaims)
	}
	ttl := claims.ExpiresAt.Time.Sub(claims.IssuedAt.Time)
	if ttl < 59*time.Minute || ttl > 61*time.Minute {
		t.Fatalf("token ttl = %v, want about 60m", ttl)
	}
}

func TestValidateRejectsWrongSecret(t *testing.T) {
	service := &JWTService{}
	token, err := service.Generate(1, "a@b.test", testSecret, 60)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Validate("another-secret", token); err == nil {
		t.Fatal("expected an error for a token signed with another secret")
	}
}

func TestValidateRejectsExpiredToken(t *testing.T) {
	service := &JWTService{}
	token, err := service.Generate(1, "a@b.test", testSecret, -1)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Validate(testSecret, token); err == nil {
		t.Fatal("expected an error for an expired token")
	}
}

// Tamper with the first signature character, not the last: the final base64url
// character carries padding bits, so replacing it can decode to the same bytes
// and the token stays valid by accident.
func tamperSignature(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[2] == "" {
		return token
	}
	first := byte('A')
	if parts[2][0] == first {
		first = 'B'
	}
	return parts[0] + "." + parts[1] + "." + string(first) + parts[2][1:]
}

func TestValidateRejectsMalformedTokens(t *testing.T) {
	service := &JWTService{}
	valid, err := service.Generate(1, "a@b.test", testSecret, 60)
	if err != nil {
		t.Fatal(err)
	}
	tampered := tamperSignature(valid)
	if tampered == valid {
		t.Fatal("test setup did not change the token")
	}

	for _, token := range []string{"", "not-a-jwt", "a.b.c", tampered} {
		if _, err := service.Validate(testSecret, token); err == nil {
			t.Fatalf("expected an error for token %q", token)
		}
	}
}

func TestValidateRejectsNonHMACSignature(t *testing.T) {
	claims := &Claims{UserID: 1, Email: "a@b.test"}
	token, err := jwtlib.NewWithClaims(jwtlib.SigningMethodNone, claims).
		SignedString(jwtlib.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}

	service := &JWTService{}
	if _, err := service.Validate(testSecret, token); err == nil {
		t.Fatal("expected an error for an unsigned (alg=none) token")
	}
}

func TestInstanceReturnsSameService(t *testing.T) {
	first := Instance()
	if first == nil {
		t.Fatal("Instance returned nil")
	}
	if second := Instance(); second != first {
		t.Fatal("Instance must reuse the same service")
	}
}

// Instance runs on every authenticated request, so its first call can happen
// from several goroutines at once. Starting from a nil singleton, every caller
// must receive the same pointer; with plain lazy assignment the race detector
// flags this test and callers may see two different services.
func TestInstanceIsSafeForConcurrentFirstCalls(t *testing.T) {
	jwtServiceOnce = sync.Once{}
	jwtService = nil
	t.Cleanup(func() {
		jwtServiceOnce = sync.Once{}
		jwtService = nil
	})

	const goroutines = 64
	start := make(chan struct{})
	results := make(chan *JWTService, goroutines)

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			<-start
			results <- Instance()
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	var first *JWTService
	for service := range results {
		if service == nil {
			t.Fatal("Instance returned nil")
		}
		if first == nil {
			first = service
			continue
		}
		if service != first {
			t.Fatal("concurrent Instance calls returned different pointers")
		}
	}
}

func TestInvalidTokenErrorMessage(t *testing.T) {
	service := &JWTService{}
	_, err := service.Validate(testSecret, "broken")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "invalid token") {
		t.Fatalf("error = %q, want it to say invalid token", err)
	}
}
