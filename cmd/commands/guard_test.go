package commands

import (
	"strings"
	"testing"
)

// Only local may fall back to the development password; every other
// environment must set APP_SEED_PASSWORD explicitly.
func TestSeedPasswordGuard(t *testing.T) {
	cases := []struct {
		name     string
		appEnv   string
		password string
		wantErr  bool
	}{
		{name: "local without password", appEnv: "local"},
		{name: "local padded and uppercase", appEnv: " LOCAL "},
		{name: "staging without password", appEnv: "staging", wantErr: true},
		{name: "production without password", appEnv: "production", wantErr: true},
		{name: "empty env without password", appEnv: "", wantErr: true},
		{name: "staging with password", appEnv: "staging", password: "chosen-password"},
		{name: "production with password", appEnv: "production", password: "chosen-password"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := seedPasswordGuard(tc.appEnv, tc.password)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("seedPasswordGuard(%q, %q) = nil, want error", tc.appEnv, tc.password)
				}
				if !strings.Contains(err.Error(), "APP_SEED_PASSWORD") {
					t.Fatalf("error should name APP_SEED_PASSWORD, got %q", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("seedPasswordGuard(%q, %q) = %v, want nil", tc.appEnv, tc.password, err)
			}
		})
	}
}

func TestProductionGuard(t *testing.T) {
	cases := []struct {
		name    string
		appEnv  string
		force   bool
		wantErr bool
	}{
		{name: "local without force", appEnv: "local"},
		{name: "test without force", appEnv: "test"},
		{name: "production without force", appEnv: "production", wantErr: true},
		{name: "production with FORCE=yes", appEnv: "PRODUCTION", force: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := productionGuard(tc.appEnv, tc.force)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("productionGuard(%q, %v) = nil, want error", tc.appEnv, tc.force)
				}
				if !strings.Contains(err.Error(), "--force") {
					t.Fatalf("error should name --force, got %q", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("productionGuard(%q, %v) = %v, want nil", tc.appEnv, tc.force, err)
			}
		})
	}
}
