package orchestrator

import (
	"testing"

	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func benchmarkCommands() map[string]string {
	return map[string]string{
		".html.twig":       "cc render",
		".twig":            "cc render",
		".theme":           "cc theme-registry",
		".module":          "cc plugin",
		".install":         "cc plugin",
		".profile":         "cc plugin",
		".engine":          "cc plugin",
		".inc":             "cc plugin",
		".php":             "cc plugin",
		".yml":             "cc plugin",
		".info.yml":        "cr",
		".services.yml":    "cr",
		".routing.yml":     "cr",
		".permissions.yml": "cr",
		".links.menu.yml":  "cr",
		".libraries.yml":   "cr",
		".breakpoints.yml": "cr",
		".recipe.yml":      "cr",
		".css":             "cc css-js",
		".js":              "cc css-js",
		".tpl.php":         "cc theme-registry",
	}
}

func BenchmarkResolveCommand(b *testing.B) {
	cmds := benchmarkCommands()
	files := []string{
		"web/modules/custom/foo/foo.php",
		"web/modules/custom/foo/foo.module",
		"web/themes/custom/bar/bar.info.yml",
		"web/modules/custom/foo/templates/foo.html.twig",
		"web/modules/custom/foo/foo.libraries.yml",
		"web/modules/custom/foo/foo.unknown",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = resolveCommand(files[i%len(files)], cmds)
	}
}

func BenchmarkLintCheckerForFile(b *testing.B) {
	checkers := map[string]core.LintChecker{
		".php":          &stubLintChecker{},
		".module":       &stubLintChecker{},
		".install":      &stubLintChecker{},
		".theme":        &stubLintChecker{},
		".inc":          &stubLintChecker{},
		".profile":      &stubLintChecker{},
		".engine":       &stubLintChecker{},
		".yml":          &stubLintChecker{},
		".html.twig":    &stubLintChecker{},
		".info.yml":     &stubLintChecker{},
		".services.yml": &stubLintChecker{},
		".routing.yml":  &stubLintChecker{},
	}
	files := []string{
		"web/modules/custom/foo/foo.php",
		"web/modules/custom/foo/foo.info.yml",
		"web/themes/custom/bar/templates/page.html.twig",
		"web/modules/custom/foo/foo.services.yml",
		"web/modules/custom/foo/foo.unknown",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = lintCheckerForFile(files[i%len(files)], checkers)
	}
}

func BenchmarkAffectedSites(b *testing.B) {
	e := &Engine{
		ResolvedSites: []core.SiteInfo{
			{Name: "default", URI: "http://default"},
			{Name: "admin", URI: "http://admin"},
			{Name: "api", URI: "http://api"},
		},
	}
	files := map[string]struct{}{
		"/drupal/sites/admin/modules/custom/a.module": {},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = e.affectedSites(files)
	}
}

func BenchmarkEngineLintCheckerForFile(b *testing.B) {
	checkers := map[string]core.LintChecker{
		".php":          &stubLintChecker{},
		".module":       &stubLintChecker{},
		".install":      &stubLintChecker{},
		".theme":        &stubLintChecker{},
		".inc":          &stubLintChecker{},
		".profile":      &stubLintChecker{},
		".engine":       &stubLintChecker{},
		".yml":          &stubLintChecker{},
		".html.twig":    &stubLintChecker{},
		".info.yml":     &stubLintChecker{},
		".services.yml": &stubLintChecker{},
		".routing.yml":  &stubLintChecker{},
	}
	e := NewEngine(EngineConfig{LintCheckers: checkers})
	files := []string{
		"web/modules/custom/foo/foo.php",
		"web/modules/custom/foo/foo.info.yml",
		"web/themes/custom/bar/templates/page.html.twig",
		"web/modules/custom/foo/foo.services.yml",
		"web/modules/custom/foo/foo.unknown",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = e.lintCheckerForFile(files[i%len(files)])
	}
}
