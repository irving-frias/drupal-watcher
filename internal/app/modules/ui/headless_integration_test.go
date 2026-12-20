package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
	"github.com/irving-frias/drupal-watcher/internal/app/modules/orchestrator"
	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type integrationWatcher struct {
	events chan core.FileEvent
	errs   chan error
}

func newIntegrationWatcher() *integrationWatcher {
	return &integrationWatcher{
		events: make(chan core.FileEvent, 1),
		errs:   make(chan error),
	}
}

func (w *integrationWatcher) Start(context.Context) (<-chan core.FileEvent, <-chan error) {
	return w.events, w.errs
}

func (w *integrationWatcher) Add(string) error    { return nil }
func (w *integrationWatcher) Remove(string) error { return nil }
func (w *integrationWatcher) Close() error        { return nil }

type integrationExecutor struct {
	calls atomic.Int32
}

func (e *integrationExecutor) Execute(context.Context, []string, string) core.ExecutionResult {
	e.calls.Add(1)
	return core.ExecutionResult{
		ExitCode: 0,
		Stderr:   "cache rebuilt\n",
		Duration: 12 * time.Millisecond,
	}
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestRunHeadlessOnEngineEventsAsNDJSON(t *testing.T) {
	bus := eventbus.New()
	watcher := newIntegrationWatcher()
	exec := &integrationExecutor{}
	out := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	headlessDone := make(chan error, 1)
	go func() {
		headlessDone <- RunHeadlessOn(ctx, bus, out, true)
	}()
	// Give the headless subscriber a chance to register before events flow.
	time.Sleep(50 * time.Millisecond)

	engine := orchestrator.NewEngine(orchestrator.EngineConfig{
		Watcher:  watcher,
		Executor: exec,
		Filters: []core.EventFilter{
			adapters.NewPatternFilter([]string{".php"}),
		},
		Debounce:           10,
		CommandsPerPattern: map[string]string{".php": "cc plugin"},
		Routes:             []string{"web/modules/custom"},
		DrupalRoot:         t.TempDir(),
		EventBus:           bus,
		Logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	engineDone := make(chan error, 1)
	go func() {
		engineDone <- engine.Run(ctx)
	}()

	watcher.events <- core.FileEvent{Path: "web/modules/custom/foo/foo.php"}

	waitFor(t, 2*time.Second, func() bool {
		s := out.String()
		return strings.Contains(s, `"type":"change"`) && strings.Contains(s, `"type":"clear"`)
	})

	var events []headlessEvent
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var evt headlessEvent
		if err := json.Unmarshal([]byte(line), &evt); err != nil {
			t.Fatalf("invalid NDJSON line %q: %v", line, err)
		}
		events = append(events, evt)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d: %+v", len(events), events)
	}
	if events[0].Type != "change" || events[0].File != "web/modules/custom/foo/foo.php" {
		t.Errorf("unexpected change event: %+v", events[0])
	}
	if events[1].Type != "clear" || events[1].Commands != "cc plugin" {
		t.Errorf("unexpected clear event: %+v", events[1])
	}
	if events[1].ExitCode != 0 || events[1].Stderr != "cache rebuilt" {
		t.Errorf("unexpected clear result fields: %+v", events[1])
	}
	if events[1].DurationMs <= 0 {
		t.Errorf("expected positive duration in clear event, got %d", events[1].DurationMs)
	}
	if events[0].Time == "" || events[1].Time == "" {
		t.Error("expected timestamps in NDJSON events")
	}
	if got := exec.calls.Load(); got != 1 {
		t.Errorf("expected exactly one executor call, got %d", got)
	}

	cancel()
	select {
	case err := <-headlessDone:
		if err != nil {
			t.Errorf("headless returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("headless did not stop")
	}
	select {
	case err := <-engineDone:
		if err != context.Canceled {
			t.Errorf("engine returned %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("engine did not stop")
	}
}
