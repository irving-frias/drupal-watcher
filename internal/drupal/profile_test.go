package drupal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectDrupalVersionFromCoreFile(t *testing.T) {
	ResetCache()
	tmp := t.TempDir()
	coreDir := filepath.Join(tmp, "core", "lib")
	if err := os.MkdirAll(coreDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coreDir, "Drupal.php"), []byte("<?php\nconst VERSION = '11.2.1';\n"), 0644); err != nil {
		t.Fatal(err)
	}
	p := Detect(tmp)
	if p.Version != "11.2.1" || p.Major != 11 {
		t.Fatalf("expected 11.2.1/11, got %+v", p)
	}
}

func TestDetectDrupal12InDocrootSubdir(t *testing.T) {
	ResetCache()
	tmp := t.TempDir()
	coreDir := filepath.Join(tmp, "web", "core", "lib")
	if err := os.MkdirAll(coreDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coreDir, "Drupal.php"), []byte("const VERSION = '12.0.0';"), 0644); err != nil {
		t.Fatal(err)
	}
	p := Detect(tmp)
	if p.Major != 12 {
		t.Fatalf("expected major 12, got %+v", p)
	}
}

func TestDetectDrupal7FromBootstrap(t *testing.T) {
	ResetCache()
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "includes"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "includes", "bootstrap.inc"), []byte("define('VERSION', '7.103');"), 0644); err != nil {
		t.Fatal(err)
	}
	p := Detect(tmp)
	if p.Version != "7.103" || p.Major != 7 {
		t.Fatalf("expected 7.103/7, got %+v", p)
	}
}

func TestDetectFromComposerLock(t *testing.T) {
	ResetCache()
	tmp := t.TempDir()
	lock := `{"packages":[{"name":"drupal/core","version":"10.4.1"}]}`
	if err := os.WriteFile(filepath.Join(tmp, "composer.lock"), []byte(lock), 0644); err != nil {
		t.Fatal(err)
	}
	p := Detect(tmp)
	if p.Version != "10.4.1" || p.Major != 10 {
		t.Fatalf("expected 10.4.1/10, got %+v", p)
	}
}

func TestDetectFromComposerJSONConstraint(t *testing.T) {
	ResetCache()
	tmp := t.TempDir()
	cj := `{"require":{"drupal/core-recommended":"^11.0"}}`
	if err := os.WriteFile(filepath.Join(tmp, "composer.json"), []byte(cj), 0644); err != nil {
		t.Fatal(err)
	}
	p := Detect(tmp)
	if p.Major != 11 {
		t.Fatalf("expected major 11 from constraint, got %+v", p)
	}
}

func TestDetectRunner(t *testing.T) {
	tmp := t.TempDir()
	if got := DetectRunner(tmp); got != "" {
		t.Fatalf("expected no runner, got %q", got)
	}

	ddev := filepath.Join(tmp, ".ddev")
	if err := os.MkdirAll(ddev, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ddev, "config.yaml"), []byte("name: test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(tmp, "web")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if got := DetectRunner(sub); got != "ddev" {
		t.Fatalf("expected ddev runner from docroot, got %q", got)
	}

	lando := t.TempDir()
	if err := os.WriteFile(filepath.Join(lando, ".lando.yml"), []byte("name: test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := DetectRunner(lando); got != "lando" {
		t.Fatalf("expected lando runner, got %q", got)
	}
}

func TestParseDrushVersion(t *testing.T) {
	cases := []struct {
		out   string
		ver   string
		major int
	}{
		{"Drush Commandline Tool 8.4.12\n", "8.4.12", 8},
		{"Drush version : 11.6.0", "11.6.0", 11},
		{" Drush version : 13.1.2 ", "13.1.2", 13},
		{"no version here", "", 0},
	}
	for _, tc := range cases {
		ver, major := ParseDrushVersion(tc.out)
		if ver != tc.ver || major != tc.major {
			t.Errorf("ParseDrushVersion(%q) = (%q, %d), want (%q, %d)", tc.out, ver, major, tc.ver, tc.major)
		}
	}
}

func TestParsePHPVersion(t *testing.T) {
	got := ParsePHPVersion("PHP 8.3.14 (cli) (built: ...)")
	if got != "8.3.14" {
		t.Fatalf("expected 8.3.14, got %q", got)
	}
}

func TestDefaultDrushBase(t *testing.T) {
	if got := DefaultDrushBase("ddev"); got != "ddev drush" {
		t.Fatalf("expected ddev drush, got %q", got)
	}
	if got := DefaultDrushBase("lando"); got != "lando drush" {
		t.Fatalf("expected lando drush, got %q", got)
	}
	if got := DefaultDrushBase(""); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestDetectVersionFixturesDrupal7To12(t *testing.T) {
	cases := []struct {
		fixture string
		version string
		major   int
	}{
		{"drupal7", "7.103", 7},
		{"drupal8", "8.9", 8},
		{"drupal9", "9.5.11", 9},
		{"drupal10", "10.4.1", 10},
		{"drupal11", "11.2.1", 11},
		{"drupal12", "12.0.0", 12},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			ResetCache()
			p := Detect(filepath.Join("testdata", tc.fixture))
			if p.Version != tc.version || p.Major != tc.major {
				t.Fatalf("Detect(%s) = version %q major %d, want version %q major %d",
					tc.fixture, p.Version, p.Major, tc.version, tc.major)
			}
		})
	}
}
