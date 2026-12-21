package modules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
	"github.com/samber/do/v2"
)

func writeModuleFixture(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func newMultiSiteFixture(t *testing.T) (string, string) {
	t.Helper()
	project := t.TempDir()
	drupalRoot := filepath.Join(project, "web")
	writeModuleFixture(t, filepath.Join(drupalRoot, "sites", "site1", "settings.php"), "<?php")
	writeModuleFixture(t, filepath.Join(drupalRoot, "sites", "site2", "settings.php"), "<?php")
	if err := os.MkdirAll(filepath.Join(drupalRoot, "sites", "site1", "modules", "custom"), 0755); err != nil {
		t.Fatal(err)
	}
	writeModuleFixture(t, filepath.Join(project, "drush", "sites.yml"),
		"site1:\n  uri: 'https://site1.local'\nsite2:\n  uri: 'https://site2.local'\n")
	return project, drupalRoot
}

func siteNames(sites []core.SiteInfo) map[string]string {
	out := make(map[string]string, len(sites))
	for _, s := range sites {
		out[s.Name] = s.URI
	}
	return out
}

func TestResolveSitesSingleSiteNoop(t *testing.T) {
	project := t.TempDir()
	cfg := &config.Config{Routes: []string{"web/modules/custom"}}
	if err := resolveSites(cfg, filepath.Join(project, "web"), project); err != nil {
		t.Fatalf("resolveSites() = %v, want nil", err)
	}
	if len(cfg.GetResolvedSites()) != 0 {
		t.Fatalf("expected no resolved sites, got %+v", cfg.GetResolvedSites())
	}
}

func TestResolveSitesRequiresAliases(t *testing.T) {
	project := t.TempDir()
	drupalRoot := filepath.Join(project, "web")
	writeModuleFixture(t, filepath.Join(drupalRoot, "sites", "site1", "settings.php"), "<?php")

	cfg := &config.Config{}
	err := resolveSites(cfg, drupalRoot, project)
	if err == nil || !strings.Contains(err.Error(), "site aliases") {
		t.Fatalf("expected missing aliases error, got %v", err)
	}
}

func TestResolveSitesLoadsAliasesAndSiteRoutes(t *testing.T) {
	project, drupalRoot := newMultiSiteFixture(t)
	cfg := &config.Config{}

	if err := resolveSites(cfg, drupalRoot, project); err != nil {
		t.Fatalf("resolveSites() = %v", err)
	}
	sites := siteNames(cfg.GetResolvedSites())
	if len(sites) != 2 || sites["site1"] != "https://site1.local" || sites["site2"] != "https://site2.local" {
		t.Fatalf("unexpected resolved sites: %+v", sites)
	}
	wantRoute := filepath.Join(drupalRoot, "sites", "site1", "modules")
	foundRoute := false
	for _, r := range cfg.Routes {
		if r == wantRoute {
			foundRoute = true
		}
	}
	if !foundRoute {
		t.Fatalf("expected site-specific route %q in %v", wantRoute, cfg.Routes)
	}
}

func TestResolveSitesFiltersConfiguredSites(t *testing.T) {
	project, drupalRoot := newMultiSiteFixture(t)
	cfg := &config.Config{Sites: []string{"site2"}}

	if err := resolveSites(cfg, drupalRoot, project); err != nil {
		t.Fatalf("resolveSites() = %v", err)
	}
	sites := siteNames(cfg.GetResolvedSites())
	if len(sites) != 1 || sites["site2"] == "" {
		t.Fatalf("expected only site2, got %+v", sites)
	}
}

func TestResolveSitesRejectsUnknownConfiguredSite(t *testing.T) {
	project, drupalRoot := newMultiSiteFixture(t)
	cfg := &config.Config{Sites: []string{"site1", "missing"}}

	err := resolveSites(cfg, drupalRoot, project)
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected unknown site alias error mentioning missing, got %v", err)
	}
}

func TestResolveSitesSortsSitesAndRoutes(t *testing.T) {
	project, drupalRoot := newMultiSiteFixture(t)
	cfg := &config.Config{}

	if err := resolveSites(cfg, drupalRoot, project); err != nil {
		t.Fatalf("resolveSites() = %v", err)
	}
	sites := cfg.GetResolvedSites()
	if len(sites) != 2 || sites[0].Name != "site1" || sites[1].Name != "site2" {
		t.Fatalf("expected sites sorted by name, got %+v", sites)
	}
	siteRoute := filepath.Join(drupalRoot, "sites", "site1", "modules")
	if len(cfg.Routes) == 0 || cfg.Routes[0] != siteRoute {
		t.Fatalf("expected deterministic site route order starting with %q, got %v", siteRoute, cfg.Routes)
	}
}

func TestRegisterExecutorHonorsDryRun(t *testing.T) {
	t.Run("dry run", func(t *testing.T) {
		i := do.New()
		do.ProvideValue(i, &config.Config{})
		if err := RegisterDryRun(true)(i); err != nil {
			t.Fatal(err)
		}
		if err := RegisterExecutor(i); err != nil {
			t.Fatal(err)
		}
		exec := do.MustInvoke[core.CommandExecutor](i)
		if _, ok := exec.(*adapters.DryRunExecutor); !ok {
			t.Fatalf("expected *adapters.DryRunExecutor, got %T", exec)
		}
	})

	t.Run("normal", func(t *testing.T) {
		i := do.New()
		do.ProvideValue(i, &config.Config{})
		if err := RegisterDryRun(false)(i); err != nil {
			t.Fatal(err)
		}
		if err := RegisterExecutor(i); err != nil {
			t.Fatal(err)
		}
		exec := do.MustInvoke[core.CommandExecutor](i)
		if _, ok := exec.(*adapters.DrushExecutor); !ok {
			t.Fatalf("expected *adapters.DrushExecutor, got %T", exec)
		}
	})
}
