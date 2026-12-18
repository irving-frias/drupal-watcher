package adapters_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/pkg/adapters"
)

func writeLoggingLintScript(t *testing.T, root, logPath string) string {
	t.Helper()
	bin := filepath.Join(root, "bin", "lint.sh")
	if err := os.MkdirAll(filepath.Dir(bin), 0755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$PWD\" > " + logPath + "\n" +
		"for arg in \"$@\"; do printf '%s\\n' \"$arg\" >> " + logPath + "; done\n"
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestCommandLintCheckerUsesPlaceholderAndRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell script")
	}
	root := t.TempDir()
	logPath := filepath.Join(root, "lint.log")
	writeLoggingLintScript(t, root, logPath)

	target := filepath.Join(root, "templates", "node.html.twig")
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("{{ content }}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	checker := adapters.NewCommandLintChecker(`./bin/lint.sh --format "json mode" {file} --fix`, root)
	if result := checker.Lint(target); result != nil {
		t.Fatalf("expected lint success, got %+v", result)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{root, "--format", "json mode", target, "--fix"}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("unexpected invocation: got %q, want %q", lines, want)
	}
}

func TestCommandLintCheckerAppendsFileWhenPlaceholderMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell script")
	}
	root := t.TempDir()
	logPath := filepath.Join(root, "lint.log")
	writeLoggingLintScript(t, root, logPath)

	target := filepath.Join(root, "module.php")
	if err := os.WriteFile(target, []byte("<?php\n"), 0644); err != nil {
		t.Fatal(err)
	}

	checker := adapters.NewCommandLintChecker("./bin/lint.sh --check", root)
	if result := checker.Lint(target); result != nil {
		t.Fatalf("expected lint success, got %+v", result)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{root, "--check", target}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("unexpected invocation: got %q, want %q", lines, want)
	}
}

func TestCommandLintCheckerReportsFailureOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell script")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin", "lint.sh")
	if err := os.MkdirAll(filepath.Dir(bin), 0755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"lint error in $1\" >&2\nexit 1\n"
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "module.php")
	if err := os.WriteFile(target, []byte("<?php\n"), 0644); err != nil {
		t.Fatal(err)
	}

	checker := adapters.NewCommandLintChecker("./bin/lint.sh {file}", root)
	result := checker.Lint(target)
	if result == nil {
		t.Fatal("expected lint failure")
	}
	if result.File != target {
		t.Errorf("expected file %q, got %q", target, result.File)
	}
	if !strings.Contains(result.Error, "lint error in "+target) {
		t.Errorf("expected lint output in error, got %q", result.Error)
	}
}

func TestCommandLintCheckerMissingExecutable(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "module.php")
	if err := os.WriteFile(target, []byte("<?php\n"), 0644); err != nil {
		t.Fatal(err)
	}

	checker := adapters.NewCommandLintChecker("./bin/missing {file}", root)
	result := checker.Lint(target)
	if result == nil || !strings.Contains(result.Error, "lint command not found") {
		t.Fatalf("expected missing executable error, got %+v", result)
	}
}

func TestCommandLintCheckerHonorsContextCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell script")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin", "slow.sh")
	if err := os.MkdirAll(filepath.Dir(bin), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nsleep 5\n"), 0755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "module.php")
	if err := os.WriteFile(target, []byte("<?php\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	checker := adapters.NewCommandLintChecker("./bin/slow.sh {file}", root)
	result := checker.LintContext(ctx, target)
	if result == nil {
		t.Fatal("expected cancellation error")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("command ignored context cancellation for %s", elapsed)
	}
}

func TestSplitCommand(t *testing.T) {
	cases := []struct {
		input string
		want  []string
	}{
		{"php -l", []string{"php", "-l"}},
		{`phpstan analyse --error-format=raw --memory-limit="1G" {file}`, []string{"phpstan", "analyse", "--error-format=raw", "--memory-limit=1G", "{file}"}},
		{`tool 'two words' "three words"`, []string{"tool", "two words", "three words"}},
		{"  spaced   args  ", []string{"spaced", "args"}},
		{`say \"hi\"`, []string{"say", `"hi"`}},
		{"", nil},
	}
	for _, tc := range cases {
		got, err := adapters.SplitCommand(tc.input)
		if err != nil {
			t.Errorf("SplitCommand(%q) returned error: %v", tc.input, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("SplitCommand(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestSplitCommandErrors(t *testing.T) {
	if _, err := adapters.SplitCommand(`tool "unterminated`); err == nil {
		t.Error("expected error for unterminated quote")
	}
	if _, err := adapters.SplitCommand(`tool trailing\`); err == nil {
		t.Error("expected error for trailing backslash")
	}
}

func TestResolveCommandBinarySearchesProjectParent(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "web")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(parent, "vendor", "bin", "phpstan")
	if err := os.MkdirAll(filepath.Dir(bin), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	resolved, ok := adapters.ResolveCommandBinary("vendor/bin/phpstan", root)
	if !ok {
		t.Fatal("expected parent vendor/bin binary to resolve")
	}
	if resolved != bin {
		t.Errorf("expected %q, got %q", bin, resolved)
	}
}
