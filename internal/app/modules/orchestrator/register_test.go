package orchestrator

import (
	"testing"
	"time"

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
