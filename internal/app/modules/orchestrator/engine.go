package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
	"github.com/irving-frias/drupal-watcher/internal/metrics"
	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

type Engine struct {
	Watcher             core.Watcher
	Executor            core.CommandExecutor
	SiteExecutorFactory func(site core.SiteInfo) core.CommandExecutor
	Filters             []core.EventFilter
	LintCheckers        map[string]core.LintChecker
	LintTimeout         time.Duration
	SkipLint            bool
	EventBus            *eventbus.EventBus
	Logger              *slog.Logger
	Debounce            int
	LazyRebuildMs       int
	Patterns            []string
	ExcludePatterns     []string
	CommandsPerPattern  map[string]string
	ResolvedSites       []core.SiteInfo
	DrupalRoot          string
	Routes              []string

	// cfgMu guards the live configuration fields above that can be replaced
	// by ReloadConfig while the engine is running.
	cfgMu sync.RWMutex

	pending      atomic.Bool
	stopping     atomic.Bool
	lintDisabled atomic.Bool

	mu           sync.Mutex
	changedFiles map[string]struct{}
	lastFile     string
	timer        *time.Timer

	lazyMu      sync.Mutex
	lazyPending bool
	lazyTimer   *time.Timer
	lazyFiles   map[string]struct{}

	lintIndex *lintCheckerIndex

	configReloader       func() (ReloadedConfig, error)
	configReloadInterval time.Duration

	lastPubFile string
	lastPubTime time.Time
	dedupMu     sync.Mutex

	startTime time.Time
	cancel    context.CancelFunc
	runCtx    context.Context
	workMu    sync.Mutex

	stats struct {
		changes atomic.Int64
		clears  atomic.Int64
	}
}

func NewEngine(cfg EngineConfig) *Engine {
	lr := cfg.LazyRebuildMs
	if lr <= 0 {
		lr = 2000
	}
	lintTimeout := cfg.LintTimeout
	if lintTimeout <= 0 {
		lintTimeout = 30 * time.Second
	}
	reloadInterval := cfg.ConfigReloadInterval
	if reloadInterval <= 0 {
		reloadInterval = 500 * time.Millisecond
	}
	e := &Engine{
		Watcher:              cfg.Watcher,
		Executor:             cfg.Executor,
		SiteExecutorFactory:  cfg.SiteExecutorFactory,
		Filters:              cfg.Filters,
		LintCheckers:         cfg.LintCheckers,
		LintTimeout:          lintTimeout,
		SkipLint:             cfg.SkipLint,
		EventBus:             cfg.EventBus,
		Logger:               cfg.Logger,
		Debounce:             cfg.Debounce,
		LazyRebuildMs:        lr,
		Patterns:             cfg.Patterns,
		ExcludePatterns:      cfg.ExcludePatterns,
		CommandsPerPattern:   cfg.CommandsPerPattern,
		ResolvedSites:        cfg.ResolvedSites,
		DrupalRoot:           cfg.DrupalRoot,
		Routes:               cfg.Routes,
		changedFiles:         make(map[string]struct{}),
		lazyFiles:            make(map[string]struct{}),
		runCtx:               context.Background(),
		startTime:            time.Now(),
		configReloader:       cfg.ConfigReloader,
		configReloadInterval: reloadInterval,
	}
	e.lintDisabled.Store(cfg.SkipLint)
	return e
}

func (e *Engine) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	e.mu.Lock()
	e.cancel = cancel
	e.runCtx = ctx
	e.stopping.Store(false)
	e.mu.Unlock()
	defer e.stopTimers()
	events, errs := e.Watcher.Start(ctx)

	var configTicker *time.Ticker
	var configTicks <-chan time.Time
	if e.configReloader != nil {
		configTicker = time.NewTicker(e.configReloadInterval)
		defer configTicker.Stop()
		configTicks = configTicker.C
	}

	e.cfgMu.RLock()
	debounceMs := e.Debounce
	filterCount := len(e.Filters)
	e.cfgMu.RUnlock()
	e.Logger.Info("orchestrator started",
		"debounce_ms", debounceMs,
		"filters", filterCount,
	)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case <-configTicks:
			e.pollConfigReload()

		case err, ok := <-errs:
			if !ok {
				return nil
			}
			e.Logger.Error("watcher error", "error", err)
			metrics.RecordError()
			if e.EventBus != nil {
				e.EventBus.Publish(eventbus.TopicError, core.EngineEvent{
					Type:      core.EventError,
					Error:     err,
					Timestamp: time.Now(),
				})
			}

		case event, ok := <-events:
			if !ok {
				return nil
			}

			if !e.shouldProcess(event) {
				continue
			}

			e.mu.Lock()
			e.lastFile = event.Path
			e.changedFiles[event.Path] = struct{}{}
			dispFile := event.Path
			e.mu.Unlock()
			e.pending.Store(true)

			// Publish file.change immediately (dedup within 500ms for same file)
			e.dedupMu.Lock()
			dup := dispFile == e.lastPubFile && time.Since(e.lastPubTime) < 500*time.Millisecond
			if !dup {
				e.lastPubFile = dispFile
				e.lastPubTime = time.Now()
			}
			e.dedupMu.Unlock()

			if !dup && e.EventBus != nil {
				e.stats.changes.Add(1)
				metrics.RecordChange()
				e.EventBus.Publish(eventbus.TopicFileChange, core.EngineEvent{
					Type:      core.EventChange,
					File:      dispFile,
					Changes:   1,
					Timestamp: time.Now(),
				})
			}

			e.mu.Lock()
			if e.timer != nil {
				e.timer.Stop()
			}
			e.cfgMu.RLock()
			debounceMs := e.Debounce
			e.cfgMu.RUnlock()
			e.timer = time.AfterFunc(time.Duration(debounceMs)*time.Millisecond, func() {
				if !e.pending.Load() {
					return
				}
				e.pending.Store(false)
				e.processBatch()
			})
			e.mu.Unlock()
		}
	}
}

func (e *Engine) shouldProcess(event core.FileEvent) bool {
	e.cfgMu.RLock()
	filters := e.Filters
	e.cfgMu.RUnlock()
	for _, f := range filters {
		if !f.ShouldProcess(event) {
			return false
		}
	}
	return true
}

func (e *Engine) hasCRCommand(cmds []string) bool {
	for _, c := range cmds {
		if c == "cr" || c == "cache:rebuild" {
			return true
		}
	}
	return false
}

func (e *Engine) scheduleLazyRebuild(files map[string]struct{}, dispFile string) {
	if e.stopping.Load() {
		return
	}
	e.lazyMu.Lock()
	defer e.lazyMu.Unlock()
	if e.stopping.Load() {
		return
	}

	for f := range files {
		e.lazyFiles[f] = struct{}{}
	}

	if e.lazyTimer != nil {
		e.lazyTimer.Stop()
	}
	e.lazyPending = true
	e.lazyTimer = time.AfterFunc(time.Duration(e.LazyRebuildMs)*time.Millisecond, func() {
		e.lazyMu.Lock()
		if !e.lazyPending {
			e.lazyMu.Unlock()
			return
		}
		e.lazyPending = false
		files := e.lazyFiles
		e.lazyFiles = make(map[string]struct{})
		lastFile := dispFile
		e.lazyMu.Unlock()

		e.executeCacheClear(files, lastFile)
	})
}

func (e *Engine) processBatch() {
	if e.stopping.Load() {
		return
	}
	e.workMu.Lock()
	defer e.workMu.Unlock()

	e.mu.Lock()
	files := e.changedFiles
	e.changedFiles = make(map[string]struct{})
	dispFile := e.lastFile
	e.mu.Unlock()

	if len(files) == 0 {
		return
	}

	changes := int64(len(files))

	if e.LintEnabled() {
		if fail := e.lintFiles(files); fail != nil {
			e.mu.Lock()
			for file := range files {
				e.changedFiles[file] = struct{}{}
			}
			e.mu.Unlock()
			e.pending.Store(true)
			e.Logger.Warn("lint failed", "file", fail.File, "error", fail.Error)
			if e.EventBus != nil {
				e.EventBus.Publish(eventbus.TopicError, core.EngineEvent{
					Type:      core.EventError,
					File:      fail.File,
					Error:     fmt.Errorf("Lint: %s", fail.Error),
					Timestamp: time.Now(),
				})
			}
			return
		}
	}

	e.mu.Lock()
	cmds := e.resolveCommands(files)
	cmdStr := strings.Join(cmds, " + ")
	hasCR := e.hasCRCommand(cmds)
	e.mu.Unlock()

	e.Logger.Info("change detected",
		"file", dispFile,
		"changes", changes,
		"commands", cmdStr,
	)

	if hasCR && e.LazyRebuildMs > 0 {
		e.scheduleLazyRebuild(files, dispFile)
		return
	}

	e.executeCacheClearLocked(files, dispFile)
}

func (e *Engine) executeCacheClear(files map[string]struct{}, dispFile string) {
	if e.stopping.Load() {
		return
	}
	e.workMu.Lock()
	defer e.workMu.Unlock()
	e.executeCacheClearLocked(files, dispFile)
}

func (e *Engine) executeCacheClearLocked(files map[string]struct{}, dispFile string) {
	e.mu.Lock()
	ctx := e.runCtx
	e.cfgMu.RLock()
	exec := e.Executor
	siteFactory := e.SiteExecutorFactory
	drupalRoot := e.DrupalRoot
	commandsPerPattern := e.CommandsPerPattern
	resolvedSites := e.ResolvedSites
	e.cfgMu.RUnlock()
	cmds := resolveCommandsWith(files, commandsPerPattern)
	cmdStr := strings.Join(cmds, " + ")
	e.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil || e.stopping.Load() {
		return
	}

	if len(cmds) == 0 {
		return
	}

	changes := int64(len(files))
	affected := affectedSitesFor(files, resolvedSites)

	if len(affected) == 0 {
		result := exec.Execute(ctx, cmds, drupalRoot)
		e.stats.clears.Add(1)
		metrics.RecordClear("")
		e.runPostProcessors(ctx, core.FileEvent{Path: dispFile}, result)
		e.publishDrushResult(result, cmdStr, int(changes), dispFile, "")
	} else {
		e.executeMultiSite(ctx, affected, cmds, cmdStr, int(changes), dispFile, exec, siteFactory, drupalRoot)
	}
}

func (e *Engine) resolveCommands(files map[string]struct{}) []string {
	e.cfgMu.RLock()
	commandsPerPattern := e.CommandsPerPattern
	e.cfgMu.RUnlock()
	return resolveCommandsWith(files, commandsPerPattern)
}

func resolveCommandsWith(files map[string]struct{}, commandsPerPattern map[string]string) []string {
	seen := make(map[string]struct{})
	var cmds []string
	for f := range files {
		args := resolveCommand(f, commandsPerPattern)
		cmdStr := strings.Join(args, " ")
		if _, ok := seen[cmdStr]; !ok {
			seen[cmdStr] = struct{}{}
			cmds = append(cmds, cmdStr)
		}
	}
	return cmds
}

func (e *Engine) executeMultiSite(ctx context.Context, sites []core.SiteInfo, cmds []string, cmdStr string, changes int, dispFile string, fallbackExec core.CommandExecutor, factory func(core.SiteInfo) core.CommandExecutor, drupalRoot string) {
	concurrency := 3
	type siteJob struct {
		site core.SiteInfo
	}
	jobs := make(chan siteJob, len(sites))
	results := make(chan struct{}, len(sites))

	for w := 0; w < concurrency; w++ {
		go func() {
			for j := range jobs {
				s := j.site
				exec := fallbackExec
				if factory != nil {
					exec = factory(s)
				}
				result := exec.Execute(ctx, cmds, drupalRoot)
				e.stats.clears.Add(1)
				metrics.RecordClear(s.Name)
				e.runPostProcessors(ctx, core.FileEvent{Path: dispFile}, result)
				e.publishDrushResult(result, cmdStr, changes, dispFile, s.Name)
				results <- struct{}{}
			}
		}()
	}

	for _, site := range sites {
		jobs <- siteJob{site: site}
	}
	close(jobs)

	for i := 0; i < len(sites); i++ {
		<-results
	}
}

func (e *Engine) isWatchedFile(path string) bool {
	e.cfgMu.RLock()
	routes := e.Routes
	e.cfgMu.RUnlock()
	for _, route := range routes {
		if !strings.HasPrefix(path, route) {
			continue
		}
		if len(path) == len(route) || path[len(route)] == filepath.Separator {
			return true
		}
	}
	return false
}

func (e *Engine) lintFiles(files map[string]struct{}) *core.LintResult {
	const maxConcurrentLint = 4

	e.mu.Lock()
	ctx := e.runCtx
	e.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	e.cfgMu.RLock()
	lintTimeout := e.LintTimeout
	e.cfgMu.RUnlock()

	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		fail *core.LintResult
	)
	sem := make(chan struct{}, maxConcurrentLint)
	for f := range files {
		if !e.isWatchedFile(f) {
			continue
		}
		checker, ok := e.lintCheckerForFile(f)
		if !ok {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return &core.LintResult{File: f, Error: ctx.Err().Error()}
		}
		wg.Add(1)
		go func(path string, chk core.LintChecker) {
			defer wg.Done()
			defer func() { <-sem }()
			lintCtx := ctx
			var cancelTimeout context.CancelFunc
			if lintTimeout > 0 {
				lintCtx, cancelTimeout = context.WithTimeout(ctx, lintTimeout)
				defer cancelTimeout()
			}
			result := core.LintWithContext(lintCtx, chk, path)
			if result == nil && ctx.Err() == nil && errors.Is(lintCtx.Err(), context.DeadlineExceeded) {
				result = &core.LintResult{File: path, Error: "lint timeout"}
			}
			if result != nil {
				if ctx.Err() == nil && errors.Is(lintCtx.Err(), context.DeadlineExceeded) {
					result = &core.LintResult{
						File:  result.File,
						Error: fmt.Sprintf("lint timeout after %s: %s", lintTimeout, result.Error),
					}
				}
				mu.Lock()
				if fail == nil {
					fail = result
					cancel()
				}
				mu.Unlock()
			}
		}(f, checker)
	}
	wg.Wait()
	return fail
}

// lintCheckerIndex precomputes suffix categories for a fixed checker map so
// repeated per-file lookups do not need to scan every configured suffix.
type lintCheckerIndex struct {
	checkers  map[string]core.LintChecker
	compounds map[string][]string
	other     []string
}

func newLintCheckerIndex(checkers map[string]core.LintChecker) *lintCheckerIndex {
	idx := &lintCheckerIndex{
		checkers:  checkers,
		compounds: make(map[string][]string),
	}
	if len(checkers) == 0 {
		return idx
	}
	for key := range checkers {
		if key == "" {
			continue
		}
		ext := filepath.Ext(key)
		switch {
		case ext != "" && ext != key:
			// Suffix such as ".html.twig" or "foo.php", indexed by the final
			// extension of the file it can match.
			idx.compounds[ext] = append(idx.compounds[ext], key)
		case ext == key && strings.HasPrefix(key, "."):
			// Simple extension such as ".php": resolved by direct map lookup.
		default:
			idx.other = append(idx.other, key)
		}
	}
	for ext, keys := range idx.compounds {
		sortKeysByLengthDesc(keys)
		idx.compounds[ext] = keys
	}
	sortKeysByLengthDesc(idx.other)
	return idx
}

func sortKeysByLengthDesc(keys []string) {
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
}

func (idx *lintCheckerIndex) checkerForFile(path string) (core.LintChecker, bool) {
	if len(idx.checkers) == 0 {
		return nil, false
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)

	for _, key := range idx.compounds[ext] {
		if strings.HasSuffix(base, key) {
			return idx.checkers[key], true
		}
	}
	// A dotted extension is always longer than any matching non-dotted suffix
	// key, so resolve it before consulting the slower fallback list.
	if ext != "" {
		if checker, ok := idx.checkers[ext]; ok {
			return checker, true
		}
	}
	for _, key := range idx.other {
		if strings.HasSuffix(base, key) {
			return idx.checkers[key], true
		}
	}
	if ext == "" {
		checker, ok := idx.checkers[""]
		return checker, ok
	}
	if ext == ".info" {
		checker, ok := idx.checkers[".yml"]
		return checker, ok
	}
	return nil, false
}

func (e *Engine) lintCheckerForFile(path string) (core.LintChecker, bool) {
	e.cfgMu.RLock()
	checkers := e.LintCheckers
	idx := e.lintIndex
	e.cfgMu.RUnlock()
	if len(checkers) == 0 {
		return nil, false
	}
	if idx == nil {
		e.cfgMu.Lock()
		if len(e.LintCheckers) == 0 {
			e.cfgMu.Unlock()
			return nil, false
		}
		if e.lintIndex == nil {
			e.lintIndex = newLintCheckerIndex(e.LintCheckers)
		}
		idx = e.lintIndex
		e.cfgMu.Unlock()
	}
	return idx.checkerForFile(path)
}

// lintCheckerForFile returns the most specific configured linter for a file.
// Compound suffixes such as ".html.twig" or ".info.yml" take precedence over
// shorter extensions, matching commandsPerPattern behavior.
func lintCheckerForFile(path string, checkers map[string]core.LintChecker) (core.LintChecker, bool) {
	if len(checkers) == 0 {
		return nil, false
	}
	base := filepath.Base(path)
	bestKey := ""
	for key := range checkers {
		if key == "" {
			continue
		}
		if strings.HasSuffix(base, key) && len(key) > len(bestKey) {
			bestKey = key
		}
	}
	if bestKey != "" {
		return checkers[bestKey], true
	}
	ext := filepath.Ext(path)
	if ext == ".info" {
		ext = ".yml"
	}
	checker, ok := checkers[ext]
	return checker, ok
}

func (e *Engine) affectedSites(files map[string]struct{}) []core.SiteInfo {
	e.cfgMu.RLock()
	sites := e.ResolvedSites
	e.cfgMu.RUnlock()
	return affectedSitesFor(files, sites)
}

func affectedSitesFor(files map[string]struct{}, sites []core.SiteInfo) []core.SiteInfo {
	if len(sites) == 0 {
		return nil
	}

	type marker struct {
		name string
		path string
	}
	markers := make([]marker, len(sites))
	for i, s := range sites {
		markers[i] = marker{name: s.Name, path: string(filepath.Separator) + "sites" + string(filepath.Separator) + s.Name + string(filepath.Separator)}
	}

	sharedFile := false
	siteSet := make(map[string]bool)

	for f := range files {
		found := false
		for _, m := range markers {
			if strings.Contains(f, m.path) {
				siteSet[m.name] = true
				found = true
				break
			}
		}
		if !found {
			sharedFile = true
		}
	}

	if sharedFile || len(siteSet) > 1 {
		return sites
	}

	for name := range siteSet {
		for _, s := range sites {
			if s.Name == name {
				return []core.SiteInfo{s}
			}
		}
	}

	return sites
}

func (e *Engine) runPostProcessors(ctx context.Context, event core.FileEvent, result core.ExecutionResult) {
	if result.ExitCode == 0 {
		return
	}
	e.Logger.Error("cache clear failed",
		"exit_code", result.ExitCode,
		"stderr", result.Stderr,
	)
}

func (e *Engine) publishDrushResult(result core.ExecutionResult, cmdStr string, changes int, dispFile, siteName string) {
	if e.EventBus == nil {
		return
	}
	e.EventBus.Publish(eventbus.TopicCacheClear, core.EngineEvent{
		Type:      core.EventCacheClear,
		File:      dispFile,
		Changes:   changes,
		Commands:  cmdStr,
		ExitCode:  result.ExitCode,
		Duration:  result.Duration,
		Stderr:    strings.TrimSpace(result.Stderr),
		SiteName:  siteName,
		DryRun:    result.DryRun,
		Timestamp: time.Now(),
	})
}

func (e *Engine) Stats() (changes, clears int64) {
	return e.stats.changes.Load(), e.stats.clears.Load()
}

func (e *Engine) StartTime() time.Time {
	return e.startTime
}

func resolveCommand(file string, commandsPerPattern map[string]string) []string {
	if commandsPerPattern == nil {
		return []string{"cr"}
	}
	bestLen := -1
	bestCommand := ""
	for pattern, command := range commandsPerPattern {
		if len(pattern) > bestLen && strings.HasSuffix(file, pattern) {
			bestLen = len(pattern)
			bestCommand = command
		}
	}
	if bestLen < 0 {
		return []string{"cr"}
	}
	return strings.Fields(bestCommand)
}

// Shutdown cancels the engine's context, stopping all goroutines.
// Implements do.Shutdowner for graceful DI lifecycle management.
func (e *Engine) Shutdown() error {
	e.stopping.Store(true)
	e.mu.Lock()
	cancel := e.cancel
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	e.stopTimers()
	e.workMu.Lock()
	defer e.workMu.Unlock()
	return nil
}

// stopTimers cancels pending debounce and lazy rebuild work. It is called when
// Run exits and from Shutdown so callbacks cannot fire after lifecycle end.
func (e *Engine) stopTimers() {
	e.mu.Lock()
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	e.pending.Store(false)
	e.mu.Unlock()

	e.lazyMu.Lock()
	if e.lazyTimer != nil {
		e.lazyTimer.Stop()
		e.lazyTimer = nil
	}
	e.lazyPending = false
	e.lazyMu.Unlock()
}

func (e *Engine) String() string {
	e.cfgMu.RLock()
	debounce := e.Debounce
	filterCount := len(e.Filters)
	e.cfgMu.RUnlock()
	return fmt.Sprintf("Engine{debounce=%dms, filters=%d}",
		debounce, filterCount)
}

func DefaultDebounce() int {
	return 800
}

// LintAvailable reports whether any lint checker is configured for this engine.
func (e *Engine) LintAvailable() bool {
	e.cfgMu.RLock()
	n := len(e.LintCheckers)
	e.cfgMu.RUnlock()
	return n > 0
}

// LintEnabled reports whether linting currently runs before cache clears.
func (e *Engine) LintEnabled() bool {
	return e.LintAvailable() && !e.lintDisabled.Load()
}

// SetLintEnabled toggles linting for this session without modifying config.
func (e *Engine) SetLintEnabled(enabled bool) {
	e.lintDisabled.Store(!enabled)
}

// ReloadedConfig is the live configuration snapshot applied by ReloadConfig.
// Changed and RestartRequired describe which config fields triggered the
// reload; RestartRequired fields are reported but not applied.
type ReloadedConfig struct {
	Debounce            int
	Patterns            []string
	ExcludePatterns     []string
	CommandsPerPattern  map[string]string
	LintCheckers        map[string]core.LintChecker
	LintTimeout         time.Duration
	SkipLint            *bool
	Routes              []string
	ResolvedSites       []core.SiteInfo
	DrupalRoot          string
	Executor            core.CommandExecutor
	SiteExecutorFactory func(site core.SiteInfo) core.CommandExecutor
	Changed             []string
	RestartRequired     []string
}

// ReloadConfig replaces the engine's live configuration and updates the
// underlying watcher routes. It publishes a config.reload event on success.
func (e *Engine) ReloadConfig(cfg ReloadedConfig) error {
	if e.stopping.Load() {
		return nil
	}

	e.cfgMu.Lock()
	oldRoutes := append([]string(nil), e.Routes...)
	if cfg.Debounce > 0 {
		e.Debounce = cfg.Debounce
	}
	e.Patterns = cfg.Patterns
	e.ExcludePatterns = cfg.ExcludePatterns
	e.Filters = []core.EventFilter{
		adapters.NewPatternFilter(cfg.Patterns),
		adapters.NewExcludeFilter(cfg.ExcludePatterns),
		adapters.NewDotfileFilter(),
	}
	e.CommandsPerPattern = cfg.CommandsPerPattern
	e.LintCheckers = cfg.LintCheckers
	e.lintIndex = nil
	if cfg.LintTimeout > 0 {
		e.LintTimeout = cfg.LintTimeout
	}
	if cfg.SkipLint != nil {
		e.SkipLint = *cfg.SkipLint
		e.lintDisabled.Store(*cfg.SkipLint)
	}
	e.Routes = append([]string(nil), cfg.Routes...)
	e.ResolvedSites = append([]core.SiteInfo(nil), cfg.ResolvedSites...)
	e.DrupalRoot = cfg.DrupalRoot
	if cfg.Executor != nil {
		e.Executor = cfg.Executor
	}
	if cfg.SiteExecutorFactory != nil {
		e.SiteExecutorFactory = cfg.SiteExecutorFactory
	}
	newRoutes := append([]string(nil), cfg.Routes...)
	e.cfgMu.Unlock()

	if e.Watcher != nil {
		added, removed := diffRouteSets(oldRoutes, newRoutes)
		var watcherErr error
		for _, route := range removed {
			if err := e.Watcher.Remove(route); err != nil {
				watcherErr = errors.Join(watcherErr, err)
			}
		}
		for _, route := range added {
			if err := e.Watcher.Add(route); err != nil {
				watcherErr = errors.Join(watcherErr, err)
			}
		}
		if watcherErr != nil {
			return watcherErr
		}
	}

	if e.EventBus != nil {
		e.EventBus.Publish(eventbus.TopicConfig, core.EngineEvent{
			Type:      core.EventConfigReload,
			Message:   configReloadMessage(cfg.Changed, cfg.RestartRequired),
			Timestamp: time.Now(),
		})
	}
	return nil
}

func diffRouteSets(oldRoutes, newRoutes []string) (added, removed []string) {
	oldSet := make(map[string]struct{}, len(oldRoutes))
	for _, r := range oldRoutes {
		oldSet[r] = struct{}{}
	}
	newSet := make(map[string]struct{}, len(newRoutes))
	for _, r := range newRoutes {
		newSet[r] = struct{}{}
		if _, ok := oldSet[r]; !ok {
			added = append(added, r)
		}
	}
	for _, r := range oldRoutes {
		if _, ok := newSet[r]; !ok {
			removed = append(removed, r)
		}
	}
	return added, removed
}

func configReloadMessage(changed, restartRequired []string) string {
	msg := "config reloaded"
	if len(changed) > 0 {
		msg += ": " + strings.Join(changed, ", ")
	}
	if len(restartRequired) > 0 {
		msg += " (restart required: " + strings.Join(restartRequired, ", ") + ")"
	}
	return msg
}

func (e *Engine) pollConfigReload() {
	if e.stopping.Load() || e.configReloader == nil {
		return
	}
	rc, err := e.configReloader()
	if err != nil {
		e.publishConfigReloadError(err)
		return
	}
	if len(rc.Changed) == 0 && len(rc.RestartRequired) == 0 {
		return
	}
	if err := e.ReloadConfig(rc); err != nil {
		e.publishConfigReloadError(err)
	}
}

func (e *Engine) publishConfigReloadError(err error) {
	if e.Logger != nil {
		e.Logger.Error("config reload failed", "error", err)
	}
	if e.EventBus != nil {
		e.EventBus.Publish(eventbus.TopicConfig, core.EngineEvent{
			Type:      core.EventConfigReload,
			File:      "configs/config.yaml",
			Error:     err,
			Timestamp: time.Now(),
		})
	}
}

type EngineConfig struct {
	Watcher              core.Watcher
	Executor             core.CommandExecutor
	SiteExecutorFactory  func(site core.SiteInfo) core.CommandExecutor
	Filters              []core.EventFilter
	LintCheckers         map[string]core.LintChecker
	LintTimeout          time.Duration
	SkipLint             bool
	EventBus             *eventbus.EventBus
	Logger               *slog.Logger
	Debounce             int
	LazyRebuildMs        int
	Patterns             []string
	ExcludePatterns      []string
	CommandsPerPattern   map[string]string
	ResolvedSites        []core.SiteInfo
	DrupalRoot           string
	Routes               []string
	ConfigReloader       func() (ReloadedConfig, error)
	ConfigReloadInterval time.Duration
}
