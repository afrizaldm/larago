package session

import "testing"

func TestCreateReusesStoreForSameSecret(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	first := Create("secret-a")
	second := Create("secret-a")

	if first != second {
		t.Fatal("same secret must reuse the same store")
	}
}

func TestCreateRebuildsStoreWhenSecretChanges(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	first := Create("secret-a")
	second := Create("secret-b")

	if first == second {
		t.Fatal("different secret must create a new store")
	}
	if Store != second {
		t.Fatal("package Store should point to the newest store")
	}
}
