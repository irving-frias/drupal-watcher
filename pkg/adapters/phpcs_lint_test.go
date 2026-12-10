package adapters

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDetectDrupalStandardPrefersProjectRuleset(t *testing.T) {
	root := t.TempDir()
	ruleset := filepath.Join(root, "phpcs.xml.dist")
	if err := os.WriteFile(ruleset, []byte(`<?xml version="1.0"?><ruleset name="Project"/>`), 0644); err != nil {
		t.Fatal(err)
	}
	composer := `{"require":{"drupal/core":"^12.0"}}`
	if err := os.WriteFile(filepath.Join(root, "composer.json"), []byte(composer), 0644); err != nil {
		t.Fatal(err)
	}

	if got := detectDrupalStandardAtRoot(root, ""); got != ruleset {
		t.Errorf("expected project ruleset %q, got %q", ruleset, got)
	}
}

func TestPhpCsLintUsesProjectRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell script")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "vendor", "bin", "phpcs")
	if err := os.MkdirAll(filepath.Dir(bin), 0755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "phpcs.log")
	script := "#!/bin/sh\nprintf '%s\\n%s\\n' \"$PWD\" \"$*\" > " + logPath + "\n"
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "module.css")
	if err := os.WriteFile(file, []byte("body {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	checker := NewPhpCsLintCheckerAtRoot("auto", root)
	if result := checker.LintContext(context.Background(), file); result != nil {
		t.Fatalf("expected lint success, got %+v", result)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	output := string(data)
	if !strings.HasPrefix(output, root+"\n") {
		t.Errorf("expected PHPCS working directory %q, got %q", root, output)
	}
	if !strings.Contains(output, "--standard=Drupal") {
		t.Errorf("expected Drupal standard, got %q", output)
	}
}

func TestDetectDrupalStandardHonorsContextCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell script")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "phpcs")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nwhile :; do :; done\n"), 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if got := detectDrupalStandardAtRootContext(ctx, root, bin); got != "Drupal" {
		t.Errorf("expected fallback standard after cancellation, got %q", got)
	}
	if ctx.Err() == nil {
		t.Fatal("expected detection context to expire")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("detection ignored cancellation for %s", elapsed)
	}
}

func TestPhpCsLintReportsExitCodeTwo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell script")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "vendor", "bin", "phpcs")
	if err := os.MkdirAll(filepath.Dir(bin), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'PHPCS internal error'\nexit 2\n"), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "module.css")
	if err := os.WriteFile(file, []byte("body {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	checker := NewPhpCsLintCheckerAtRoot("Drupal", root)
	result := checker.LintContext(context.Background(), file)
	if result == nil || !strings.Contains(result.Error, "PHPCS internal error") {
		t.Fatalf("expected PHPCS exit code 2 to be reported, got %+v", result)
	}
}
