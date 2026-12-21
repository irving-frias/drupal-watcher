package config_test

import (
	"io/fs"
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

func copyConfigFixture(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("testdata", name)
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("copy fixture %s: %v", name, err)
	}
	return dst
}

func TestLoadConfigDrupalVersionFixtures(t *testing.T) {
	cases := []struct {
		fixture        string
		drupalRoot     string
		drushCommand   string
		route          string
		expectRecipes  bool
		expectTplRoute bool
	}{
		{"drupal7", ".", "cc all", "sites/all/modules/custom", false, true},
		{"drupal8", "web", "cr", "web/modules/custom", true, false},
		{"drupal9", "web", "cr", "web/modules/custom", true, false},
		{"drupal10", "web", "cr", "web/modules/custom", true, false},
		{"drupal11", "web", "cr", "web/modules/custom", true, false},
		{"drupal12", "web", "cr", "web/modules/custom", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			root := copyConfigFixture(t, tc.fixture)
			m := config.NewManager()
			cfg, err := m.LoadConfig(root)
			if err != nil {
				t.Fatalf("LoadConfig: %v", err)
			}
			if cfg.DrupalRoot == nil || *cfg.DrupalRoot != tc.drupalRoot {
				t.Fatalf("drupalRoot = %v, want %q", cfg.DrupalRoot, tc.drupalRoot)
			}
			if cfg.DrushCommand != tc.drushCommand {
				t.Errorf("drushCommand = %q, want %q", cfg.DrushCommand, tc.drushCommand)
			}
			if !containsString(cfg.Routes, tc.route) {
				t.Errorf("expected route %q in %v", tc.route, cfg.Routes)
			}
			hasRecipes := containsString(cfg.Routes, "web/recipes") || containsString(cfg.Routes, "recipes")
			if hasRecipes != tc.expectRecipes {
				t.Errorf("recipes route presence = %v, want %v (routes=%v)", hasRecipes, tc.expectRecipes, cfg.Routes)
			}
			_, hasTplPattern := cfg.CommandsPerPattern[".tpl.php"]
			if hasTplPattern != tc.expectTplRoute {
				t.Errorf(".tpl.php command presence = %v, want %v", hasTplPattern, tc.expectTplRoute)
			}
			if tc.expectTplRoute && cfg.CommandsPerPattern[".tpl.php"] != "cc theme-registry" {
				t.Errorf("expected Drupal 7 .tpl.php command, got %q", cfg.CommandsPerPattern[".tpl.php"])
			}
			if !tc.expectTplRoute && cfg.CommandsPerPattern[".module"] != "cc plugin" {
				t.Errorf("expected modern .module command, got %q", cfg.CommandsPerPattern[".module"])
			}
			if cfg.LintCommands[".php"] != "php -l" || cfg.LintTimeoutMs != 30000 {
				t.Errorf("expected merged lint defaults, got %q timeout %d", cfg.LintCommands[".php"], cfg.LintTimeoutMs)
			}
		})
	}
}

func TestGetDefaultConfigDrupalVersionFixtures(t *testing.T) {
	cases := []struct {
		fixture       string
		wantDrush     string
		wantPattern   string
		wantCommand   string
		expectRecipes bool
	}{
		{"drupal7", "cc all", ".tpl.php", "cc theme-registry", false},
		{"drupal8", "cr", ".html.twig", "cc render", true},
		{"drupal9", "cr", ".html.twig", "cc render", true},
		{"drupal10", "cr", ".html.twig", "cc render", true},
		{"drupal11", "cr", ".html.twig", "cc render", true},
		{"drupal12", "cr", ".html.twig", "cc render", true},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			root := copyConfigFixture(t, tc.fixture)
			m := config.NewManager()
			cfg := m.GetDefaultConfig(root)
			if cfg.DrushCommand != tc.wantDrush {
				t.Errorf("drushCommand = %q, want %q", cfg.DrushCommand, tc.wantDrush)
			}
			if !containsString(cfg.Patterns, tc.wantPattern) {
				t.Errorf("expected pattern %q in %v", tc.wantPattern, cfg.Patterns)
			}
			if got := cfg.CommandsPerPattern[tc.wantPattern]; got != tc.wantCommand {
				t.Errorf("commandsPerPattern[%q] = %q, want %q", tc.wantPattern, got, tc.wantCommand)
			}
			hasRecipes := containsString(cfg.Routes, "web/recipes") || containsString(cfg.Routes, "recipes")
			if hasRecipes != tc.expectRecipes {
				t.Errorf("recipes route presence = %v, want %v (routes=%v)", hasRecipes, tc.expectRecipes, cfg.Routes)
			}
		})
	}
}

func TestLoadConfigMigratesLegacyYAMLFixture(t *testing.T) {
	root := copyConfigFixture(t, "migration")
	m := config.NewManager()
	cfg, err := m.LoadConfig(root)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Debounce != 500 {
		t.Errorf("expected debounce 500 preserved, got %d", cfg.Debounce)
	}
	if got := cfg.CommandsPerPattern[".html.twig"]; got != "cc render" {
		t.Errorf("expected cc twig migrated to cc render, got %q", got)
	}
	if got := cfg.CommandsPerPattern[".module"]; got != "cr" {
		t.Errorf("expected cc all migrated to cr, got %q", got)
	}
	if got := cfg.CommandsPerPattern[".twig"]; got != "cc render" {
		t.Errorf("expected default .twig command merged, got %q", got)
	}
}

func TestLoadConfigJSONMigrationPersists(t *testing.T) {
	tmp := t.TempDir()
	legacy := `{
  "routes": ["docroot/modules/custom"],
  "patterns": [".html.twig"],
  "debounce": 400,
  "commandsPerPattern": {
    ".html.twig": "cc twig"
  }
}`
	jsonPath := filepath.Join(tmp, "watcher.config.json")
	if err := os.WriteFile(jsonPath, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}

	m := config.NewManager()
	cfg, err := m.LoadConfig(tmp)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := cfg.CommandsPerPattern[".html.twig"]; got != "cc render" {
		t.Errorf("expected migrated command in memory, got %q", got)
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"cc render"`) || strings.Contains(string(data), `"cc twig"`) {
		t.Errorf("expected migrated command persisted to JSON config, got:\n%s", data)
	}

	m2 := config.NewManager()
	reloaded, err := m2.LoadConfig(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.CommandsPerPattern[".html.twig"]; got != "cc render" {
		t.Errorf("expected migrated command after reload, got %q", got)
	}
}

func TestLoadConfigFreshMissingDoesNotCreateFiles(t *testing.T) {
	root := t.TempDir()
	m := config.NewManager()

	if _, err := m.LoadConfigFresh(root); err == nil {
		t.Fatal("expected error when no config file exists")
	}
	if _, err := os.Stat(filepath.Join(root, "configs", "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected LoadConfigFresh not to create configs/config.yaml, stat err = %v", err)
	}
}

func TestLoadConfigFreshReadsDiskWithoutCache(t *testing.T) {
	root := t.TempDir()
	cfgDir := filepath.Join(root, "configs")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("debounce: 250\npatterns:\n  - .php\n"), 0644); err != nil {
		t.Fatal(err)
	}
	m := config.NewManager()
	if _, err := m.LoadConfig(root); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	cfg, err := m.LoadConfigFresh(root)
	if err != nil {
		t.Fatalf("LoadConfigFresh: %v", err)
	}
	if cfg.Debounce != 250 {
		t.Fatalf("fresh debounce = %d, want 250", cfg.Debounce)
	}

	if err := os.WriteFile(cfgPath, []byte("debounce: 350\npatterns:\n  - .php\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err = m.LoadConfigFresh(root)
	if err != nil {
		t.Fatalf("LoadConfigFresh after edit: %v", err)
	}
	if cfg.Debounce != 350 {
		t.Fatalf("fresh debounce after edit = %d, want 350", cfg.Debounce)
	}
}

func TestLoadConfigFreshLegacyJSON(t *testing.T) {
	root := t.TempDir()
	legacy := `{"debounce": 425, "commandsPerPattern": {".html.twig": "cc twig"}}`
	if err := os.WriteFile(filepath.Join(root, "watcher.config.json"), []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	m := config.NewManager()
	cfg, err := m.LoadConfigFresh(root)
	if err != nil {
		t.Fatalf("LoadConfigFresh legacy: %v", err)
	}
	if cfg.Debounce != 425 {
		t.Errorf("legacy debounce = %d, want 425", cfg.Debounce)
	}
	if got := cfg.CommandsPerPattern[".html.twig"]; got != "cc render" {
		t.Errorf("expected migration in memory, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "configs", "config.yaml")); !os.IsNotExist(err) {
		t.Errorf("expected no YAML config to be created, stat err = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "watcher.config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"cc twig"`) {
		t.Errorf("expected LoadConfigFresh not to persist migrations, got %s", data)
	}
}

func TestLoadConfigFreshInvalidConfig(t *testing.T) {
	root := t.TempDir()
	cfgDir := filepath.Join(root, "configs")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte("debounce: [\n"), 0644); err != nil {
		t.Fatal(err)
	}
	m := config.NewManager()
	if _, err := m.LoadConfigFresh(root); err == nil {
		t.Fatal("expected error for invalid YAML config")
	}

	root2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root2, "watcher.config.json"), []byte("{invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.LoadConfigFresh(root2); err == nil {
		t.Fatal("expected error for invalid legacy JSON config")
	}
}

func TestRawConfigSettingsIncludesYAMLAndEnvWithoutDefaults(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	yamlData := "debounce: 0\nwatchMode: bogus\nroutes:\n  - web/modules/custom\n"
	if err := os.WriteFile(filepath.Join(root, "configs", "config.yaml"), []byte(yamlData), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DRUPAL_WATCHER_POLL_INTERVAL", "-5")

	m := config.NewManager()
	raw, err := m.RawConfigSettings(root)
	if err != nil {
		t.Fatalf("RawConfigSettings: %v", err)
	}
	if got := raw["debounce"]; got != 0 {
		t.Errorf("raw debounce = %#v, want 0", got)
	}
	if got := raw["watchmode"]; got != "bogus" {
		t.Errorf("raw watchmode = %#v, want bogus", got)
	}
	if got := raw["pollinterval"]; got != "-5" {
		t.Errorf("raw pollinterval = %#v, want -5", got)
	}
	if _, ok := raw["linttimeoutms"]; ok {
		t.Error("expected omitted lintTimeoutMs not to appear in raw settings")
	}
}
