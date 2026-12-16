package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"simple-api/boostrap/module/env"
)

// APP_DB_BUILD_BACKUP was read into the config and never used. It is removed,
// not implemented, so no source file, example env or doc may mention it again.
func TestRemovedBackupSettingIsGone(t *testing.T) {
	root := filepath.Join("..")

	roots := []string{
		filepath.Join(root, "config"),
		filepath.Join(root, "boostrap", "module", "env"),
		filepath.Join(root, "docs"),
		filepath.Join(root, ".env.example"),
		filepath.Join(root, "readme.md"),
	}

	const needle = "APP_DB_BUILD_BACKUP"

	if _, ok := reflect.TypeOf(IAppConfig{}).FieldByName(needle); ok {
		t.Errorf("config.IAppConfig still has a %s field", needle)
	}
	if _, ok := reflect.TypeOf(env.IENV{}).FieldByName(needle); ok {
		t.Errorf("env.IENV still has a %s field", needle)
	}

	for _, start := range roots {
		err := filepath.WalkDir(start, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if entry.IsDir() {
				return nil
			}
			// This file needs the literal to search for it.
			if entry.Name() == "dead_settings_test.go" {
				return nil
			}
			if ext := filepath.Ext(path); ext != ".go" && ext != ".md" && !strings.HasPrefix(filepath.Base(path), ".env") {
				return nil
			}

			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(content), needle) {
				t.Errorf("%s still mentions %s", path, needle)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", start, err)
		}
	}
}
