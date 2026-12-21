package orchestrator

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	appmodules "github.com/irving-frias/drupal-watcher/internal/app/modules"
	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func TestBuildLintCheckersHonorsCustomCommands(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{
		LintCommands: map[string]string{
			".twig": "vendor/bin/twig-lint {file}",
			".php":  "vendor/bin/phpstan analyse {file}",
			".txt":  "",
		},
	}

	got := buildLintCheckers(cfg, root)

	if _, ok := got[".twig"].(*adapters.CommandLintChecker); !ok {
		t.Errorf("expected custom command checker for .twig, got %T", got[".twig"])
	}
	if _, ok := got[".php"].(*adapters.CommandLintChecker); !ok {
		t.Errorf("expected custom command checker for .php, got %T", got[".php"])
	}
	if _, ok := got[".txt"]; ok {
		t.Error("expected empty lint command to disable .txt linter")
	}
	if _, ok := got[".module"].(*adapters.PhpLintChecker); !ok {
		t.Errorf("expected default PHP checker for .module, got %T", got[".module"])
	}
	if _, ok := got[".yml"].(*adapters.YamlLintChecker); !ok {
		t.Errorf("expected default YAML checker for .yml, got %T", got[".yml"])
	}
}

func TestBuildLintCheckersRespectsDisabledExtensions(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{
		LintCommands: map[string]string{
			".php": "",
			".yml": "",
		},
	}

	got := buildLintCheckers(cfg, root)

	if _, ok := got[".php"]; ok {
		t.Error("expected .php linter to be disabled")
	}
	if _, ok := got[".module"]; !ok {
		t.Error("expected other PHP-like extensions to remain enabled")
	}
	if _, ok := got[".yml"]; ok {
		t.Error("expected .yml linter to be disabled")
	}
	if _, ok := got[".yaml"]; !ok {
		t.Error("expected .yaml linter to remain enabled")
	}
}

func TestBuildLintCheckersPHPCsStandard(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{
		PhpCsStandard: "Drupal",
		LintCommands: map[string]string{
			".php": "php -l",
			".inc": "php -l {file}",
		},
	}

	got := buildLintCheckers(cfg, root)

	if _, ok := got[".php"].(*adapters.PhpCsLintChecker); !ok {
		t.Errorf("expected phpcs checker for .php, got %T", got[".php"])
	}
	if _, ok := got[".inc"].(*adapters.PhpCsLintChecker); !ok {
		t.Errorf("expected phpcs checker for .inc, got %T", got[".inc"])
	}
	if _, ok := got[".module"].(*adapters.PhpCsLintChecker); !ok {
		t.Errorf("expected phpcs checker for .module, got %T", got[".module"])
	}
}

func TestBuildLintCheckersCustomExtensionAndCompoundSuffix(t *testing.T) {
	root := t.TempDir()
	cfg := &config.Config{
		LintCommands: map[string]string{
			".html.twig": "vendor/bin/twig-lint {file}",
			".twig":      "vendor/bin/twig-lint --short {file}",
		},
	}

	got := buildLintCheckers(cfg, root)
	if _, ok := got[".html.twig"].(*adapters.CommandLintChecker); !ok {
		t.Errorf("expected custom checker for .html.twig, got %T", got[".html.twig"])
	}
	if _, ok := got[".twig"].(*adapters.CommandLintChecker); !ok {
		t.Errorf("expected custom checker for .twig, got %T", got[".twig"])
	}
}

func TestNewEngineSetsLintTimeout(t *testing.T) {
	e := NewEngine(EngineConfig{})
	if e.LintTimeout != 30*time.Second {
		t.Errorf("expected default lint timeout 30s, got %s", e.LintTimeout)
	}
	e = NewEngine(EngineConfig{LintTimeout: 2 * time.Second})
	if e.LintTimeout != 2*time.Second {
		t.Errorf("expected custom lint timeout 2s, got %s", e.LintTimeout)
	}
}

func TestBuildLintCheckersAvailableWhenSkipLint(t *testing.T) {
	cfg := &config.Config{
		SkipLint:     true,
		LintCommands: map[string]string{".php": "php -l"},
	}
	got := buildLintCheckers(cfg, t.TempDir())
	if len(got) == 0 {
		t.Fatal("expected lint checkers to be built so lint can be enabled at runtime")
	}
	if _, ok := got[".php"]; !ok {
		t.Errorf("expected .php checker, got %v", got)
	}
	e := NewEngine(EngineConfig{SkipLint: true, LintCheckers: got})
	if e.LintEnabled() {
		t.Fatal("expected lint to start disabled when skipLint is true")
	}
	e.SetLintEnabled(true)
	if !e.LintEnabled() {
		t.Fatal("expected lint to be enabled after runtime toggle")
	}
}

func TestSiteExecutorFactoryDryRun(t *testing.T) {
	site := core.SiteInfo{Name: "site1", URI: "https://site1.local"}

	dry := siteExecutorFactory(&config.Config{}, true)
	if _, ok := dry(site).(*adapters.DryRunExecutor); !ok {
		t.Fatalf("expected dry-run executor, got %T", dry(site))
	}

	normal := siteExecutorFactory(&config.Config{}, false)
	if _, ok := normal(site).(*adapters.SiteAwareDrushExecutor); !ok {
		t.Fatalf("expected site-aware executor, got %T", normal(site))
	}
}

func writeReloaderConfig(t *testing.T, workDir, contents string) {
	t.Helper()
	cfgDir := filepath.Join(workDir, "configs")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func loadReloaderInitial(t *testing.T, workDir string) *config.Config {
	t.Helper()
	cfg, err := config.NewManager().LoadConfigFresh(workDir)
	if err != nil {
		t.Fatalf("LoadConfigFresh: %v", err)
	}
	appmodules.NormalizeRoutes(&cfg, workDir)
	dr := workDir
	if cfg.DrupalRoot != nil {
		if filepath.IsAbs(*cfg.DrupalRoot) {
			dr = *cfg.DrupalRoot
		} else {
			dr = filepath.Join(workDir, *cfg.DrupalRoot)
		}
	}
	if err := appmodules.ResolveSites(&cfg, dr, workDir); err != nil {
		t.Fatalf("ResolveSites: %v", err)
	}
	return &cfg
}

func TestDiffConfigFields(t *testing.T) {
	changed, restart := diffConfigFields(nil, nil)
	if len(changed) != 0 || len(restart) != 0 {
		t.Fatalf("expected no changes for nil configs, got changed=%v restart=%v", changed, restart)
	}

	base := &config.Config{
		Routes:             []string{"a"},
		Patterns:           []string{".php"},
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
		SkipLint:           false,
		WatchMode:          "auto",
	}
	same := *base
	same.ShowLogo = !base.ShowLogo
	changed, restart = diffConfigFields(base, &same)
	if len(changed) != 0 || len(restart) != 0 {
		t.Fatalf("showLogo should be ignored, got changed=%v restart=%v", changed, restart)
	}

	next := *base
	next.Routes = []string{"a", "b"}
	next.Patterns = []string{".php", ".twig"}
	next.ExcludePatterns = []string{"ignored"}
	next.Debounce = 500
	next.CommandsPerPattern = map[string]string{".php": "cr"}
	next.LintCommands = map[string]string{".php": "php -l"}
	next.LintTimeoutMs = 1000
	next.PhpCsStandard = "Drupal"
	next.SkipLint = true
	next.DrushCmd = stringPtr("drush")
	next.DrushCommand = "cc all"
	next.DrushArgs = []string{"--quiet"}
	next.PostClearCommands = []string{"true"}
	next.Notify = true
	next.DrupalRoot = stringPtr("web")
	next.Sites = []string{"site1"}
	next.SetResolvedSites([]core.SiteInfo{{Name: "site1", URI: "https://site1.local"}})
	next.WatchMode = "poll"
	next.PollInterval = 1000
	next.EventBufferSize = 100

	changed, restart = diffConfigFields(base, &next)
	wantChanged := []string{
		"routes", "patterns", "excludePatterns", "debounce",
		"commandsPerPattern", "lintCommands", "lintTimeoutMs", "phpCsStandard",
		"skipLint", "drushCmd", "drushCommand", "drushArgs", "postClearCommands",
		"notify", "drupalRoot", "sites", "resolvedSites",
	}
	if !slices.Equal(changed, wantChanged) {
		t.Errorf("changed = %v, want %v", changed, wantChanged)
	}
	wantRestart := []string{"watchMode", "pollInterval", "eventBufferSize"}
	if !slices.Equal(restart, wantRestart) {
		t.Errorf("restartRequired = %v, want %v", restart, wantRestart)
	}

	if !equalStringPtr(nil, nil) || equalStringPtr(nil, stringPtr("")) || equalStringPtr(stringPtr("a"), nil) {
		t.Error("unexpected equalStringPtr nil comparisons")
	}
	if !equalStringPtr(stringPtr("a"), stringPtr("a")) || equalStringPtr(stringPtr("a"), stringPtr("b")) {
		t.Error("unexpected equalStringPtr value comparisons")
	}
}

func stringPtr(s string) *string { return &s }

func TestConfigSignatureChangesWithFileContents(t *testing.T) {
	workDir := t.TempDir()
	sigMissing1, err := configSignature(workDir)
	if err != nil {
		t.Fatalf("configSignature missing: %v", err)
	}
	sigMissing2, err := configSignature(workDir)
	if err != nil {
		t.Fatalf("configSignature missing again: %v", err)
	}
	if sigMissing1 != sigMissing2 {
		t.Fatal("expected identical signature for unchanged missing files")
	}

	writeReloaderConfig(t, workDir, "debounce: 100\n")
	sigA, err := configSignature(workDir)
	if err != nil {
		t.Fatalf("configSignature A: %v", err)
	}
	if sigA == sigMissing1 {
		t.Fatal("expected signature to change after creating config")
	}
	writeReloaderConfig(t, workDir, "debounce: 200\n")
	sigB, err := configSignature(workDir)
	if err != nil {
		t.Fatalf("configSignature B: %v", err)
	}
	if sigB == sigA {
		t.Fatal("expected signature to change after editing config")
	}
}

func TestNewConfigReloaderYAML(t *testing.T) {
	workDir := t.TempDir()
	writeReloaderConfig(t, workDir, ""+
		"debounce: 250\n"+
		"patterns:\n  - .php\n"+
		"excludePatterns:\n  - ignored\n"+
		"routes:\n  - web/modules/custom\n")
	initial := loadReloaderInitial(t, workDir)
	reload := newConfigReloader(workDir, true, initial)

	// The first poll consumes the initial signature without reporting changes.
	rc, err := reload()
	if err != nil {
		t.Fatalf("first reload: %v", err)
	}
	if len(rc.Changed) != 0 || len(rc.RestartRequired) != 0 {
		t.Fatalf("expected empty payload on first unchanged poll, got %+v", rc)
	}
	rc, err = reload()
	if err != nil || len(rc.Changed) != 0 || len(rc.RestartRequired) != 0 {
		t.Fatalf("expected empty payload on repeat poll, got %+v err=%v", rc, err)
	}

	// A live field plus showLogo (ignored) triggers a live reload only.
	writeReloaderConfig(t, workDir, ""+
		"debounce: 400\n"+
		"patterns:\n  - .php\n"+
		"excludePatterns:\n  - ignored\n"+
		"routes:\n  - web/modules/custom\n"+
		"showLogo: false\n")
	rc, err = reload()
	if err != nil {
		t.Fatalf("reload after live edit: %v", err)
	}
	if !slices.Equal(rc.Changed, []string{"debounce"}) || len(rc.RestartRequired) != 0 {
		t.Fatalf("changed=%v restart=%v, want debounce only", rc.Changed, rc.RestartRequired)
	}
	if rc.Debounce != 400 {
		t.Errorf("debounce = %d, want 400", rc.Debounce)
	}
	if rc.SkipLint != nil {
		t.Errorf("expected SkipLint nil when skipLint unchanged, got %v", *rc.SkipLint)
	}
	if rc.LintTimeout != 30*time.Second {
		t.Errorf("lint timeout = %s, want 30s", rc.LintTimeout)
	}
	if _, ok := rc.Executor.(*adapters.DryRunExecutor); !ok {
		t.Errorf("expected DryRunExecutor, got %T", rc.Executor)
	}
	if _, ok := rc.SiteExecutorFactory(core.SiteInfo{Name: "site1"}).(*adapters.DryRunExecutor); !ok {
		t.Errorf("expected dry-run site executor factory")
	}
	wantRoute := filepath.Join(workDir, "web", "modules", "custom")
	if !slices.Equal(rc.Routes, []string{wantRoute}) {
		t.Errorf("routes = %v, want [%s]", rc.Routes, wantRoute)
	}
	if rc.DrupalRoot != filepath.Join(workDir, "docroot") {
		t.Errorf("drupal root = %q", rc.DrupalRoot)
	}
	if len(rc.Patterns) != 1 || rc.Patterns[0] != ".php" {
		t.Errorf("patterns = %v, want [.php]", rc.Patterns)
	}
	if len(rc.ExcludePatterns) != 1 || rc.ExcludePatterns[0] != "ignored" {
		t.Errorf("excludePatterns = %v, want [ignored]", rc.ExcludePatterns)
	}
	if len(rc.LintCheckers) == 0 {
		t.Error("expected lint checkers to be built")
	}
	if rc.CommandsPerPattern[".php"] != "cc plugin" {
		t.Errorf("commandsPerPattern[.php] = %q, want cc plugin", rc.CommandsPerPattern[".php"])
	}

	// Same file again yields nothing.
	rc, err = reload()
	if err != nil || len(rc.Changed) != 0 || len(rc.RestartRequired) != 0 {
		t.Fatalf("expected empty payload after reload, got %+v err=%v", rc, err)
	}

	// Restart-only fields are reported but still request a reload payload.
	writeReloaderConfig(t, workDir, ""+
		"debounce: 400\n"+
		"patterns:\n  - .php\n"+
		"excludePatterns:\n  - ignored\n"+
		"routes:\n  - web/modules/custom\n"+
		"watchMode: poll\n"+
		"pollInterval: 750\n")
	rc, err = reload()
	if err != nil {
		t.Fatalf("reload after restart-only edit: %v", err)
	}
	if len(rc.Changed) != 0 {
		t.Errorf("changed = %v, want none", rc.Changed)
	}
	if !slices.Equal(rc.RestartRequired, []string{"watchMode", "pollInterval"}) {
		t.Errorf("restartRequired = %v, want [watchMode pollInterval]", rc.RestartRequired)
	}
	if rc.Debounce != 400 {
		t.Errorf("debounce = %d, want 400", rc.Debounce)
	}

	// skipLint is only set in the payload when it actually changed.
	writeReloaderConfig(t, workDir, ""+
		"debounce: 400\n"+
		"patterns:\n  - .php\n"+
		"excludePatterns:\n  - ignored\n"+
		"routes:\n  - web/modules/custom\n"+
		"watchMode: poll\n"+
		"pollInterval: 750\n"+
		"skipLint: true\n")
	rc, err = reload()
	if err != nil {
		t.Fatalf("reload after skipLint edit: %v", err)
	}
	if !slices.Equal(rc.Changed, []string{"skipLint"}) {
		t.Errorf("changed = %v, want [skipLint]", rc.Changed)
	}
	if rc.SkipLint == nil || !*rc.SkipLint {
		t.Fatalf("expected SkipLint true, got %v", rc.SkipLint)
	}

	writeReloaderConfig(t, workDir, ""+
		"debounce: 500\n"+
		"patterns:\n  - .php\n"+
		"excludePatterns:\n  - ignored\n"+
		"routes:\n  - web/modules/custom\n"+
		"watchMode: poll\n"+
		"pollInterval: 750\n"+
		"skipLint: true\n")
	rc, err = reload()
	if err != nil {
		t.Fatalf("reload after second debounce edit: %v", err)
	}
	if !slices.Equal(rc.Changed, []string{"debounce"}) {
		t.Errorf("changed = %v, want [debounce]", rc.Changed)
	}
	if rc.SkipLint != nil {
		t.Errorf("expected SkipLint nil when unchanged, got %v", *rc.SkipLint)
	}
}

func TestNewConfigReloaderErrorDoesNotSpam(t *testing.T) {
	workDir := t.TempDir()
	writeReloaderConfig(t, workDir, "debounce: 250\npatterns:\n  - .php\n")
	initial := loadReloaderInitial(t, workDir)
	reload := newConfigReloader(workDir, true, initial)
	if rc, err := reload(); err != nil || len(rc.Changed) != 0 {
		t.Fatalf("initial reload = %+v, %v", rc, err)
	}

	writeReloaderConfig(t, workDir, "debounce: [\n")
	if _, err := reload(); err == nil {
		t.Fatal("expected error for invalid YAML")
	}
	// The same broken content must not report the error again.
	if rc, err := reload(); err != nil || len(rc.Changed) != 0 || len(rc.RestartRequired) != 0 {
		t.Fatalf("repeat poll after error = %+v, %v; want empty payload and nil error", rc, err)
	}

	// Fixing the file recovers and reports the change relative to the last
	// good snapshot.
	writeReloaderConfig(t, workDir, "debounce: 350\npatterns:\n  - .php\n")
	rc, err := reload()
	if err != nil {
		t.Fatalf("reload after fix: %v", err)
	}
	if !slices.Equal(rc.Changed, []string{"debounce"}) || rc.Debounce != 350 {
		t.Fatalf("recovery payload = %+v", rc)
	}
}

func TestNewConfigReloaderLegacyJSON(t *testing.T) {
	workDir := t.TempDir()
	legacyPath := filepath.Join(workDir, "watcher.config.json")
	if err := os.WriteFile(legacyPath, []byte(`{"debounce": 325, "routes": ["web/modules/custom"]}`), 0644); err != nil {
		t.Fatal(err)
	}
	initial := loadReloaderInitial(t, workDir)
	reload := newConfigReloader(workDir, true, initial)
	if rc, err := reload(); err != nil || len(rc.Changed) != 0 || len(rc.RestartRequired) != 0 {
		t.Fatalf("initial legacy poll = %+v, %v", rc, err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"debounce": 450, "routes": ["web/modules/custom"]}`), 0644); err != nil {
		t.Fatal(err)
	}
	rc, err := reload()
	if err != nil {
		t.Fatalf("legacy reload: %v", err)
	}
	if !slices.Equal(rc.Changed, []string{"debounce"}) || rc.Debounce != 450 {
		t.Fatalf("legacy reload payload = %+v", rc)
	}
	if len(rc.Patterns) == 0 || !strings.Contains(strings.Join(rc.Patterns, ","), ".php") {
		t.Errorf("expected default patterns to be loaded, got %v", rc.Patterns)
	}
}
