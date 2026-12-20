package ui

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/irving-frias/drupal-watcher/internal/training"
	"github.com/irving-frias/drupal-watcher/internal/utils"
	"github.com/irving-frias/drupal-watcher/internal/xdebug"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func cacheDir() string {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = "/tmp"
	}
	return filepath.Join(cache, "drupal-watcher")
}

func dismissedPath(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	h := md5.Sum([]byte(abs))
	return filepath.Join(cacheDir(), fmt.Sprintf(".drupal-watcher-%x.dismissed", h[:8]))
}

func isStarDismissed(root string) bool {
	p := dismissedPath(root)
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func writeStarDismissed(root string) {
	p := dismissedPath(root)
	if p == "" {
		return
	}
	os.MkdirAll(filepath.Dir(p), 0700)
	os.WriteFile(p, nil, 0644)
}

const eventBufferSize = 100
const maxHistory = 100
const sparklineSize = 20
const logoThresholdWidth = 60

// Event kinds used for filtering the event log.
const (
	kindChange = "change"
	kindClear  = "clear"
	kindError  = "error"
	kindSystem = "system"
)

type eventLine struct {
	Timestamp string
	Content   string
	Style     lipgloss.Style
	Count     int
	Kind      string
	Site      string
	File      string
}

type statusLine struct {
	PID     int
	Uptime  string
	Changes int64
	Clears  int64
	AllocMB float64
	Running bool
}

type EngineInfo interface {
	Stats() (changes, clears int64)
	StartTime() time.Time
}

// LintController is optionally implemented by an EngineInfo that supports
// toggling linting at runtime from the TUI.
type LintController interface {
	LintAvailable() bool
	LintEnabled() bool
	SetLintEnabled(enabled bool)
}

type Model struct {
	eventChan  <-chan core.EngineEvent
	engineInfo EngineInfo

	status   statusLine
	events   []eventLine
	eventCap int
	viewport viewport.Model
	input    textinput.Model
	width    int
	height   int

	history    []string
	historyIdx int

	autoScroll bool

	siteFilter string
	extFilter  string
	typeFilter string
	siteClears map[string]int64

	logPaused       bool
	pausedEvents    int
	errorCount      int
	lastError       string
	lastClearOutput string
	lastClearMs     int64

	showHelp      bool
	showStar      bool
	xdebugActive  bool
	xdebugMsg     string
	root          string
	memHistory    []float64
	completions   []string
	completionIdx int

	fsCompletions []string
	fsCompleteIdx int

	filterPanelOpen bool
	filterInput     textinput.Model

	trainingSuggestion *training.Suggestion
	trainingInitOnce   sync.Once

	powerMode *PowerMode

	logo     *DrupalLogo
	showLogo bool
	logoW    int // logo panel outer width (0 when hidden)
}

func NewModel(eventChan <-chan core.EngineEvent, info EngineInfo, root string, showLogo bool) *Model {
	ti := textinput.New()
	ti.Placeholder = "type help to see commands"
	ti.Focus()
	ti.CharLimit = 256
	ti.SetWidth(50)

	xd := xdebug.Detect()
	xdMsg := ""
	if xd {
		xdMsg = "Ctrl+X to disable"
	}

	fi := textinput.New()
	fi.Placeholder = "type to filter extensions (e.g. .php, .twig)..."
	fi.CharLimit = 100
	fi.SetWidth(30)

	return &Model{
		eventChan:    eventChan,
		engineInfo:   info,
		events:       make([]eventLine, 0, eventBufferSize),
		eventCap:     eventBufferSize,
		viewport:     viewport.New(viewport.WithWidth(78), viewport.WithHeight(10)),
		input:        ti,
		width:        80,
		historyIdx:   -1,
		autoScroll:   true,
		showStar:     !isStarDismissed(root),
		xdebugActive: xd,
		xdebugMsg:    xdMsg,
		root:         root,
		siteClears:   make(map[string]int64),
		memHistory:   make([]float64, 0, sparklineSize),
		filterInput:  fi,
		trainingSuggestion: &training.Suggestion{
			Title:       "Loading...",
			Description: "Training data loading",
		},
		powerMode: NewPowerMode(),
		logo:      NewDrupalLogo(),
		showLogo:  showLogo,
	}
}

func (m *Model) Init() tea.Cmd {
	trainingPath := filepath.Join(cacheDir(), "training.json")
	training.Load(trainingPath)

	cmds := []tea.Cmd{
		tickCmd(),
		listenForEvents(m.eventChan),
		textinput.Blink,
	}
	return tea.Batch(cmds...)
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func listenForEvents(eventChan <-chan core.EngineEvent) tea.Cmd {
	return func() tea.Msg {
		evt, ok := <-eventChan
		if !ok {
			return nil
		}
		return engineEventMsg{Event: evt}
	}
}

// pushEvent appends an engine event to the log unless the log is paused.
func (m *Model) pushEvent(line eventLine) {
	if m.logPaused {
		m.pausedEvents++
		return
	}
	m.appendEvent(line)
}

// pushLocal appends a UI/system message to the log regardless of pause state.
func (m *Model) pushLocal(line eventLine) {
	m.appendEvent(line)
}

func (m *Model) appendEvent(line eventLine) {
	if len(m.events) > 0 {
		last := &m.events[len(m.events)-1]
		if last.Content == line.Content {
			last.Count++
			return
		}
	}
	if line.Kind == "" {
		line.Kind = kindSystem
	}
	line.Count = 1
	m.events = append(m.events, line)
	if len(m.events) > m.eventCap {
		m.events = m.events[1:]
	}
}

func normalizeExt(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, ".") {
		v = "." + v
	}
	return v
}

func (m *Model) hasActiveFilters() bool {
	return m.siteFilter != "" || m.extFilter != "" || m.typeFilter != ""
}

func (m *Model) clearFilters() {
	m.siteFilter = ""
	m.extFilter = ""
	m.typeFilter = ""
}

func (m *Model) matchesFilters(e eventLine) bool {
	if m.siteFilter != "" {
		if e.Site != m.siteFilter && !strings.Contains(e.Content, "["+m.siteFilter+"]") {
			return false
		}
	}
	if m.extFilter != "" {
		if e.File == "" || !strings.HasSuffix(strings.ToLower(e.File), m.extFilter) {
			return false
		}
	}
	if m.typeFilter != "" {
		if e.Kind != m.typeFilter {
			return false
		}
	}
	return true
}

func (m *Model) addToHistory(cmd string) {
	if len(m.history) > 0 && m.history[len(m.history)-1] == cmd {
		return
	}
	m.history = append(m.history, cmd)
	if len(m.history) > maxHistory {
		m.history = m.history[1:]
	}
}

var commands = []string{
	"status", "stats", "filter", "clear", "copy", "pause", "resume", "lint",
	"twig:debug", "logo", "powermode", "star", "dismiss", "help", "stop", "quit", "exit",
}

func (m *Model) updateStatus() {
	uptime := time.Since(m.engineInfo.StartTime())
	var allocMB float64
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	allocMB = float64(mem.Alloc) / 1024 / 1024

	m.memHistory = append(m.memHistory, allocMB)
	if len(m.memHistory) > sparklineSize {
		m.memHistory = m.memHistory[1:]
	}

	changes, clears := m.engineInfo.Stats()
	m.status = statusLine{
		PID:     os.Getpid(),
		Uptime:  utils.FormatDuration(uptime),
		Changes: changes,
		Clears:  clears,
		AllocMB: allocMB,
		Running: true,
	}
}
