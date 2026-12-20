package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileAtomicWritesAndReplaces(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := writeFileAtomic(path, []byte("first\n"), 0644); err != nil {
		t.Fatalf("writeFileAtomic first: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "first\n" {
		t.Fatalf("content = %q, want first", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0644 {
		t.Errorf("mode = %v, want 0644", info.Mode().Perm())
	}

	if err := writeFileAtomic(path, []byte("second\n"), 0600); err != nil {
		t.Fatalf("writeFileAtomic second: %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "second\n" {
		t.Fatalf("content = %q, want second", data)
	}
	info, err = os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	assertNoTempFiles(t, dir)
}

func TestWriteFileAtomicFailureLeavesNoTempFiles(t *testing.T) {
	t.Run("missing parent directory", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "missing", "config.yaml")
		if err := writeFileAtomic(path, []byte("data"), 0644); err == nil {
			t.Fatal("expected error for missing parent directory")
		}
		assertNoTempFiles(t, dir)
	})

	t.Run("rename failure keeps destination", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "config.yaml")
		if err := os.MkdirAll(filepath.Join(dst, "nested"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := writeFileAtomic(dst, []byte("data"), 0644); err == nil {
			t.Fatal("expected error when destination is a non-empty directory")
		}
		if info, err := os.Stat(dst); err != nil || !info.IsDir() {
			t.Fatalf("destination directory should be untouched, info=%v err=%v", info, err)
		}
		assertNoTempFiles(t, dir)
	})
}

func TestConfigWritesLeaveNoTempFiles(t *testing.T) {
	root := t.TempDir()
	m := NewManager()
	cfg := m.GetDefaultConfig(root)
	if err := m.SaveConfig(cfg, root); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if err := m.saveYamlConfig(cfg, root); err != nil {
		t.Fatalf("saveYamlConfig: %v", err)
	}
	if err := SaveLogoPreference(root, false); err != nil {
		t.Fatalf("SaveLogoPreference: %v", err)
	}
	assertNoTempFiles(t, root)
	assertNoTempFiles(t, filepath.Join(root, "configs"))
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("unexpected temporary file left behind: %s", entry.Name())
		}
	}
}
