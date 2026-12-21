package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/internal/validate"
	"github.com/pterm/pterm"
)

func writeFakeBin(t *testing.T, dir, name, script string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	return path
}

// newCLIFixture creates a minimal Drupal project root that validates cleanly
// with fake php/drush binaries placed in the project and on PATH.
func newCLIFixture(t *testing.T, routes []string) string {
	t.Helper()
	root := t.TempDir()

	fakeBin := t.TempDir()
	writeFakeBin(t, fakeBin, "php", "#!/bin/sh\nif [ \"$1\" = \"-r\" ]; then printf '8.3.0'; fi\nexit 0\n")
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	drush := writeFakeBin(t, filepath.Join(root, "vendor", "bin"), "drush", "#!/bin/sh\necho 'Drush Commandline Tool 11.6.0'\nexit 0\n")

	for _, route := range routes {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(route)), 0755); err != nil {
			t.Fatal(err)
		}
	}
	coreDir := filepath.Join(root, "web", "core", "lib")
	if err := os.MkdirAll(coreDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coreDir, "Drupal.php"), []byte("<?php\nconst VERSION = '11.2.1';\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var routesYAML strings.Builder
	for _, route := range routes {
		fmt.Fprintf(&routesYAML, "  - %s\n", route)
	}
	cfg := fmt.Sprintf("routes:\n%spatterns:\n  - .php\n  - .module\ndrupalRoot: web\ndrushCmd: %q\n",
		routesYAML.String(), filepath.ToSlash(drush))
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "configs", "config.yaml"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestIsCommand(t *testing.T) {
	for _, cmd := range []string{"start", "watch", "validate"} {
		if !isCommand(cmd) {
			t.Errorf("expected %q to be a command", cmd)
		}
	}
	for _, arg := range []string{"", "help", "version", "web", "--json"} {
		if isCommand(arg) {
			t.Errorf("expected %q not to be a command", arg)
		}
	}
}

func TestRunHelp(t *testing.T) {
	for _, arg := range []string{"help", "--help", "-h"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{arg}, &stdout, &stderr); code != 0 {
			t.Errorf("%s: expected exit 0, got %d", arg, code)
		}
		for _, want := range []string{"Usage:", "validate [root]", "version", "--no-tui", "--json", "--no-color"} {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("%s: expected usage to contain %q, got:\n%s", arg, want, stdout.String())
			}
		}
		if stderr.Len() != 0 {
			t.Errorf("%s: expected empty stderr, got %q", arg, stderr.String())
		}
	}
}

func TestRunVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version", "-V"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{arg}, &stdout, &stderr); code != 0 {
			t.Errorf("%s: expected exit 0, got %d", arg, code)
		}
		got := stdout.String()
		if !strings.HasPrefix(got, "drupal-watcher ") || !strings.Contains(got, "(go ") {
			t.Errorf("%s: unexpected version output %q", arg, got)
		}
		if stderr.Len() != 0 {
			t.Errorf("%s: expected empty stderr, got %q", arg, stderr.String())
		}
	}
}

func TestRunValidateJSONSuccess(t *testing.T) {
	root := newCLIFixture(t, []string{"web/modules/custom", "web/themes/custom"})

	var (
		code    int
		stdout  bytes.Buffer
		stderr  bytes.Buffer
		result  validate.Result
		trimmed string
	)
	// PHP detection uses a short subprocess timeout; retry if the test runner
	// is saturated by other packages so the fixture is not flaky.
	for attempt := 0; attempt < 3; attempt++ {
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"validate", root, "--json"}, &stdout, &stderr)
		trimmed = strings.TrimSpace(stdout.String())
		if err := json.Unmarshal([]byte(trimmed), &result); err != nil {
			t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout.String())
		}
		if result.Pass && code == 0 {
			break
		}
		phpMissing := false
		for _, entry := range result.Entries {
			if entry.Field == "php" && !entry.OK {
				phpMissing = true
			}
		}
		if !phpMissing || attempt == 2 {
			t.Fatalf("expected exit 0 and passing validation, got code %d result %+v (stderr=%q)", code, result, stderr.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}
	if strings.Count(trimmed, "\n") != 0 {
		t.Fatalf("expected a single JSON line, got %q", stdout.String())
	}
	fields := map[string]validate.Entry{}
	for _, entry := range result.Entries {
		fields[entry.Field] = entry
	}
	for _, field := range []string{"config", "config.yaml", "drupalRoot", "drupal", "drush", "summary"} {
		entry, ok := fields[field]
		if !ok {
			t.Errorf("expected entry for %q, got %+v", field, result.Entries)
			continue
		}
		if !entry.OK {
			t.Errorf("expected %q to be OK, got %+v", field, entry)
		}
	}
}

func TestRunValidateJSONFailure(t *testing.T) {
	root := newCLIFixture(t, []string{"web/modules/custom"})
	// Remove one configured route so validation fails deterministically.
	cfgPath := filepath.Join(root, "configs", "config.yaml")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(data), "  - web/modules/custom\n", "  - web/modules/missing\n", 1)
	if err := os.WriteFile(cfgPath, []byte(updated), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"validate", root, "--json"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1, got %d (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}
	var result validate.Result
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &result); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout.String())
	}
	if result.Pass {
		t.Fatal("expected validation to fail")
	}
	foundRouteFailure := false
	for _, entry := range result.Entries {
		if entry.Field == "routes[0]" && !entry.OK && strings.Contains(entry.Message, "Not found") {
			foundRouteFailure = true
		}
	}
	if !foundRouteFailure {
		t.Fatalf("expected routes[0] failure, got %+v", result.Entries)
	}
}

func TestRunValidateTextNoColor(t *testing.T) {
	root := newCLIFixture(t, []string{"web/modules/custom", "web/themes/custom"})
	t.Setenv("NO_COLOR", "")

	var stdout, stderr bytes.Buffer
	code := run([]string{"--no-color", "validate", root}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got %q", stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"config:", "Config loaded successfully", "summary:", "All checks passed"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Errorf("expected no ANSI escape codes with --no-color, got %q", out)
	}
	if os.Getenv("NO_COLOR") != "1" {
		t.Errorf("expected NO_COLOR=1, got %q", os.Getenv("NO_COLOR"))
	}
	// Restore default color state for other tests.
	pterm.EnableColor()
}

func TestRunValidateInvalidConfig(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "configs", "config.yaml"), []byte("routes: [unterminated\n"), 0644); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"validate", root, "--json"},
		{"validate", root},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 1 {
			t.Errorf("%v: expected exit 1, got %d (stdout=%q)", args, code, stdout.String())
		}
		if !strings.Contains(stdout.String(), "Failed to load config") {
			t.Errorf("%v: expected config load failure in output, got %q", args, stdout.String())
		}
	}
}

func TestRunHeadlessFlagsCancel(t *testing.T) {
	cases := []struct {
		name string
		args func(root string) []string
	}{
		{"no-tui", func(root string) []string { return []string{root, "--no-tui"} }},
		{"json", func(root string) []string { return []string{root, "--json"} }},
		{"plain", func(root string) []string { return []string{"--plain", root, "--no-color"} }},
		{"auto-headless", func(root string) []string { return []string{root} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() { pterm.SetDefaultOutput(os.Stdout) })
			root := newCLIFixture(t, []string{"web/modules/custom", "web/themes/custom"})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			var stdout, stderr bytes.Buffer
			done := make(chan int, 1)
			go func() {
				done <- runWithContext(ctx, tc.args(root), &stdout, &stderr)
			}()

			pidFile := config.GetPidFile(root)
			deadline := time.Now().Add(5 * time.Second)
			for {
				if _, err := os.Stat(pidFile); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("watcher did not write PID file %s (stderr=%q)", pidFile, stderr.String())
				}
				time.Sleep(10 * time.Millisecond)
			}
			cancel()
			select {
			case code := <-done:
				if code != 0 {
					t.Errorf("expected exit 0 after cancel, got %d (stderr=%q)", code, stderr.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatal("runWithContext did not stop after context cancellation")
			}
			if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
				t.Errorf("expected PID file %s to be removed, err=%v", pidFile, err)
			}
			if stderr.Len() != 0 {
				t.Errorf("expected empty stderr, got %q", stderr.String())
			}
		})
	}
}

func TestRunRejectsSecondInstanceAndPreservesPid(t *testing.T) {
	t.Cleanup(func() { pterm.SetDefaultOutput(os.Stdout) })
	pterm.SetDefaultOutput(io.Discard)

	root := newCLIFixture(t, []string{"web/modules/custom", "web/themes/custom"})
	pidFile := config.GetPidFile(root)
	if err := os.MkdirAll(filepath.Dir(pidFile), 0700); err != nil {
		t.Fatal(err)
	}
	owner := fmt.Sprintf("%d", os.Getpid())
	if err := os.WriteFile(pidFile, []byte(owner), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := runWithContext(context.Background(), []string{root, "--no-tui"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1 for duplicate instance, got %d (stdout=%q stderr=%q)", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "already running") {
		t.Fatalf("expected already-running error on stderr, got %q", stderr.String())
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("expected owner PID file to remain, got %v", err)
	}
	if string(data) != owner {
		t.Fatalf("PID file changed from %q to %q", owner, string(data))
	}
}
