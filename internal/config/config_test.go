package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irving-frias/drupal-watcher/internal/config"
)

func TestNewManager(t *testing.T) {
	m := config.NewManager()
	if m == nil {
		t.Fatal("expected non-nil manager")
	}
}

func TestDetectDrupalRoot(t *testing.T) {
	tmp := t.TempDir()
	m := config.NewManager()

	// No Drupal root
	root := m.DetectDrupalRoot(tmp)
	if root != nil {
		t.Errorf("expected nil, got %v", *root)
	}

	// Create a Drupal-like structure
	docroot := filepath.Join(tmp, "docroot")
	if err := os.MkdirAll(filepath.Join(docroot, "core"), 0755); err != nil {
		t.Fatal(err)
	}

	root = m.DetectDrupalRoot(tmp)
	if root == nil || *root != "docroot" {
		t.Errorf("expected docroot, got %v", root)
	}

	// Test with web directory
	tmp2 := t.TempDir()
	web := filepath.Join(tmp2, "web")
	if err := os.MkdirAll(filepath.Join(web, "core"), 0755); err != nil {
		t.Fatal(err)
	}

	m2 := config.NewManager()
	root = m2.DetectDrupalRoot(tmp2)
	if root == nil || *root != "web" {
		t.Errorf("expected web, got %v", root)
	}
}

func TestGetDefaultConfig(t *testing.T) {
	m := config.NewManager()
	cfg := m.GetDefaultConfig("")

	if len(cfg.Routes) == 0 {
		t.Error("expected routes")
	}
	if cfg.Debounce != 800 {
		t.Errorf("expected debounce 800, got %d", cfg.Debounce)
	}
	if cfg.DrushCommand != "cr" {
		t.Errorf("expected drushCommand cr, got %s", cfg.DrushCommand)
	}
	if cfg.CommandsPerPattern == nil {
		t.Error("expected commandsPerPattern")
	}
}

func TestValidateConfig(t *testing.T) {
	m := config.NewManager()

	// Empty config should get defaults
	cfg := m.ValidateConfig(config.Config{}, "")
	if len(cfg.Routes) == 0 {
		t.Error("expected routes after validation")
	}
	if cfg.Debounce <= 0 {
		t.Errorf("expected positive debounce, got %d", cfg.Debounce)
	}

	// Custom values should be preserved (with defaults merged)
	customCfg := config.Config{
		Routes:   []string{"custom/route"},
		Debounce: 500,
	}
	cfg = m.ValidateConfig(customCfg, "")
	if len(cfg.Routes) != 1 || cfg.Routes[0] != "custom/route" {
		t.Errorf("expected custom route, got %v", cfg.Routes)
	}
	if cfg.Debounce != 500 {
		t.Errorf("expected debounce 500, got %d", cfg.Debounce)
	}
	if cfg.DrushCommand == "" {
		t.Error("expected default drushCommand")
	}
}

func TestSaveAndLoadConfig(t *testing.T) {
	tmp := t.TempDir()
	m := config.NewManager()

	cfg := config.Config{
		Routes:       []string{"test/routes"},
		Debounce:     300,
		DrushCommand: "cc all",
	}

	if err := m.SaveConfig(cfg, tmp); err != nil {
		t.Fatal(err)
	}

	loaded, err := m.LoadConfig(tmp)
	if err != nil {
		t.Fatal(err)
	}

	if len(loaded.Routes) != 1 || loaded.Routes[0] != "test/routes" {
		t.Errorf("expected test/routes, got %v", loaded.Routes)
	}
	if loaded.Debounce != 300 {
		t.Errorf("expected 300, got %d", loaded.Debounce)
	}
}

func TestLoadConfigInvalidJSON(t *testing.T) {
	tmp := t.TempDir()
	m := config.NewManager()

	if err := os.WriteFile(filepath.Join(tmp, "watcher.config.json"), []byte("{invalid"), 0644); err != nil {
		t.Fatal(err)
	}

	// Should fall back to defaults without error
	cfg, err := m.LoadConfig(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Routes) == 0 {
		t.Error("expected defaults for invalid JSON")
	}
}

func TestCache(t *testing.T) {
	tmp := t.TempDir()
	m := config.NewManager()

	// Load once
	cfg1, err := m.LoadConfig(tmp)
	if err != nil {
		t.Fatal(err)
	}
	// Load again (should use cache)
	cfg2, err := m.LoadConfig(tmp)
	if err != nil {
		t.Fatal(err)
	}

	if &cfg1 == &cfg2 {
		t.Error("LoadConfig should return a copy, not cached pointer")
	}

	// Invalidate
	m.InvalidateConfigCache(tmp)
	cfg3, err := m.LoadConfig(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if cfg3.Debounce != cfg1.Debounce {
		t.Errorf("expected same debounce after reload, got %d vs %d", cfg3.Debounce, cfg1.Debounce)
	}
}

func TestLoadConfigDottedMapKeys(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	yaml := []byte(`commandsPerPattern:
  .html.twig: cc render
  .links.menu.yml: cr
  .info.yml: cr
lintCommands:
  .php: php -l
debounce: 800
`)
	if err := os.WriteFile(filepath.Join(tmp, "configs", "config.yaml"), yaml, 0644); err != nil {
		t.Fatal(err)
	}

	m := config.NewManager()
	cfg, err := m.LoadConfig(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.CommandsPerPattern[".html.twig"]; got != "cc render" {
		t.Errorf("expected dotted Twig key to remain flat, got %q", got)
	}
	if got := cfg.CommandsPerPattern[".links.menu.yml"]; got != "cr" {
		t.Errorf("expected dotted menu key to remain flat, got %q", got)
	}
	if got := cfg.LintCommands[".php"]; got != "php -l" {
		t.Errorf("expected PHP lint command, got %q", got)
	}
}

func TestLoadConfigInvalidYAML(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "configs", "config.yaml"), []byte("routes: [\n"), 0644); err != nil {
		t.Fatal(err)
	}

	m := config.NewManager()
	if _, err := m.LoadConfig(tmp); err == nil {
		t.Fatal("expected malformed YAML to return an error")
	}
}

func TestPIDWriteAndCheck(t *testing.T) {
	tmp := t.TempDir()

	if err := config.WritePid(tmp); err != nil {
		t.Fatal(err)
	}

	status, err := config.CheckPid(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if status == nil {
		t.Fatal("expected PID to exist")
	}
	if status == "stale" {
		t.Fatal("expected valid PID")
	}
}

func TestPIDRemove(t *testing.T) {
	tmp := t.TempDir()

	_ = config.WritePid(tmp)
	_ = config.RemovePid(tmp)

	status, err := config.CheckPid(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if status != nil {
		t.Errorf("expected nil after removal, got %v", status)
	}
}

func TestStarttime(t *testing.T) {
	tmp := t.TempDir()

	if err := config.WriteStarttime(tmp); err != nil {
		t.Fatal(err)
	}

	st, err := config.GetStarttime(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if st <= 0 {
		t.Errorf("expected positive starttime, got %d", st)
	}

	_ = config.RemoveStarttime(tmp)
	st, err = config.GetStarttime(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if st != 0 {
		t.Errorf("expected 0 after removal, got %d", st)
	}
}

func TestCommandsPerPatternMerge(t *testing.T) {
	m := config.NewManager()
	cfg := config.Config{
		CommandsPerPattern: map[string]string{
			".php": "custom command",
		},
	}
	validated := m.ValidateConfig(cfg, "")

	if validated.CommandsPerPattern[".html.twig"] != "cc render" {
		t.Error("expected default for .html.twig to be preserved")
	}
	if validated.CommandsPerPattern[".php"] != "custom command" {
		t.Errorf("expected custom override, got %s", validated.CommandsPerPattern[".php"])
	}
}

func TestRouteNormalization(t *testing.T) {
	m := config.NewManager()
	cfg := config.Config{
		Routes: []string{"./docroot//modules/custom/"},
	}
	validated := m.ValidateConfig(cfg, "")

	if len(validated.Routes) != 1 {
		t.Fatalf("expected 1 route, got %v", validated.Routes)
	}
	expected := "docroot/modules/custom"
	if validated.Routes[0] != expected {
		t.Errorf("expected %s, got %s", expected, validated.Routes[0])
	}
}

func TestValidateConfigMergesLintCommands(t *testing.T) {
	m := config.NewManager()
	cfg := m.ValidateConfig(config.Config{
		LintCommands: map[string]string{
			".php":  "",
			".twig": "vendor/bin/twig-lint {file}",
		},
	}, "")

	if got := cfg.LintCommands[".twig"]; got != "vendor/bin/twig-lint {file}" {
		t.Errorf("expected custom .twig command, got %q", got)
	}
	if got, ok := cfg.LintCommands[".php"]; !ok || got != "" {
		t.Errorf("expected explicit empty .php override to be preserved, got %q (present=%v)", got, ok)
	}
	if got := cfg.LintCommands[".module"]; got != "php -l" {
		t.Errorf("expected default .module command, got %q", got)
	}
	if got := cfg.LintCommands[".yaml"]; got != "yaml" {
		t.Errorf("expected default .yaml command, got %q", got)
	}
}

func TestSaveConfigUsesCamelCaseYAML(t *testing.T) {
	tmp := t.TempDir()
	m := config.NewManager()
	if _, err := m.LoadConfig(tmp); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(tmp, "configs", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, key := range []string{"commandsPerPattern:", "lintCommands:", "lintTimeoutMs:", "excludePatterns:", "showLogo:", "watchMode: auto"} {
		if !strings.Contains(content, key) {
			t.Errorf("expected %q in generated YAML:\n%s", key, content)
		}
	}
	for _, key := range []string{"commandsperpattern:", "lintcommands:", "linttimeoutms:"} {
		if strings.Contains(content, key) {
			t.Errorf("unexpected lowercased key %q in generated YAML:\n%s", key, content)
		}
	}

	reloaded, err := m.LoadConfig(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.LintTimeoutMs != 30000 {
		t.Errorf("expected lintTimeoutMs 30000 after reload, got %d", reloaded.LintTimeoutMs)
	}
	if reloaded.CommandsPerPattern[".html.twig"] != "cc render" {
		t.Errorf("expected commandsPerPattern to round-trip, got %v", reloaded.CommandsPerPattern)
	}
}

func TestLintTimeoutDefaultAndOverride(t *testing.T) {
	m := config.NewManager()
	def := m.GetDefaultConfig(t.TempDir())
	if def.LintTimeoutMs != 30000 {
		t.Fatalf("expected default lintTimeoutMs 30000, got %d", def.LintTimeoutMs)
	}
	cfg := m.ValidateConfig(config.Config{LintTimeoutMs: 5000}, t.TempDir())
	if cfg.LintTimeoutMs != 5000 {
		t.Errorf("expected custom lintTimeoutMs 5000, got %d", cfg.LintTimeoutMs)
	}
}

func TestSaveLogoPreferencePreservesYAML(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tmp, "configs", "config.yaml")
	original := "# keep this comment\nroutes:\n  - docroot/modules/custom\nshowLogo: true\ncustomField: keep-me\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}

	if err := config.SaveLogoPreference(tmp, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{"# keep this comment", "showLogo: false", "customField: keep-me"} {
		if !strings.Contains(content, want) {
			t.Errorf("expected %q to be preserved/updated:\n%s", want, content)
		}
	}
	if strings.Contains(content, "showLogo: true") {
		t.Errorf("expected showLogo to be updated:\n%s", content)
	}
}

func TestGetDefaultConfigModernPatterns(t *testing.T) {
	m := config.NewManager()
	cfg := m.GetDefaultConfig(t.TempDir())
	if cfg.DrushCommand != "cr" {
		t.Fatalf("expected cr default, got %q", cfg.DrushCommand)
	}
	for _, key := range []string{".install", ".profile", ".engine", ".libraries.yml"} {
		if _, ok := cfg.CommandsPerPattern[key]; !ok {
			t.Errorf("expected default command for %s", key)
		}
	}
	if _, ok := cfg.LintCommands[".install"]; !ok {
		t.Error("expected .install lint command")
	}
}

func TestGetDefaultConfigDrupal7(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "includes"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "includes", "bootstrap.inc"), []byte("define('VERSION', '7.103');"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "index.php"), []byte("<?php"), 0644); err != nil {
		t.Fatal(err)
	}
	m := config.NewManager()
	cfg := m.GetDefaultConfig(tmp)
	if cfg.DrushCommand != "cc all" {
		t.Fatalf("expected cc all for Drupal 7, got %q", cfg.DrushCommand)
	}
	if len(cfg.Routes) == 0 || cfg.Routes[0] != "sites/all/modules/custom" {
		t.Fatalf("expected Drupal 7 route, got %v", cfg.Routes)
	}
	if cfg.CommandsPerPattern[".module"] != "cc registry" {
		t.Fatalf("expected cc registry for Drupal 7 .module, got %q", cfg.CommandsPerPattern[".module"])
	}
}

func TestGetDefaultConfigIncludesRecipesRoute(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "web", "core"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "web", "recipes"), 0755); err != nil {
		t.Fatal(err)
	}
	m := config.NewManager()
	cfg := m.GetDefaultConfig(tmp)
	if !containsString(cfg.Routes, "web/recipes") {
		t.Fatalf("expected web/recipes route, got %v", cfg.Routes)
	}
}

func TestGetDefaultConfigIncludesProjectRecipesRoute(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "recipes"), 0755); err != nil {
		t.Fatal(err)
	}
	m := config.NewManager()
	cfg := m.GetDefaultConfig(tmp)
	if !containsString(cfg.Routes, "recipes") {
		t.Fatalf("expected recipes route, got %v", cfg.Routes)
	}
}

func TestValidateConfigAppendsRecipesRoute(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "recipes"), 0755); err != nil {
		t.Fatal(err)
	}
	m := config.NewManager()
	cfg := m.ValidateConfig(config.Config{Routes: []string{"web/modules/custom"}}, tmp)
	if !containsString(cfg.Routes, "recipes") {
		t.Fatalf("expected recipes route to be appended, got %v", cfg.Routes)
	}
}

func TestGetDefaultConfigDrupal7HasNoRecipesRoute(t *testing.T) {
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "includes"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "recipes"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "includes", "bootstrap.inc"), []byte("define('VERSION', '7.103');"), 0644); err != nil {
		t.Fatal(err)
	}
	m := config.NewManager()
	cfg := m.GetDefaultConfig(tmp)
	if containsString(cfg.Routes, "recipes") {
		t.Fatalf("expected no recipes route for Drupal 7, got %v", cfg.Routes)
	}
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func TestGetPidFile(t *testing.T) {
	path := config.GetPidFile("/test/root")
	if !filepath.IsAbs(path) {
		t.Errorf("expected absolute path, got %s", path)
	}
	base := filepath.Base(path)
	if len(base) < 20 || base[:16] != ".drupal-watcher-" || base[len(base)-4:] != ".pid" {
		t.Errorf("unexpected pid filename: %s", base)
	}
}
