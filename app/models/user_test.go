package models

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestSetPasswordStoresBcryptHashAtConfiguredCost(t *testing.T) {
	user := User{}

	if err := user.SetPassword("secret123"); err != nil {
		t.Fatalf("set password: %v", err)
	}
	if user.Password == "secret123" || user.Password == "" {
		t.Fatalf("password must be stored as a hash, got %q", user.Password)
	}

	cost, err := bcrypt.Cost([]byte(user.Password))
	if err != nil {
		t.Fatalf("hash is not bcrypt: %v", err)
	}
	if cost != bcryptCost {
		t.Fatalf("bcrypt cost = %d, want %d", cost, bcryptCost)
	}

	if !user.CheckPassword("secret123") {
		t.Fatal("CheckPassword must accept the original password")
	}
	if user.CheckPassword("secret124") {
		t.Fatal("CheckPassword must reject a wrong password")
	}
	if user.CheckPassword("") {
		t.Fatal("CheckPassword must reject an empty password")
	}
}

func TestSetPasswordRejectsMoreThan72Bytes(t *testing.T) {
	user := User{Password: "previous-hash"}

	err := user.SetPassword(strings.Repeat("a", 73))
	if err == nil {
		t.Fatal("expected an error for a 73-byte password")
	}
	if user.Password != "previous-hash" {
		t.Fatalf("a failed SetPassword must not replace the hash, got %q", user.Password)
	}
}

func TestCheckPasswordRejectsEmptyHash(t *testing.T) {
	user := User{}
	if user.CheckPassword("anything") {
		t.Fatal("an empty hash must never match")
	}
}
