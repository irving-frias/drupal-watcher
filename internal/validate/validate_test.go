package validate

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateCommand(t *testing.T) {
	cases := []struct {
		cmd  string
		want bool
	}{
		{"cr", true},
		{"cache:rebuild", true},
		{"cc render", true},
		{"cc plugin", true},
		{"cc theme", true},
		{"cc registry", true},
		{"cc all", true},
		{"cc render,plugin", true},
		{"cc bad$type", false},
		{"php -l", true},
		{"yaml", true},
		{"unknown", false},
		{"rm -rf", false},
	}
	for _, tc := range cases {
		got := validateCommand(tc.cmd)
		if got != tc.want {
			t.Errorf("validateCommand(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
}

func TestValidateLintExtension(t *testing.T) {
	cases := map[string]bool{
		".php":        true,
		".html.twig":  true,
		".info.yml":   true,
		".tpl.php":    true,
		".my-ext_2":   true,
		"php":         false,
		"":            false,
		".":           false,
		".php/evil":   false,
		".php ":       false,
		"..php":       false,
		".php;rm -rf": false,
	}
	for ext, want := range cases {
		if got := validLintExtension(ext); got != want {
			t.Errorf("validLintExtension(%q) = %v, want %v", ext, got, want)
		}
	}
}

func TestValidatePostClearCommand(t *testing.T) {
	if ok, msg := validatePostClearCommand("  "); !ok || !strings.Contains(msg, "Ignored") {
		t.Errorf("expected empty command to be ignored, got ok=%v msg=%q", ok, msg)
	}
	if ok, msg := validatePostClearCommand("echo ok && true"); !ok {
		t.Errorf("expected valid command, got msg=%q", msg)
	}
	if ok, msg := validatePostClearCommand("echo hi\x00there"); ok {
		t.Errorf("expected NUL byte to be rejected, got msg=%q", msg)
	}
	if _, err := exec.LookPath("sh"); err == nil {
		if ok, msg := validatePostClearCommand(`echo "unterminated`); ok || !strings.Contains(msg, "Invalid shell syntax") {
			t.Errorf("expected unterminated quote failure, got ok=%v msg=%q", ok, msg)
		}
	}
}

func TestValidateLintCommand(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "vendor", "bin", "phpstan")
	if err := os.MkdirAll(filepath.Dir(bin), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		cmd     string
		wantOK  bool
		wantMsg string
	}{
		{"", true, "Disabled"},
		{"yaml", true, "yaml"},
		{"vendor/bin/phpstan analyse {file}", true, ""},
		{`vendor/bin/phpstan analyse --memory-limit="1G" {file}`, true, ""},
		{"./vendor/bin/missing {file}", false, "Lint command not found"},
		{`phpstan "unterminated`, false, "Invalid lint command"},
	}
	for _, tc := range cases {
		ok, msg := validateLintCommand(tc.cmd, root)
		if ok != tc.wantOK {
			t.Errorf("validateLintCommand(%q) ok = %v, want %v (msg=%q)", tc.cmd, ok, tc.wantOK, msg)
		}
		if tc.wantMsg != "" && !strings.Contains(msg, tc.wantMsg) {
			t.Errorf("validateLintCommand(%q) msg = %q, want containing %q", tc.cmd, msg, tc.wantMsg)
		}
	}
}

func TestResultJSONShape(t *testing.T) {
	result := Result{
		Pass: false,
		Entries: []Entry{
			{Field: "config", Message: "ok", OK: true},
			{Field: "lintCommands[.php]", Message: "missing"},
		},
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{`"pass":false`, `"field":"config"`, `"message":"ok"`, `"ok":true`, `"ok":false`} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in JSON output: %s", want, got)
		}
	}
}

func TestFindPHPCS(t *testing.T) {
	got := findPHPCS(t.TempDir())
	if got != "" && got != "phpcs" {
		t.Logf("phpcs found at: %s", got)
	}
}

func TestValidate_NoConfig(t *testing.T) {
	// This will work with an empty dir
	result := Validate(t.TempDir())
	if result.Pass {
		t.Error("expected validation to fail in empty directory")
	}
	if len(result.Entries) == 0 {
		t.Error("expected at least some entries")
	}
}

func TestValidateInvalidConfigEntriesAndJSONStable(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	cfg := `routes:
  - web/modules/missing
drupalRoot: web
commandsPerPattern:
  .php: rm -rf
lintCommands:
  php: php -l
  .php: ./vendor/bin/missing {file}
postClearCommands:
  - "echo 'unterminated"
`
	if err := os.WriteFile(filepath.Join(root, "configs", "config.yaml"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}

	result := Validate(root)
	if result.Pass {
		t.Fatal("expected validation to fail for invalid fixture")
	}

	wants := map[string]string{
		"drupalRoot":               "Not found",
		"routes[0]":                "Not found",
		"commandsPerPattern[.php]": "Unknown command",
		"lintCommands[php]":        "Invalid lint extension",
		"lintCommands[.php]":       "Lint command not found",
	}
	if _, err := exec.LookPath("sh"); err == nil {
		wants["postClearCommands[0]"] = "Invalid shell syntax"
	}
	byField := make(map[string]Entry, len(result.Entries))
	for _, entry := range result.Entries {
		byField[entry.Field] = entry
	}
	for field, wantMsg := range wants {
		entry, ok := byField[field]
		if !ok {
			t.Errorf("missing entry for %q in %+v", field, result.Entries)
			continue
		}
		if entry.OK {
			t.Errorf("expected %q to fail, got %+v", field, entry)
		}
		if !strings.Contains(entry.Message, wantMsg) {
			t.Errorf("entry %q message = %q, want containing %q", field, entry.Message, wantMsg)
		}
	}
	if summary, ok := byField["summary"]; !ok || summary.OK || summary.Message != "Some checks failed" {
		t.Errorf("unexpected summary entry: %+v", summary)
	}

	b1, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if string(b1) != string(b2) {
		t.Fatalf("JSON output is not deterministic:\n%s\n%s", b1, b2)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b1, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 2 {
		t.Fatalf("expected only pass and entries keys, got %s", b1)
	}
	if _, ok := raw["pass"]; !ok {
		t.Errorf("missing pass key: %s", b1)
	}
	if _, ok := raw["entries"]; !ok {
		t.Errorf("missing entries key: %s", b1)
	}

	var decoded Result
	if err := json.Unmarshal(b1, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Pass != result.Pass || len(decoded.Entries) != len(result.Entries) {
		t.Fatalf("round-trip mismatch: %+v vs %+v", decoded, result)
	}
	for i := range result.Entries {
		if decoded.Entries[i] != result.Entries[i] {
			t.Errorf("entry %d changed after round-trip: %+v vs %+v", i, decoded.Entries[i], result.Entries[i])
		}
	}
	reencoded, err := json.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if string(reencoded) != string(b1) {
		t.Errorf("JSON shape not stable after round-trip:\n%s\n%s", b1, reencoded)
	}
}
