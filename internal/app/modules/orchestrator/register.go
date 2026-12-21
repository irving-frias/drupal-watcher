package orchestrator

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app"
	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/internal/metrics"
	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
	"github.com/pterm/pterm"
	"github.com/samber/do/v2"
)

// Register provides *Engine to the injector.
// Engine implements Shutdowner for graceful stop.
func Register(i do.Injector) error {
	cfg := do.MustInvoke[*config.Config](i)
	watcher := do.MustInvoke[core.Watcher](i)
	exec := do.MustInvoke[core.CommandExecutor](i)
	bus := do.MustInvoke[*eventbus.EventBus](i)
	dr := do.MustInvoke[app.DrupalRoot](i)
	workDir := do.MustInvoke[app.WorkDir](i)
	dryRun := false
	if v, err := do.Invoke[app.DryRun](i); err == nil {
		dryRun = bool(v)
	}

	filters := []core.EventFilter{
		adapters.NewPatternFilter(cfg.Patterns),
		adapters.NewExcludeFilter(cfg.ExcludePatterns),
		adapters.NewDotfileFilter(),
	}

	lintCheckers := buildLintCheckers(cfg, string(workDir))
	lintCheckers = wrapWithCache(lintCheckers)

	engine := NewEngine(EngineConfig{
		Watcher:             watcher,
		Executor:            exec,
		SiteExecutorFactory: siteExecutorFactory(cfg, dryRun),
		Filters:             filters,
		LintCheckers:        lintCheckers,
		LintTimeout:         time.Duration(cfg.GetLintTimeoutMs()) * time.Millisecond,
		SkipLint:            cfg.SkipLint,
		EventBus:            bus,
		Logger:              adapters.NewDiscardLogger(),
		Debounce:            cfg.Debounce,
		Patterns:            cfg.Patterns,
		ExcludePatterns:     cfg.ExcludePatterns,
		CommandsPerPattern:  cfg.CommandsPerPattern,
		ResolvedSites:       cfg.GetResolvedSites(),
		DrupalRoot:          string(dr),
		Routes:              cfg.Routes,
	})

	pterm.Info.Printfln("Routes: %s", pterm.Cyan(strings.Join(cfg.Routes, ", ")))
	pterm.Info.Printfln("Patterns: %s", pterm.Cyan(strings.Join(cfg.Patterns, ", ")))
	pterm.Success.Printfln("Modular watcher PID %d.", os.Getpid())

	do.ProvideValue(i, engine)
	return nil
}

func siteExecutorFactory(cfg *config.Config, dryRun bool) func(site core.SiteInfo) core.CommandExecutor {
	if dryRun {
		return func(core.SiteInfo) core.CommandExecutor {
			return adapters.NewDryRunExecutor()
		}
	}
	return func(site core.SiteInfo) core.CommandExecutor {
		return adapters.NewSiteAwareDrushExecutor(cfg, site.Name, site.URI)
	}
}

// Run starts the engine in a goroutine and blocks until ctx is done.
// Call this after all services are resolved.
func Run(i do.Injector, ctx context.Context) error {
	engine := do.MustInvoke[*Engine](i)
	metrics.Init()

	go func() {
		if err := engine.Run(ctx); err != nil && err != context.Canceled {
			pterm.Error.Printfln("Engine: %v", err)
		}
	}()
	<-ctx.Done()
	return ctx.Err()
}

func buildLintCheckers(cfg *config.Config, root string) map[string]core.LintChecker {
	exts := cfg.GetLintCommands()
	if exts == nil {
		return nil
	}

	m := make(map[string]core.LintChecker)
	disabled := make(map[string]bool)
	phpcsStd := cfg.GetPhpCsStandard()

	newPHPChecker := func() core.LintChecker {
		if phpcsStd != "" {
			return adapters.NewPhpCsLintCheckerAtRoot(phpcsStd, root)
		}
		return adapters.NewPhpLintChecker()
	}

	for ext, rawCmd := range exts {
		cmd := strings.TrimSpace(rawCmd)
		if cmd == "" {
			// An explicit empty command disables linting for this extension.
			disabled[ext] = true
			continue
		}
		switch {
		case cmd == "yaml":
			m[ext] = adapters.NewYamlLintChecker()
		case isBuiltinPHPLintCommand(cmd) && isPHPLikeExtension(ext):
			m[ext] = newPHPChecker()
		default:
			m[ext] = adapters.NewCommandLintChecker(cmd, root)
		}
	}

	// Always lint PHP-like Drupal extensions regardless of the user's pattern
	// list. Only files matching the watched patterns reach the lint stage.
	for _, ext := range []string{".php", ".module", ".inc", ".theme", ".install", ".profile", ".engine"} {
		if _, ok := m[ext]; ok || disabled[ext] {
			continue
		}
		m[ext] = newPHPChecker()
	}

	// Ensure YAML checkers exist for Drupal 8+ config files.
	for _, ext := range []string{".yml", ".yaml"} {
		if _, ok := m[ext]; ok || disabled[ext] {
			continue
		}
		m[ext] = adapters.NewYamlLintChecker()
	}

	return m
}

func isBuiltinPHPLintCommand(cmd string) bool {
	switch cmd {
	case "php -l", "php -l {file}":
		return true
	default:
		return false
	}
}

func isPHPLikeExtension(ext string) bool {
	switch ext {
	case ".php", ".module", ".inc", ".theme", ".install", ".profile", ".engine":
		return true
	default:
		return false
	}
}

func wrapWithCache(checkers map[string]core.LintChecker) map[string]core.LintChecker {
	wrapped := make(map[string]core.LintChecker, len(checkers))
	for ext, chk := range checkers {
		wrapped[ext] = adapters.NewCachingLintChecker(chk)
	}
	return wrapped
}
