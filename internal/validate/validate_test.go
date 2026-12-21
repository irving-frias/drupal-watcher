package validate

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irving-frias/drupal-watcher/internal/config"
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

func TestValidateRawConfigValuesRejectsInvalidWatchModeAndRanges(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	cfg := "watchMode: sometimes\ndebounce: 0\npollInterval: -10\nlintTimeoutMs: 0\neventBufferSize: -1\n"
	if err := os.WriteFile(filepath.Join(root, "configs", "config.yaml"), []byte(cfg), 0644); err != nil {
		t.Fatal(err)
	}
	mgr := config.NewManager()
	res := Result{Pass: true}
	validateRawConfigValues(&res, mgr, root)
	if res.Pass {
		t.Fatal("expected validation failure for invalid raw config values")
	}
	want := map[string]string{
		"watchMode":       "Invalid watchMode",
		"debounce":        "expected a positive integer",
		"pollInterval":    "expected a positive integer",
		"lintTimeoutMs":   "expected a positive integer",
		"eventBufferSize": "expected a positive integer",
	}
	byField := make(map[string]Entry, len(res.Entries))
	for _, entry := range res.Entries {
		byField[entry.Field] = entry
	}
	for field, message := range want {
		entry, ok := byField[field]
		if !ok {
			t.Errorf("missing entry for %s in %+v", field, res.Entries)
			continue
		}
		if entry.OK {
			t.Errorf("expected %s entry to fail, got %+v", field, entry)
		}
		if !strings.Contains(entry.Message, message) {
			t.Errorf("%s message = %q, want containing %q", field, entry.Message, message)
		}
	}
}

func TestValidateRawConfigValuesAcceptsValidAndOmitted(t *testing.T) {
	t.Run("valid explicit values", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
			t.Fatal(err)
		}
		cfg := "watchMode: hybrid\ndebounce: 500\npollInterval: 1000\nlintTimeoutMs: 12000\neventBufferSize: 250\n"
		if err := os.WriteFile(filepath.Join(root, "configs", "config.yaml"), []byte(cfg), 0644); err != nil {
			t.Fatal(err)
		}
		res := Result{Pass: true}
		validateRawConfigValues(&res, config.NewManager(), root)
		if !res.Pass {
			t.Fatalf("expected valid values to pass, got %+v", res.Entries)
		}
		if len(res.Entries) != 5 {
			t.Fatalf("expected 5 OK entries, got %+v", res.Entries)
		}
		for _, entry := range res.Entries {
			if !entry.OK {
				t.Errorf("expected OK entry, got %+v", entry)
			}
		}
	})

	t.Run("omitted values use defaults and pass", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "configs", "config.yaml"), []byte("routes:\n  - web/modules/custom\n"), 0644); err != nil {
			t.Fatal(err)
		}
		res := Result{Pass: true}
		validateRawConfigValues(&res, config.NewManager(), root)
		if !res.Pass || len(res.Entries) != 0 {
			t.Fatalf("expected pass with no entries, pass=%v entries=%+v", res.Pass, res.Entries)
		}
	})

	t.Run("json fallback values are validated", func(t *testing.T) {
		root := t.TempDir()
		legacy := `{"watchMode":"poll","debounce":-5,"eventBufferSize":0}`
		if err := os.WriteFile(filepath.Join(root, "watcher.config.json"), []byte(legacy), 0644); err != nil {
			t.Fatal(err)
		}
		res := Result{Pass: true}
		validateRawConfigValues(&res, config.NewManager(), root)
		if res.Pass {
			t.Fatal("expected JSON config failures")
		}
		failed := map[string]bool{}
		for _, entry := range res.Entries {
			if !entry.OK {
				failed[entry.Field] = true
			}
		}
		if !failed["debounce"] || !failed["eventBufferSize"] {
			t.Fatalf("expected debounce and eventBufferSize failures, got %+v", res.Entries)
		}
		if failed["watchMode"] {
			t.Errorf("expected valid watchMode, got %+v", res.Entries)
		}
	})
}

func writeValidateFixture(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func validateSitesResult(t *testing.T, root, drupalRoot string, sites []string) Result {
	t.Helper()
	res := Result{Pass: true}
	cfg := &config.Config{Sites: sites}
	validateSites(&res, root, drupalRoot, cfg)
	return res
}

func TestValidateSitesUsesDrupalRootAndAliases(t *testing.T) {
	root := t.TempDir()
	drupalRoot := filepath.Join(root, "web")
	writeValidateFixture(t, filepath.Join(drupalRoot, "sites", "site1", "settings.php"), "<?php")
	writeValidateFixture(t, filepath.Join(root, "drush", "sites.yml"), "site1:\n  uri: 'https://site1.local'\n")

	res := validateSitesResult(t, root, drupalRoot, []string{"site1"})
	if !res.Pass {
		t.Fatalf("expected pass, got %+v", res.Entries)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("expected one site entry, got %+v", res.Entries)
	}
	entry := res.Entries[0]
	if entry.Field != "sites/site1" || !entry.OK || !strings.Contains(entry.Message, "https://site1.local") {
		t.Fatalf("unexpected entry: %+v", entry)
	}
}

func TestValidateSitesAutoDetectsMultiSiteNames(t *testing.T) {
	root := t.TempDir()
	drupalRoot := filepath.Join(root, "web")
	writeValidateFixture(t, filepath.Join(drupalRoot, "sites", "site1", "settings.php"), "<?php")
	writeValidateFixture(t, filepath.Join(drupalRoot, "sites", "site2", "settings.php"), "<?php")
	writeValidateFixture(t, filepath.Join(root, "drush", "sites.yml"),
		"site1:\n  uri: 'https://site1.local'\nsite2:\n  uri: 'https://site2.local'\n")

	res := validateSitesResult(t, root, drupalRoot, nil)
	if !res.Pass {
		t.Fatalf("expected pass, got %+v", res.Entries)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("expected entries for two sites, got %+v", res.Entries)
	}
	for i, name := range []string{"site1", "site2"} {
		if res.Entries[i].Field != "sites/"+name || !res.Entries[i].OK {
			t.Errorf("entry %d = %+v, want OK sites/%s", i, res.Entries[i], name)
		}
	}
}

func TestValidateSitesMissingAliasFails(t *testing.T) {
	root := t.TempDir()
	drupalRoot := filepath.Join(root, "web")
	writeValidateFixture(t, filepath.Join(drupalRoot, "sites", "site1", "settings.php"), "<?php")
	writeValidateFixture(t, filepath.Join(root, "drush", "sites.yml"), "site2:\n  uri: 'https://site2.local'\n")

	res := validateSitesResult(t, root, drupalRoot, []string{"site1"})
	if res.Pass {
		t.Fatal("expected validation failure for missing alias")
	}
	if len(res.Entries) != 1 || res.Entries[0].OK || !strings.Contains(res.Entries[0].Message, "not found") {
		t.Fatalf("unexpected entries: %+v", res.Entries)
	}
}

func TestValidateSitesRequiresAliasesWhenMultiSite(t *testing.T) {
	root := t.TempDir()
	drupalRoot := filepath.Join(root, "web")
	writeValidateFixture(t, filepath.Join(drupalRoot, "sites", "site1", "settings.php"), "<?php")

	res := validateSitesResult(t, root, drupalRoot, nil)
	if res.Pass {
		t.Fatal("expected validation failure without aliases")
	}
	if len(res.Entries) == 0 || res.Entries[0].Field != "sites" || !strings.Contains(res.Entries[0].Message, "Site aliases not available") {
		t.Fatalf("expected sites alias failure, got %+v", res.Entries)
	}
}

func TestValidateSitesChecksSettingsUnderDrupalRoot(t *testing.T) {
	root := t.TempDir()
	drupalRoot := filepath.Join(root, "web")
	// Old bug: settings.php located under project root instead of docroot.
	writeValidateFixture(t, filepath.Join(root, "sites", "site1", "settings.php"), "<?php")
	writeValidateFixture(t, filepath.Join(root, "drush", "sites.yml"), "site1:\n  uri: 'https://site1.local'\n")

	res := validateSitesResult(t, root, drupalRoot, []string{"site1"})
	if res.Pass {
		t.Fatal("expected failure when settings.php is not under drupalRoot")
	}
	want := filepath.Join(drupalRoot, "sites", "site1", "settings.php")
	if len(res.Entries) != 1 || !strings.Contains(res.Entries[0].Message, "settings.php not found") || !strings.Contains(res.Entries[0].Message, want) {
		t.Fatalf("unexpected entries: %+v", res.Entries)
	}
}

func TestValidateSitesSingleSiteNoop(t *testing.T) {
	root := t.TempDir()
	res := validateSitesResult(t, root, filepath.Join(root, "web"), nil)
	if !res.Pass || len(res.Entries) != 0 {
		t.Fatalf("expected no entries for single-site, got %+v", res)
	}
}

func TestFinalizeResultStrictTreatsWarningsAsErrors(t *testing.T) {
	t.Run("warning without strict still passes", func(t *testing.T) {
		res := Result{Pass: true, Entries: []Entry{{Field: "drupal", Message: "unknown", OK: true, Warning: true}}}
		finalizeResult(&res, false)
		if !res.Pass {
			t.Fatal("expected pass without strict")
		}
		if summary := res.Entries[len(res.Entries)-1]; !summary.OK || summary.Message != "All checks passed" {
			t.Fatalf("unexpected summary: %+v", summary)
		}
	})

	t.Run("warning with strict fails", func(t *testing.T) {
		res := Result{Pass: true, Entries: []Entry{{Field: "drupal", Message: "unknown", OK: true, Warning: true}}}
		finalizeResult(&res, true)
		if res.Pass {
			t.Fatal("expected strict validation to fail on warnings")
		}
		summary := res.Entries[len(res.Entries)-1]
		if summary.OK || !strings.Contains(summary.Message, "--strict") {
			t.Fatalf("unexpected summary: %+v", summary)
		}
		if !res.Entries[0].Warning || !res.Entries[0].OK {
			t.Fatalf("warning entry was modified: %+v", res.Entries[0])
		}
	})

	t.Run("strict without warnings passes", func(t *testing.T) {
		res := Result{Pass: true, Entries: []Entry{{Field: "config", Message: "ok", OK: true}}}
		finalizeResult(&res, true)
		if !res.Pass {
			t.Fatal("expected strict validation to pass without warnings")
		}
	})

	t.Run("existing failure stays failed", func(t *testing.T) {
		res := Result{Pass: false, Entries: []Entry{{Field: "routes[0]", Message: "missing"}}}
		finalizeResult(&res, true)
		if res.Pass {
			t.Fatal("expected failure to remain failed")
		}
		if summary := res.Entries[len(res.Entries)-1]; summary.Message != "Some checks failed" {
			t.Fatalf("unexpected summary: %+v", summary)
		}
	})
}

func TestValidateLegacyJSONConfigEntryIsWarning(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "watcher.config.json"), []byte(`{}`), 0644); err != nil {
		t.Fatal(err)
	}
	result := Validate(root)
	found := false
	for _, entry := range result.Entries {
		if entry.Field == "config.yaml" {
			found = true
			if !entry.OK || !entry.Warning || !strings.Contains(entry.Message, "JSON legacy") {
				t.Fatalf("expected warning for legacy JSON config, got %+v", entry)
			}
		}
	}
	if !found {
		t.Fatalf("missing config.yaml entry in %+v", result.Entries)
	}
}
