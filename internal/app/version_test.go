package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveVersionPrefersBuildVersion(t *testing.T) {
	previous := buildVersion
	buildVersion = "9.8.7"
	t.Cleanup(func() { buildVersion = previous })

	if got := resolveVersion(); got != "9.8.7" {
		t.Fatalf("resolveVersion() = %q, want build version", got)
	}
}

func TestVersionFromComposer(t *testing.T) {
	dir := t.TempDir()

	t.Run("reads drupal-watcher-version", func(t *testing.T) {
		path := filepath.Join(dir, "composer.json")
		data := `{"extra":{"drupal-watcher-version":"1.2.3"}}`
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
		if got := versionFromComposer(path); got != "1.2.3" {
			t.Fatalf("versionFromComposer() = %q, want 1.2.3", got)
		}
	})

	t.Run("falls back when file is missing", func(t *testing.T) {
		if got := versionFromComposer(filepath.Join(dir, "missing.json")); got != "0.1.0" {
			t.Fatalf("versionFromComposer() = %q, want 0.1.0", got)
		}
	})

	t.Run("falls back when JSON is invalid", func(t *testing.T) {
		path := filepath.Join(dir, "invalid.json")
		if err := os.WriteFile(path, []byte("{invalid"), 0644); err != nil {
			t.Fatal(err)
		}
		if got := versionFromComposer(path); got != "0.1.0" {
			t.Fatalf("versionFromComposer() = %q, want 0.1.0", got)
		}
	})

	t.Run("falls back when version is empty", func(t *testing.T) {
		path := filepath.Join(dir, "empty.json")
		if err := os.WriteFile(path, []byte(`{"extra":{"drupal-watcher-version":""}}`), 0644); err != nil {
			t.Fatal(err)
		}
		if got := versionFromComposer(path); got != "0.1.0" {
			t.Fatalf("versionFromComposer() = %q, want 0.1.0", got)
		}
	})
}
