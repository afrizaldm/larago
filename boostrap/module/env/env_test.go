package env

import "testing"

func TestGetFallsBackWhenUnsetOrEmpty(t *testing.T) {
	t.Setenv("LARAGO_ENV_VALUE", "")
	values := &IENV{}

	if got := values.Get("LARAGO_ENV_VALUE", "fallback"); got != "fallback" {
		t.Fatalf("empty value = %q, want fallback", got)
	}

	t.Setenv("LARAGO_ENV_VALUE", "set")
	if got := values.Get("LARAGO_ENV_VALUE", "fallback"); got != "set" {
		t.Fatalf("set value = %q, want set", got)
	}
}

func TestGetBool(t *testing.T) {
	values := &IENV{}
	cases := []struct {
		raw      string
		fallback bool
		want     bool
	}{
		{"", true, true},
		{"true", false, true},
		{"1", false, true},
		{"false", true, false},
		{"0", true, false},
		{"maybe", true, false},
	}

	for _, tc := range cases {
		t.Setenv("LARAGO_ENV_BOOL", tc.raw)
		if got := values.GetBool("LARAGO_ENV_BOOL", tc.fallback); got != tc.want {
			t.Errorf("GetBool(%q, %v) = %v, want %v", tc.raw, tc.fallback, got, tc.want)
		}
	}
}

func TestGetInt(t *testing.T) {
	values := &IENV{}
	cases := map[string]int{"": 5, "42": 42, "-3": -3, "abc": 0}

	for raw, want := range cases {
		t.Setenv("LARAGO_ENV_INT", raw)
		if got := values.GetInt("LARAGO_ENV_INT", 5); got != want {
			t.Errorf("GetInt(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestGetFloat64(t *testing.T) {
	values := &IENV{}
	cases := map[string]float64{"": 1.5, "2.5": 2.5, "abc": 0}

	for raw, want := range cases {
		t.Setenv("LARAGO_ENV_FLOAT", raw)
		if got := values.GetFloat64("LARAGO_ENV_FLOAT", 1.5); got != want {
			t.Errorf("GetFloat64(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestGetStringArraySplitsOnPipe(t *testing.T) {
	values := &IENV{}

	t.Setenv("LARAGO_ENV_LIST", "")
	if got := values.GetStringArray("LARAGO_ENV_LIST", []string{"default"}); len(got) != 1 || got[0] != "default" {
		t.Fatalf("empty value = %#v, want the default", got)
	}

	t.Setenv("LARAGO_ENV_LIST", "a|b|c")
	got := values.GetStringArray("LARAGO_ENV_LIST", nil)
	if len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Fatalf("pipe list = %#v, want [a b c]", got)
	}
}

func TestLoadCopiesEnvironment(t *testing.T) {
	t.Setenv("LARAGO_ENV_LOAD", "loaded")
	t.Cleanup(func() { ENV = nil })

	loaded := Load()
	if got := loaded.Get("LARAGO_ENV_LOAD", "missing"); got != "loaded" {
		t.Fatalf("Get after Load = %q, want loaded", got)
	}
}

func TestInstanceReturnsSameStruct(t *testing.T) {
	ENV = nil
	t.Cleanup(func() { ENV = nil })

	first := Instance()
	if first == nil {
		t.Fatal("Instance returned nil")
	}
	if second := Instance(); second != first {
		t.Fatal("Instance must reuse the same struct")
	}
}
