package orchestrator

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func TestDefaultDebounce(t *testing.T) {
	if d := DefaultDebounce(); d != 800 {
		t.Errorf("expected 800, got %d", d)
	}
}

func TestResolveCommand_MatchLongest(t *testing.T) {
	cmds := map[string]string{
		".html.twig": "cc render",
		".twig":      "cc render",
		".php":       "cc plugin",
	}
	result := resolveCommand("node.html.twig", cmds)
	got := strings.Join(result, " ")
	if got != "cc render" {
		t.Errorf("expected 'cc render', got %q", got)
	}
}

func TestResolveCommand_Fallback(t *testing.T) {
	result := resolveCommand("unknown.xyz", map[string]string{".php": "cc plugin"})
	got := strings.Join(result, " ")
	if got != "cr" {
		t.Errorf("expected 'cr' fallback, got %q", got)
	}
}

func TestResolveCommand_NilMap(t *testing.T) {
	result := resolveCommand("file.php", nil)
	got := strings.Join(result, " ")
	if got != "cr" {
		t.Errorf("expected 'cr', got %q", got)
	}
}

func TestResolveCommand_Exact(t *testing.T) {
	cmds := map[string]string{
		".php": "cc plugin",
		".inc": "cc theme-registry",
	}
	result := resolveCommand("custom.inc", cmds)
	got := strings.Join(result, " ")
	if got != "cc theme-registry" {
		t.Errorf("expected 'cc theme-registry', got %q", got)
	}
}

func TestShouldProcess(t *testing.T) {
	e := &Engine{
		Filters: []core.EventFilter{
			&mockFilter{allow: true},
		},
	}
	if !e.shouldProcess(core.FileEvent{Path: "test.php"}) {
		t.Error("expected event to be processed")
	}
}

func TestShouldProcess_Rejected(t *testing.T) {
	e := &Engine{
		Filters: []core.EventFilter{
			&mockFilter{allow: false},
		},
	}
	if e.shouldProcess(core.FileEvent{Path: "test.php"}) {
		t.Error("expected event to be rejected")
	}
}

func TestShouldProcess_RejectedByAny(t *testing.T) {
	e := &Engine{
		Filters: []core.EventFilter{
			&mockFilter{allow: true},
			&mockFilter{allow: false},
		},
	}
	if e.shouldProcess(core.FileEvent{Path: "test.php"}) {
		t.Error("expected event to be rejected by second filter")
	}
}

func TestAffectedSites_NoSites(t *testing.T) {
	e := &Engine{ResolvedSites: nil}
	result := e.affectedSites(map[string]struct{}{"test.php": {}})
	if result != nil {
		t.Errorf("expected nil, got %v", result)
	}
}

func TestAffectedSites_SpecificSite(t *testing.T) {
	e := &Engine{
		ResolvedSites: []core.SiteInfo{
			{Name: "default", URI: "http://default"},
			{Name: "admin", URI: "http://admin"},
		},
	}
	files := map[string]struct{}{
		"/drupal/sites/admin/modules/custom/foo.module": {},
	}
	result := e.affectedSites(files)
	if len(result) != 1 || result[0].Name != "admin" {
		t.Errorf("expected [admin], got %v", result)
	}
}

func TestAffectedSites_SharedFile(t *testing.T) {
	e := &Engine{
		ResolvedSites: []core.SiteInfo{
			{Name: "default", URI: "http://default"},
			{Name: "admin", URI: "http://admin"},
		},
	}
	files := map[string]struct{}{
		"/drupal/modules/custom/shared.module": {},
	}
	result := e.affectedSites(files)
	if len(result) != 2 {
		t.Errorf("expected 2 sites for shared file, got %d", len(result))
	}
}

func TestAffectedSites_MultiSiteTriggerAll(t *testing.T) {
	e := &Engine{
		ResolvedSites: []core.SiteInfo{
			{Name: "default", URI: "http://default"},
			{Name: "admin", URI: "http://admin"},
		},
	}
	files := map[string]struct{}{
		"/drupal/sites/admin/modules/custom/a.module":   {},
		"/drupal/sites/default/modules/custom/b.module": {},
	}
	result := e.affectedSites(files)
	if len(result) != 2 {
		t.Errorf("expected 2 sites for multi-site change, got %d", len(result))
	}
}

func TestIsWatchedFile(t *testing.T) {
	e := &Engine{
		Routes: []string{"docroot/modules/custom", "docroot/themes/custom"},
	}
	if !e.isWatchedFile("docroot/modules/custom/my_module/module.php") {
		t.Error("expected watched file to match")
	}
	if e.isWatchedFile("docroot/vendor/some_pkg/file.php") {
		t.Error("expected unwatched file to be rejected")
	}
}

func TestProcessBatch(t *testing.T) {
	mu := sync.Mutex{}
	calls := []string{}

	exec := &mockExecutor{
		fn: func(cmds []string) core.ExecutionResult {
			mu.Lock()
			calls = append(calls, strings.Join(cmds, " "))
			mu.Unlock()
			return core.ExecutionResult{ExitCode: 0}
		},
	}

	e := &Engine{
		Executor: exec,
		Debounce: 50,
		CommandsPerPattern: map[string]string{
			".php": "cc plugin",
		},
		LintCheckers: nil,
		EventBus:     eventbus.New(),
		Logger:       testLogger(),
		changedFiles: map[string]struct{}{"test.php": {}},
		lastFile:     "test.php",
	}

	e.processBatch()

	if len(calls) == 0 {
		t.Fatal("expected executor to be called")
	}
	if calls[0] != "cc plugin" {
		t.Errorf("expected 'cc plugin', got %q", calls[0])
	}
}

func TestProcessBatch_DeduplicatesCommands(t *testing.T) {
	mu := sync.Mutex{}
	calls := []string{}

	exec := &mockExecutor{
		fn: func(cmds []string) core.ExecutionResult {
			mu.Lock()
			calls = append(calls, strings.Join(cmds, " "))
			mu.Unlock()
			return core.ExecutionResult{ExitCode: 0}
		},
	}

	e := &Engine{
		Executor: exec,
		Debounce: 50,
		CommandsPerPattern: map[string]string{
			".php": "cc plugin",
			".inc": "cc plugin",
		},
		LintCheckers: nil,
		EventBus:     eventbus.New(),
		Logger:       testLogger(),
		changedFiles: map[string]struct{}{
			"test.php": {},
			"test.inc": {},
		},
		lastFile: "test.php",
	}

	e.processBatch()

	mu.Lock()
	defer mu.Unlock()

	if len(calls) != 1 {
		t.Errorf("expected 1 unique command, got %d: %v", len(calls), calls)
	}
}

func TestEngineRun_ContextCancellation(t *testing.T) {
	exec := &mockExecutor{
		fn: func(cmds []string) core.ExecutionResult {
			return core.ExecutionResult{ExitCode: 0}
		},
	}

	watcher := &mockWatcher{
		eventsCh: make(chan core.FileEvent),
		errsCh:   make(chan error),
	}

	e := &Engine{
		Watcher:  watcher,
		Executor: exec,
		Logger:   testLogger(),
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := e.Run(ctx)
	if err != context.Canceled {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestProcessBatch_LintFailureRetainsFiles(t *testing.T) {
	var calls atomic.Int32
	checker := &stubLintChecker{result: &core.LintResult{File: "test.php", Error: "syntax error"}}
	e := &Engine{
		Executor: executorFunc(func(context.Context, []string, string) core.ExecutionResult {
			calls.Add(1)
			return core.ExecutionResult{ExitCode: 0}
		}),
		Logger:             testLogger(),
		LintCheckers:       map[string]core.LintChecker{".php": checker},
		Routes:             []string{"test.php"},
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
		changedFiles:       map[string]struct{}{"test.php": {}},
		lastFile:           "test.php",
	}

	e.processBatch()
	if got := calls.Load(); got != 0 {
		t.Fatalf("expected lint failure to skip execution, got %d calls", got)
	}
	if _, ok := e.changedFiles["test.php"]; !ok {
		t.Fatal("expected failed file to remain queued")
	}
	if !e.pending.Load() {
		t.Fatal("expected a pending batch after lint failure")
	}

	checker.result = nil
	e.processBatch()
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected retained file to execute after lint passes, got %d calls", got)
	}
	if len(e.changedFiles) != 0 {
		t.Fatalf("expected successful batch to be removed, got %v", e.changedFiles)
	}
}

func TestLintFiles_LimitsConcurrency(t *testing.T) {
	checker := &concurrentLintChecker{}
	files := make(map[string]struct{})
	for i := 0; i < 12; i++ {
		files[fmt.Sprintf("docroot/modules/custom/file%d.php", i)] = struct{}{}
	}
	e := &Engine{
		LintCheckers: map[string]core.LintChecker{".php": checker},
		Routes:       []string{"docroot/modules/custom"},
	}

	if fail := e.lintFiles(files); fail != nil {
		t.Fatalf("expected lint to pass, got %+v", fail)
	}
	if got := checker.max.Load(); got > 4 {
		t.Errorf("expected at most 4 concurrent linters, got %d", got)
	} else if got < 2 {
		t.Errorf("expected concurrent linting, got maximum %d", got)
	}
}

func TestLintCheckerForFilePrefersLongestSuffix(t *testing.T) {
	php := &stubLintChecker{}
	twig := &stubLintChecker{}
	htmlTwig := &stubLintChecker{}
	yml := &stubLintChecker{}
	infoYml := &stubLintChecker{}
	checkers := map[string]core.LintChecker{
		".php":       php,
		".twig":      twig,
		".html.twig": htmlTwig,
		".yml":       yml,
		".info.yml":  infoYml,
	}

	cases := []struct {
		path string
		want core.LintChecker
	}{
		{"docroot/modules/custom/node.html.twig", htmlTwig},
		{"docroot/modules/custom/other.twig", twig},
		{"docroot/modules/custom/foo.php", php},
		{"docroot/modules/custom/foo.info.yml", infoYml},
		{"docroot/modules/custom/services.yml", yml},
	}
	for _, tc := range cases {
		got, ok := lintCheckerForFile(tc.path, checkers)
		if !ok {
			t.Errorf("expected checker for %s", tc.path)
			continue
		}
		if got != tc.want {
			t.Errorf("lintCheckerForFile(%s) returned wrong checker", tc.path)
		}
	}

	// Legacy Drupal 7 .info files keep mapping to the YAML checker.
	got, ok := lintCheckerForFile("docroot/modules/custom/foo.info", map[string]core.LintChecker{".yml": yml})
	if !ok || got != yml {
		t.Error("expected legacy .info to use .yml checker")
	}
}

func TestLintCheckerIndexMatchesLinearLookup(t *testing.T) {
	keys := []string{
		".php", "php", ".tpl.php", "foo.php", ".html.twig", ".twig",
		".info.yml", ".yml", "yml", ".info", "info", ".info.extra",
		".inc", "", "noext",
	}
	checkers := make(map[string]core.LintChecker, len(keys))
	for _, key := range keys {
		checkers[key] = &stubLintChecker{}
	}
	delete(checkers, ".info")
	checkers[".module"] = &stubLintChecker{}

	files := []string{
		"foo.php", "php", "foo.tpl.php", "foo.foo.php", "foo.inc", "foo.module",
		"foo.html.twig", "foo.twig", "foo.info.yml", "foo.x.info.yml", "foo.yml",
		"foo.info", ".info", "a.info", "foo.info.extra", "foo.unknown", "noext",
		"foo.svc", "a/b/c/foo.php", "dir.php/file",
	}
	idx := newLintCheckerIndex(checkers)
	for _, file := range files {
		want, wantOK := lintCheckerForFile(file, checkers)
		got, gotOK := idx.checkerForFile(file)
		if gotOK != wantOK || got != want {
			t.Errorf("checkerForFile(%q) = (%v, %v), want (%v, %v)", file, got, gotOK, want, wantOK)
		}
	}

	// Only .yml is configured: .info still falls back to the YAML checker.
	ymlOnly := newLintCheckerIndex(map[string]core.LintChecker{".yml": checkers[".yml"]})
	if got, ok := ymlOnly.checkerForFile("docroot/modules/custom/foo.info"); !ok || got != checkers[".yml"] {
		t.Errorf("expected .info fallback, got (%v, %v)", got, ok)
	}
}

func TestEngineLintCheckerForFileCachesIndex(t *testing.T) {
	php := &stubLintChecker{}
	e := NewEngine(EngineConfig{LintCheckers: map[string]core.LintChecker{".php": php}})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				got, ok := e.lintCheckerForFile("docroot/modules/custom/foo.php")
				if !ok || got != php {
					t.Errorf("lintCheckerForFile = (%v, %v), want php checker", got, ok)
					return
				}
				if _, ok := e.lintCheckerForFile("docroot/modules/custom/foo.unknown"); ok {
					t.Error("unexpected checker for unknown extension")
					return
				}
			}
		}()
	}
	wg.Wait()

	empty := NewEngine(EngineConfig{})
	if _, ok := empty.lintCheckerForFile("foo.php"); ok {
		t.Error("expected no checker for engine without lint checkers")
	}
}

func TestLintFilesTimeout(t *testing.T) {
	checker := &blockingLintChecker{}
	e := &Engine{
		LintCheckers: map[string]core.LintChecker{".php": checker},
		LintTimeout:  30 * time.Millisecond,
		Routes:       []string{"docroot/modules/custom"},
	}
	files := map[string]struct{}{"docroot/modules/custom/slow.php": {}}
	start := time.Now()
	fail := e.lintFiles(files)
	if fail == nil {
		t.Fatal("expected timeout failure")
	}
	if !strings.Contains(fail.Error, "lint timeout after 30ms") {
		t.Errorf("expected timeout error, got %q", fail.Error)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("lint timeout took too long: %s", elapsed)
	}
}

func TestEngineExecutionsDoNotOverlap(t *testing.T) {
	var calls, active, maxActive atomic.Int32
	started := make(chan int32, 2)
	release := make(chan struct{})
	exec := executorFunc(func(context.Context, []string, string) core.ExecutionResult {
		call := calls.Add(1)
		current := active.Add(1)
		for {
			previous := maxActive.Load()
			if current <= previous || maxActive.CompareAndSwap(previous, current) {
				break
			}
		}
		started <- call
		if call == 1 {
			<-release
		}
		active.Add(-1)
		return core.ExecutionResult{ExitCode: 0}
	})
	files := map[string]struct{}{"test.php": {}}
	e := &Engine{
		Executor:           exec,
		Logger:             testLogger(),
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
		changedFiles:       map[string]struct{}{"test.php": {}},
		lastFile:           "test.php",
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.processBatch()
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first execution did not start")
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		e.executeCacheClear(files, "test.php")
	}()
	select {
	case call := <-started:
		t.Errorf("execution %d overlapped the first execution", call)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	wg.Wait()

	if got := maxActive.Load(); got != 1 {
		t.Errorf("expected serialized executions, maximum was %d", got)
	}
	if got := calls.Load(); got != 2 {
		t.Errorf("expected 2 executions, got %d", got)
	}
}

func TestShutdownCancelsActiveExecution(t *testing.T) {
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		Executor: executorFunc(func(ctx context.Context, _ []string, _ string) core.ExecutionResult {
			close(started)
			<-ctx.Done()
			return core.ExecutionResult{ExitCode: -1, Stderr: ctx.Err().Error()}
		}),
		Logger:             testLogger(),
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
		runCtx:             ctx,
		cancel:             cancel,
	}

	executionDone := make(chan struct{})
	go func() {
		e.executeCacheClear(map[string]struct{}{"test.php": {}}, "test.php")
		close(executionDone)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("execution did not start")
	}

	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- e.Shutdown() }()
	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown did not cancel active execution")
	}
	<-executionDone
}

func TestEngineRunAndShutdown(t *testing.T) {
	started := make(chan struct{})
	watcher := &mockWatcher{
		eventsCh:  make(chan core.FileEvent),
		errsCh:    make(chan error),
		startedCh: started,
	}
	e := &Engine{Watcher: watcher, Logger: testLogger()}
	runDone := make(chan error, 1)
	go func() { runDone <- e.Run(context.Background()) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("watcher did not start")
	}
	if err := e.Shutdown(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-runDone:
		if err != context.Canceled {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("engine did not stop")
	}
}

type stubLintChecker struct {
	result *core.LintResult
}

func (c *stubLintChecker) Lint(string) *core.LintResult { return c.result }

type blockingLintChecker struct{}

func (c *blockingLintChecker) Lint(string) *core.LintResult { return nil }

func (c *blockingLintChecker) LintContext(ctx context.Context, file string) *core.LintResult {
	<-ctx.Done()
	return &core.LintResult{File: file, Error: ctx.Err().Error()}
}

type concurrentLintChecker struct {
	active atomic.Int32
	max    atomic.Int32
}

func (c *concurrentLintChecker) Lint(string) *core.LintResult { return nil }

func (c *concurrentLintChecker) LintContext(ctx context.Context, _ string) *core.LintResult {
	current := c.active.Add(1)
	defer c.active.Add(-1)
	for {
		previous := c.max.Load()
		if current <= previous || c.max.CompareAndSwap(previous, current) {
			break
		}
	}
	select {
	case <-time.After(25 * time.Millisecond):
		return nil
	case <-ctx.Done():
		return &core.LintResult{Error: ctx.Err().Error()}
	}
}

type executorFunc func(context.Context, []string, string) core.ExecutionResult

func (f executorFunc) Execute(ctx context.Context, cmds []string, dir string) core.ExecutionResult {
	return f(ctx, cmds, dir)
}

type mockFilter struct {
	allow bool
}

func (m *mockFilter) ShouldProcess(core.FileEvent) bool {
	return m.allow
}

type mockExecutor struct {
	fn func([]string) core.ExecutionResult
}

func (m *mockExecutor) Execute(_ context.Context, cmds []string, _ string) core.ExecutionResult {
	return m.fn(cmds)
}

type mockWatcher struct {
	eventsCh  chan core.FileEvent
	errsCh    chan error
	started   bool
	startedCh chan struct{}
}

func (m *mockWatcher) Start(_ context.Context) (<-chan core.FileEvent, <-chan error) {
	m.started = true
	if m.startedCh != nil {
		close(m.startedCh)
	}
	return m.eventsCh, m.errsCh
}

func (m *mockWatcher) Add(path string) error    { return nil }
func (m *mockWatcher) Remove(path string) error { return nil }
func (m *mockWatcher) Close() error {
	close(m.eventsCh)
	close(m.errsCh)
	return nil
}

func TestStats(t *testing.T) {
	e := &Engine{}
	e.stats.changes.Store(5)
	e.stats.clears.Store(3)

	changes, clears := e.Stats()
	if changes != 5 {
		t.Errorf("expected 5 changes, got %d", changes)
	}
	if clears != 3 {
		t.Errorf("expected 3 clears, got %d", clears)
	}
}

func TestString(t *testing.T) {
	e := &Engine{Debounce: 500}
	s := e.String()
	if !strings.Contains(s, "500") {
		t.Errorf("expected engine string to contain debounce, got %q", s)
	}
}

func TestStartTime(t *testing.T) {
	before := time.Now()
	e := NewEngine(EngineConfig{
		Logger:   nil,
		Debounce: 150,
	})
	after := time.Now()
	st := e.StartTime()
	if st.Before(before) || st.After(after) {
		t.Error("start time should be between before and after")
	}
}

func TestLintToggle(t *testing.T) {
	var calls atomic.Int32
	checker := &stubLintChecker{result: &core.LintResult{File: "test.php", Error: "syntax error"}}
	e := NewEngine(EngineConfig{
		Executor: executorFunc(func(context.Context, []string, string) core.ExecutionResult {
			calls.Add(1)
			return core.ExecutionResult{ExitCode: 0}
		}),
		Logger:             testLogger(),
		LintCheckers:       map[string]core.LintChecker{".php": checker},
		SkipLint:           true,
		Routes:             []string{"test.php"},
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
	})
	e.changedFiles = map[string]struct{}{"test.php": {}}
	e.lastFile = "test.php"

	if !e.LintAvailable() {
		t.Fatal("expected lint to be available")
	}
	if e.LintEnabled() {
		t.Fatal("expected lint to start disabled when SkipLint is set")
	}

	e.SetLintEnabled(true)
	if !e.LintEnabled() {
		t.Fatal("expected lint to be enabled")
	}
	e.processBatch()
	if calls.Load() != 0 {
		t.Fatal("expected failing lint to block execution")
	}

	// Re-queue the retained file and disable lint; execution should proceed.
	e.SetLintEnabled(false)
	if e.LintEnabled() {
		t.Fatal("expected lint to be disabled")
	}
	e.processBatch()
	if calls.Load() != 1 {
		t.Fatal("expected execution to proceed when lint is disabled")
	}
}

func TestEngineRunCancellationStopsDebounceTimer(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{})
	watcher := &mockWatcher{
		eventsCh:  make(chan core.FileEvent),
		errsCh:    make(chan error),
		startedCh: started,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := NewEngine(EngineConfig{
		Watcher: watcher,
		Executor: executorFunc(func(context.Context, []string, string) core.ExecutionResult {
			calls.Add(1)
			return core.ExecutionResult{ExitCode: 0}
		}),
		Logger:             testLogger(),
		Debounce:           100,
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
		Routes:             []string{"web/modules/custom"},
	})
	runDone := make(chan error, 1)
	go func() { runDone <- e.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("watcher did not start")
	}

	watcher.eventsCh <- core.FileEvent{Path: "web/modules/custom/foo/foo.php"}
	waitCondition(t, time.Second, func() bool { return e.pending.Load() })
	cancel()
	select {
	case err := <-runDone:
		if err != context.Canceled {
			t.Fatalf("Run returned %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("engine did not stop after cancel")
	}

	e.mu.Lock()
	timerNil := e.timer == nil
	e.mu.Unlock()
	if !timerNil {
		t.Error("expected debounce timer to be cleared when Run exits")
	}
	if e.pending.Load() {
		t.Error("expected pending state cleared when Run exits")
	}
	time.Sleep(150 * time.Millisecond)
	if got := calls.Load(); got != 0 {
		t.Errorf("expected no executions after Run exit, got %d", got)
	}
}

func TestEngineRunEventChannelCloseStopsDebounceTimer(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{})
	watcher := &mockWatcher{
		eventsCh:  make(chan core.FileEvent),
		errsCh:    make(chan error),
		startedCh: started,
	}
	e := NewEngine(EngineConfig{
		Watcher: watcher,
		Executor: executorFunc(func(context.Context, []string, string) core.ExecutionResult {
			calls.Add(1)
			return core.ExecutionResult{ExitCode: 0}
		}),
		Logger:             testLogger(),
		Debounce:           80,
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
		Routes:             []string{"web/modules/custom"},
	})
	runDone := make(chan error, 1)
	go func() { runDone <- e.Run(context.Background()) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("watcher did not start")
	}

	watcher.eventsCh <- core.FileEvent{Path: "web/modules/custom/foo/foo.php"}
	waitCondition(t, time.Second, func() bool { return e.pending.Load() })
	close(watcher.eventsCh)

	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("expected nil after event channel close, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("engine did not stop after event channel close")
	}
	time.Sleep(120 * time.Millisecond)
	if got := calls.Load(); got != 0 {
		t.Errorf("expected no executions after event channel close, got %d", got)
	}
}

func TestShutdownStopsDebounceAndLazyTimers(t *testing.T) {
	var calls atomic.Int32
	exec := executorFunc(func(context.Context, []string, string) core.ExecutionResult {
		calls.Add(1)
		return core.ExecutionResult{ExitCode: 0}
	})
	e := NewEngine(EngineConfig{
		Executor:           exec,
		Logger:             testLogger(),
		LazyRebuildMs:      50,
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
	})

	e.mu.Lock()
	e.pending.Store(true)
	e.timer = time.AfterFunc(30*time.Millisecond, func() {
		if e.pending.Load() {
			e.processBatch()
		}
	})
	e.mu.Unlock()

	e.scheduleLazyRebuild(map[string]struct{}{"test.php": {}}, "test.php")

	e.lazyMu.Lock()
	lazyScheduled := e.lazyTimer != nil && e.lazyPending
	e.lazyMu.Unlock()
	if !lazyScheduled {
		t.Fatal("expected lazy rebuild timer to be scheduled")
	}

	if err := e.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	e.mu.Lock()
	debounceTimerNil := e.timer == nil
	e.mu.Unlock()
	if !debounceTimerNil {
		t.Error("expected debounce timer to be cleared by Shutdown")
	}
	e.lazyMu.Lock()
	lazyTimerNil := e.lazyTimer == nil
	lazyPending := e.lazyPending
	e.lazyMu.Unlock()
	if !lazyTimerNil || lazyPending {
		t.Errorf("expected lazy timer cleared and pending false, timerNil=%v pending=%v", lazyTimerNil, lazyPending)
	}

	time.Sleep(100 * time.Millisecond)
	if got := calls.Load(); got != 0 {
		t.Errorf("expected no executions after Shutdown, got %d", got)
	}
}

func TestEngineRunShutdownPublishesNoFurtherEvents(t *testing.T) {
	bus := eventbus.New()
	var events atomic.Int32
	bus.Subscribe(eventbus.TopicFileChange, func(any) { events.Add(1) })
	bus.Subscribe(eventbus.TopicCacheClear, func(any) { events.Add(1) })
	bus.Subscribe(eventbus.TopicError, func(any) { events.Add(1) })

	started := make(chan struct{})
	watcher := &mockWatcher{
		eventsCh:  make(chan core.FileEvent),
		errsCh:    make(chan error),
		startedCh: started,
	}
	e := NewEngine(EngineConfig{
		Watcher:  watcher,
		Executor: executorFunc(func(context.Context, []string, string) core.ExecutionResult { return core.ExecutionResult{} }),
		Logger:   testLogger(),
		Debounce: 80,
		EventBus: bus,
		Routes:   []string{"web/modules/custom"},
	})
	runDone := make(chan error, 1)
	go func() { runDone <- e.Run(context.Background()) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("watcher did not start")
	}
	watcher.eventsCh <- core.FileEvent{Path: "web/modules/custom/foo/foo.php"}
	waitCondition(t, time.Second, func() bool { return events.Load() >= 1 })

	if err := e.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case err := <-runDone:
		if err != context.Canceled {
			t.Errorf("Run returned %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("engine did not stop after Shutdown")
	}
	afterShutdown := events.Load()
	time.Sleep(120 * time.Millisecond)
	if got := events.Load(); got != afterShutdown {
		t.Errorf("events published after Shutdown: before=%d after=%d", afterShutdown, got)
	}
}

func waitCondition(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestPublishDrushResultPropagatesDryRun(t *testing.T) {
	bus := eventbus.New()
	e := &Engine{EventBus: bus}
	got := make(chan core.EngineEvent, 1)
	bus.Subscribe(eventbus.TopicCacheClear, func(event any) {
		if evt, ok := event.(core.EngineEvent); ok {
			got <- evt
		}
	})

	e.publishDrushResult(core.ExecutionResult{DryRun: true}, "cc plugin", 1, "foo.php", "site1")
	select {
	case evt := <-got:
		if !evt.DryRun {
			t.Fatalf("expected DryRun event, got %+v", evt)
		}
		if evt.Commands != "cc plugin" || evt.SiteName != "site1" {
			t.Fatalf("unexpected event fields: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("expected cache clear event")
	}
}
