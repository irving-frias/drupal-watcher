package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

type fakeEngineInfo struct{}

func (f *fakeEngineInfo) Stats() (int64, int64) { return 0, 0 }
func (f *fakeEngineInfo) StartTime() time.Time  { return time.Time{} }

func newTestModel(showLogo bool) *Model {
	return NewModel(make(chan core.EngineEvent), &fakeEngineInfo{}, ".", showLogo)
}

func TestMatchesFilters(t *testing.T) {
	m := &Model{}
	ev := eventLine{Kind: kindChange, File: "web/modules/custom/foo/foo.module"}
	if !m.matchesFilters(ev) {
		t.Fatal("expected event to match with no filters")
	}

	m.extFilter = ".module"
	if !m.matchesFilters(ev) {
		t.Fatal("expected .module filter to match")
	}
	m.extFilter = ".twig"
	if m.matchesFilters(ev) {
		t.Fatal("expected .twig filter not to match")
	}
	m.extFilter = ""

	m.typeFilter = kindChange
	if !m.matchesFilters(ev) {
		t.Fatal("expected change filter to match")
	}
	m.typeFilter = kindError
	if m.matchesFilters(ev) {
		t.Fatal("expected error filter not to match change event")
	}
	m.typeFilter = ""

	clearEv := eventLine{Kind: kindClear, Site: "site1", Content: "drush cc plugin [site1]"}
	m.siteFilter = "site1"
	if !m.matchesFilters(clearEv) {
		t.Fatal("expected site1 filter to match")
	}
	m.siteFilter = "site2"
	if m.matchesFilters(clearEv) {
		t.Fatal("expected site2 filter not to match")
	}
}

func TestNormalizeExt(t *testing.T) {
	cases := map[string]string{
		"":             "",
		"twig":         ".twig",
		".TWIG":        ".twig",
		" .html.twig ": ".html.twig",
	}
	for in, want := range cases {
		if got := normalizeExt(in); got != want {
			t.Errorf("normalizeExt(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPushEventRespectsPause(t *testing.T) {
	m := &Model{logPaused: true, eventCap: eventBufferSize}
	m.pushEvent(eventLine{Content: "engine event", Kind: kindChange})
	if len(m.events) != 0 || m.pausedEvents != 1 {
		t.Fatalf("expected event to be held while paused, got %d events, %d pending", len(m.events), m.pausedEvents)
	}
	m.pushLocal(eventLine{Content: "local message"})
	if len(m.events) != 1 {
		t.Fatalf("expected local message to bypass pause, got %d events", len(m.events))
	}
	m.toggleLogPause()
	if m.logPaused {
		t.Fatal("expected resume to unpause")
	}
	if m.pausedEvents != 0 {
		t.Fatalf("expected paused counter reset, got %d", m.pausedEvents)
	}
}

func TestApplyFilterCommand(t *testing.T) {
	m := &Model{}

	m.applyFilterCommand([]string{"filter", "ext", "twig"})
	if m.extFilter != ".twig" {
		t.Fatalf("expected ext filter .twig, got %q", m.extFilter)
	}
	m.applyFilterCommand([]string{"filter", "type", "error"})
	if m.typeFilter != kindError {
		t.Fatalf("expected type filter error, got %q", m.typeFilter)
	}
	m.applyFilterCommand([]string{"filter", "site", "site1"})
	if m.siteFilter != "site1" {
		t.Fatalf("expected site filter site1, got %q", m.siteFilter)
	}
	m.applyFilterCommand([]string{"filter", "clear"})
	if m.hasActiveFilters() {
		t.Fatal("expected all filters cleared")
	}
	m.applyFilterCommand([]string{"filter", "site2"})
	if m.siteFilter != "site2" {
		t.Fatalf("expected legacy shorthand site filter, got %q", m.siteFilter)
	}
	m.applyFilterCommand([]string{"filter"})
	if m.siteFilter != "" {
		t.Fatal("expected bare filter command to clear filters")
	}
}

func TestRecalcLayoutHidesLogoOnNarrowTerminal(t *testing.T) {
	m := newTestModel(true)
	m.width, m.height = 50, 30
	m.recalcLayout()
	if m.logoW != 0 {
		t.Fatalf("expected logo hidden below %d cols, got width %d", logoThresholdWidth, m.logoW)
	}

	m.width, m.height = 100, 30
	m.recalcLayout()
	if m.logoW != logoPanelWidth {
		t.Fatalf("expected logo panel width %d, got %d", logoPanelWidth, m.logoW)
	}
}

func TestTwigDebugInvalidArguments(t *testing.T) {
	m := newTestModel(false)
	if cmd := m.executeCommand("twig:debug"); cmd != nil {
		t.Fatal("expected no command for missing mode")
	}
	if len(m.events) == 0 || !strings.Contains(m.events[len(m.events)-1].Content, "Usage: twig:debug on|off") {
		t.Fatalf("expected usage message, got %+v", m.events)
	}

	if cmd := m.executeCommand("twig:debug maybe"); cmd != nil {
		t.Fatal("expected no command for invalid mode")
	}
	if !strings.Contains(m.events[len(m.events)-1].Content, "Unknown twig:debug mode") {
		t.Fatalf("expected invalid mode message, got %+v", m.events[len(m.events)-1])
	}
}

func TestTwigDebugRunsDrush(t *testing.T) {
	tmp := t.TempDir()
	argsFile := filepath.Join(tmp, "args.txt")
	script := filepath.Join(tmp, "fake-drush")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"$@\" > "+argsFile+"\necho \"Twig debug enabled\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	configDir := filepath.Join(tmp, "configs")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgYAML := "drushCmd: " + script + "\ndrushArgs: []\ndrupalRoot: \".\"\n"
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(cfgYAML), 0644); err != nil {
		t.Fatal(err)
	}

	m := NewModel(make(chan core.EngineEvent), &fakeEngineInfo{}, tmp, false)
	cmd := m.executeCommand("twig:debug on")
	if cmd == nil {
		t.Fatal("expected twig:debug to return a command")
	}
	msg := cmd()
	if _, ok := msg.(twigDebugResultMsg); !ok {
		t.Fatalf("expected twigDebugResultMsg, got %T", msg)
	}
	_, _ = m.Update(msg)

	gotArgs, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("expected fake drush to run: %v", err)
	}
	if strings.TrimSpace(string(gotArgs)) != "twig:debug on" {
		t.Fatalf("expected args 'twig:debug on', got %q", strings.TrimSpace(string(gotArgs)))
	}
	last := m.events[len(m.events)-1]
	if !strings.Contains(last.Content, "Twig debug enabled") {
		t.Fatalf("expected success message, got %q", last.Content)
	}
}

func TestTypingShortcutsOnlyWhenInputEmpty(t *testing.T) {
	m := newTestModel(false)
	m.input.SetValue("x")
	_, _ = m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	if m.input.Value() != "xr" {
		t.Fatalf("expected 'r' typed into input, got %q", m.input.Value())
	}
	m.input.SetValue("")
	_, _ = m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	if !m.logPaused {
		t.Fatal("expected 'p' with empty input to pause log")
	}
}

func TestCopyTextPriority(t *testing.T) {
	m := &Model{}
	if got := m.copyText(); got != "" {
		t.Fatalf("expected empty copy text, got %q", got)
	}

	m.events = []eventLine{
		{Content: "Change detected: a.php", Kind: kindChange},
		{Content: "system noise", Kind: kindSystem},
	}
	if got := m.copyText(); got != "Change detected: a.php" {
		t.Fatalf("expected latest non-system event, got %q", got)
	}

	m.lastClearOutput = "Warning: something happened"
	if got := m.copyText(); got != "Warning: something happened" {
		t.Fatalf("expected last clear output to win over event, got %q", got)
	}

	m.lastError = "Error in a.php: syntax error"
	if got := m.copyText(); got != "Error in a.php: syntax error" {
		t.Fatalf("expected last error to win over clear output, got %q", got)
	}
}

func TestCacheClearUpdatesCopySources(t *testing.T) {
	m := newTestModel(false)
	m.events = []eventLine{{Content: "Change detected: a.php", Kind: kindChange}}

	_, _ = m.Update(engineEventMsg{Event: core.EngineEvent{
		Type:      core.EventCacheClear,
		Commands:  "cache:rebuild",
		Stderr:    "  Warning: deprecated thing  \n",
		ExitCode:  0,
		Timestamp: time.Now(),
	}})
	if m.lastClearOutput != "Warning: deprecated thing" {
		t.Fatalf("expected trimmed clear output, got %q", m.lastClearOutput)
	}
	if got := m.copyText(); got != "Warning: deprecated thing" {
		t.Fatalf("expected copyText to prefer clear output, got %q", got)
	}

	_, _ = m.Update(engineEventMsg{Event: core.EngineEvent{
		Type:      core.EventError,
		File:      "a.php",
		Error:     errTest,
		Timestamp: time.Now(),
	}})
	if got := m.copyText(); !strings.Contains(got, "syntax error") {
		t.Fatalf("expected copyText to prefer last error, got %q", got)
	}
}

func TestConfigReloadEventsUpdateModel(t *testing.T) {
	m := newTestModel(false)
	ts := time.Now()
	_, _ = m.Update(engineEventMsg{Event: core.EngineEvent{
		Type:      core.EventConfigReload,
		Message:   "config reloaded: debounce",
		Timestamp: ts,
	}})
	if len(m.events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(m.events))
	}
	last := m.events[0]
	if last.Kind != kindSystem || last.Content != "config reloaded: debounce" {
		t.Fatalf("unexpected config reload event: %+v", last)
	}
	if m.errorCount != 0 || m.lastError != "" {
		t.Fatalf("expected no errors after successful reload, got count=%d last=%q", m.errorCount, m.lastError)
	}

	_, _ = m.Update(engineEventMsg{Event: core.EngineEvent{
		Type:      core.EventConfigReload,
		File:      "configs/config.yaml",
		Error:     errTest,
		Timestamp: ts,
	}})
	if len(m.events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(m.events))
	}
	last = m.events[1]
	if last.Kind != kindError || !strings.Contains(last.Content, "Config reload failed") || !strings.Contains(last.Content, "syntax error") {
		t.Fatalf("unexpected config reload error event: %+v", last)
	}
	if m.errorCount != 1 || !strings.Contains(m.lastError, "syntax error") {
		t.Fatalf("expected error state updated, got count=%d last=%q", m.errorCount, m.lastError)
	}
	if got := m.copyText(); !strings.Contains(got, "syntax error") {
		t.Fatalf("expected copyText to prefer config error, got %q", got)
	}
}

var errTest = testError("syntax error")

type testError string

func (e testError) Error() string { return string(e) }

type fakeLintInfo struct {
	fakeEngineInfo
	available bool
	enabled   bool
}

func (f *fakeLintInfo) LintAvailable() bool         { return f.available }
func (f *fakeLintInfo) LintEnabled() bool           { return f.enabled }
func (f *fakeLintInfo) SetLintEnabled(enabled bool) { f.enabled = enabled }

func lastEventContent(m *Model) string {
	if len(m.events) == 0 {
		return ""
	}
	return m.events[len(m.events)-1].Content
}

func TestLintCommandTogglesSessionState(t *testing.T) {
	info := &fakeLintInfo{available: true, enabled: true}
	m := newTestModel(false)
	m.engineInfo = info

	if cmd := m.executeCommand("lint off"); cmd != nil {
		t.Fatal("expected lint command to return nil command")
	}
	if info.enabled {
		t.Fatal("expected lint to be disabled")
	}
	if got := lastEventContent(m); !strings.Contains(got, "Linting disabled") {
		t.Fatalf("unexpected message: %q", got)
	}

	m.executeCommand("lint on")
	if !info.enabled {
		t.Fatal("expected lint to be enabled")
	}

	m.executeCommand("lint")
	if got := lastEventContent(m); !strings.Contains(got, "Linting is enabled") {
		t.Fatalf("unexpected status message: %q", got)
	}

	m.executeCommand("lint maybe")
	if got := lastEventContent(m); !strings.Contains(got, "Usage: lint on|off") {
		t.Fatalf("unexpected usage message: %q", got)
	}

	m.executeCommand("status")
	if got := lastEventContent(m); !strings.Contains(got, "Lint: enabled") {
		t.Fatalf("expected status to include lint state, got %q", got)
	}
}

func TestLintCommandUnavailable(t *testing.T) {
	m := newTestModel(false)
	m.engineInfo = &fakeLintInfo{available: false}
	m.executeCommand("lint on")
	if got := lastEventContent(m); !strings.Contains(got, "not available") {
		t.Fatalf("unexpected message: %q", got)
	}
}

func TestXdebugResultMessage(t *testing.T) {
	m := newTestModel(false)
	m.xdebugActive = true

	m.Update(xdebugResultMsg{err: errors.New("phpenmod failed")})
	if !m.xdebugActive {
		t.Fatal("expected xdebugActive to remain true after failure")
	}
	if len(m.events) == 0 || !strings.Contains(m.events[len(m.events)-1].Content, "Failed to disable Xdebug: phpenmod failed") {
		t.Fatalf("expected failure message, got %+v", m.events)
	}

	m.Update(xdebugResultMsg{})
	if m.xdebugActive {
		t.Fatal("expected xdebugActive false after successful disable")
	}
	if !strings.Contains(m.events[len(m.events)-1].Content, "Xdebug has been disabled") {
		t.Fatalf("expected success message, got %+v", m.events[len(m.events)-1])
	}
}

func TestCacheClearDryRunMessage(t *testing.T) {
	m := newTestModel(false)
	_, _ = m.Update(engineEventMsg{Event: core.EngineEvent{
		Type:      core.EventCacheClear,
		Commands:  "cc plugin",
		SiteName:  "site1",
		DryRun:    true,
		Timestamp: time.Now(),
	}})
	if got := lastEventContent(m); !strings.Contains(got, "drush cc plugin [site1] (dry-run, exit 0)") {
		t.Fatalf("unexpected dry-run clear message: %q", got)
	}
}
