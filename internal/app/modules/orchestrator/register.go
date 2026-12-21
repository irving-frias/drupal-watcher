package orchestrator

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app"
	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
	appmodules "github.com/irving-frias/drupal-watcher/internal/app/modules"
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
		ConfigReloader:      newConfigReloader(string(workDir), dryRun, cfg),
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

// newConfigReloader returns a function that polls the config files by content
// signature and returns a ReloadedConfig payload only when the parsed config
// changed compared to the last successfully loaded snapshot. Unchanged
// signatures and configs with no runtime-relevant differences return an empty
// payload so callers can ignore the tick.
func newConfigReloader(workDir string, dryRun bool, initial *config.Config) func() (ReloadedConfig, error) {
	var mu sync.Mutex
	current := initial
	lastSig := ""

	return func() (ReloadedConfig, error) {
		mu.Lock()
		defer mu.Unlock()

		sig, sigErr := configSignature(workDir)
		if sigErr != nil {
			sig = "error:" + sigErr.Error()
		}
		if sig == lastSig {
			return ReloadedConfig{}, nil
		}
		lastSig = sig
		if sigErr != nil {
			return ReloadedConfig{}, sigErr
		}

		mgr := config.NewManager()
		next, err := mgr.LoadConfigFresh(workDir)
		if err != nil {
			return ReloadedConfig{}, err
		}
		appmodules.NormalizeRoutes(&next, workDir)
		dr := workDir
		if next.DrupalRoot != nil {
			if filepath.IsAbs(*next.DrupalRoot) {
				dr = *next.DrupalRoot
			} else {
				dr = filepath.Join(workDir, *next.DrupalRoot)
			}
		}
		if err := appmodules.ResolveSites(&next, dr, workDir); err != nil {
			return ReloadedConfig{}, err
		}

		changed, restartRequired := diffConfigFields(current, &next)
		if len(changed) == 0 && len(restartRequired) == 0 {
			current = &next
			return ReloadedConfig{}, nil
		}

		nextCfg := &next
		var exec core.CommandExecutor
		if dryRun {
			exec = adapters.NewDryRunExecutor()
		} else {
			exec = adapters.NewDrushExecutor(nextCfg)
		}
		rc := ReloadedConfig{
			Debounce:            next.Debounce,
			Patterns:            append([]string(nil), next.Patterns...),
			ExcludePatterns:     append([]string(nil), next.ExcludePatterns...),
			CommandsPerPattern:  maps.Clone(next.CommandsPerPattern),
			LintCheckers:        wrapWithCache(buildLintCheckers(nextCfg, workDir)),
			LintTimeout:         time.Duration(next.LintTimeoutMs) * time.Millisecond,
			Routes:              append([]string(nil), next.Routes...),
			ResolvedSites:       append([]core.SiteInfo(nil), next.GetResolvedSites()...),
			DrupalRoot:          dr,
			Executor:            exec,
			SiteExecutorFactory: siteExecutorFactory(nextCfg, dryRun),
			Changed:             changed,
			RestartRequired:     restartRequired,
		}
		if slices.Contains(changed, "skipLint") {
			skip := next.SkipLint
			rc.SkipLint = &skip
		}
		current = nextCfg
		return rc, nil
	}
}

func configSignature(workDir string) (string, error) {
	h := sha256.New()
	paths := []string{
		filepath.Join(workDir, "configs", "config.yaml"),
		filepath.Join(workDir, "watcher.config.json"),
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				_, _ = h.Write([]byte(p + ":missing\x00"))
				continue
			}
			return "", fmt.Errorf("read config %s: %w", p, err)
		}
		_, _ = h.Write([]byte(p + "\x00"))
		_, _ = h.Write(data)
		_, _ = h.Write([]byte{0})
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func diffConfigFields(oldCfg, newCfg *config.Config) (changed, restartRequired []string) {
	if oldCfg == nil {
		oldCfg = &config.Config{}
	}
	if newCfg == nil {
		newCfg = &config.Config{}
	}
	if !slices.Equal(oldCfg.Routes, newCfg.Routes) {
		changed = append(changed, "routes")
	}
	if !slices.Equal(oldCfg.Patterns, newCfg.Patterns) {
		changed = append(changed, "patterns")
	}
	if !slices.Equal(oldCfg.ExcludePatterns, newCfg.ExcludePatterns) {
		changed = append(changed, "excludePatterns")
	}
	if oldCfg.Debounce != newCfg.Debounce {
		changed = append(changed, "debounce")
	}
	if !maps.Equal(oldCfg.CommandsPerPattern, newCfg.CommandsPerPattern) {
		changed = append(changed, "commandsPerPattern")
	}
	if !maps.Equal(oldCfg.LintCommands, newCfg.LintCommands) {
		changed = append(changed, "lintCommands")
	}
	if oldCfg.LintTimeoutMs != newCfg.LintTimeoutMs {
		changed = append(changed, "lintTimeoutMs")
	}
	if oldCfg.PhpCsStandard != newCfg.PhpCsStandard {
		changed = append(changed, "phpCsStandard")
	}
	if oldCfg.SkipLint != newCfg.SkipLint {
		changed = append(changed, "skipLint")
	}
	if !equalStringPtr(oldCfg.DrushCmd, newCfg.DrushCmd) {
		changed = append(changed, "drushCmd")
	}
	if oldCfg.DrushCommand != newCfg.DrushCommand {
		changed = append(changed, "drushCommand")
	}
	if !slices.Equal(oldCfg.DrushArgs, newCfg.DrushArgs) {
		changed = append(changed, "drushArgs")
	}
	if !slices.Equal(oldCfg.PostClearCommands, newCfg.PostClearCommands) {
		changed = append(changed, "postClearCommands")
	}
	if oldCfg.Notify != newCfg.Notify {
		changed = append(changed, "notify")
	}
	if !equalStringPtr(oldCfg.DrupalRoot, newCfg.DrupalRoot) {
		changed = append(changed, "drupalRoot")
	}
	if !slices.Equal(oldCfg.Sites, newCfg.Sites) {
		changed = append(changed, "sites")
	}
	if !slices.Equal(oldCfg.GetResolvedSites(), newCfg.GetResolvedSites()) {
		changed = append(changed, "resolvedSites")
	}
	// showLogo is intentionally ignored: the TUI persists that toggle and it
	// never requires a live reload.
	if oldCfg.WatchMode != newCfg.WatchMode {
		restartRequired = append(restartRequired, "watchMode")
	}
	if oldCfg.PollInterval != newCfg.PollInterval {
		restartRequired = append(restartRequired, "pollInterval")
	}
	if oldCfg.EventBufferSize != newCfg.EventBufferSize {
		restartRequired = append(restartRequired, "eventBufferSize")
	}
	return changed, restartRequired
}

func equalStringPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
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
