package drush

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeTestFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestMultiSiteNames(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "sites", "default", "settings.php"), "<?php")
	writeTestFile(t, filepath.Join(root, "sites", "site2", "settings.php"), "<?php")
	writeTestFile(t, filepath.Join(root, "sites", "site1", "settings.php"), "<?php")
	// Directory without settings.php must be ignored.
	if err := os.MkdirAll(filepath.Join(root, "sites", "empty"), 0755); err != nil {
		t.Fatal(err)
	}

	got := MultiSiteNames(root)
	want := []string{"site1", "site2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MultiSiteNames() = %v, want %v", got, want)
	}
	if !HasMultiSite(root) {
		t.Fatal("expected HasMultiSite true")
	}
	if MultiSiteNames(t.TempDir()) != nil {
		t.Fatal("expected nil names for root without sites directory")
	}
}

func TestLoadSitesYmlUsesProjectRootAliases(t *testing.T) {
	project := t.TempDir()
	drupalRoot := filepath.Join(project, "web")
	writeTestFile(t, filepath.Join(project, "drush", "sites.yml"), "site1:\n  uri: 'https://site1.local'\n")

	sites, err := LoadSitesYml(drupalRoot, project)
	if err != nil {
		t.Fatal(err)
	}
	site, ok := sites["site1"]
	if !ok {
		t.Fatalf("expected site1 alias, got %+v", sites)
	}
	if site.URI != "https://site1.local" {
		t.Fatalf("site1 URI = %q", site.URI)
	}
	if site.Name != "site1" {
		t.Fatalf("site1 Name = %q", site.Name)
	}
}

func TestLoadSitesYmlReturnsErrorWithoutAliases(t *testing.T) {
	if _, err := LoadSitesYml(t.TempDir(), t.TempDir()); err == nil {
		t.Fatal("expected error when no aliases exist")
	}
}
