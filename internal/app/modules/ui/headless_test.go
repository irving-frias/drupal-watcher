package ui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func TestFormatEventText(t *testing.T) {
	ts := time.Date(2026, 1, 2, 15, 4, 5, 0, time.Local)

	change := formatEventText(core.EngineEvent{
		Type:      core.EventChange,
		File:      "web/modules/custom/foo/foo.module",
		Timestamp: ts,
	})
	if !strings.Contains(change, "[15:04:05] change web/modules/custom/foo/foo.module") {
		t.Fatalf("unexpected change text: %q", change)
	}

	clear := formatEventText(core.EngineEvent{
		Type:      core.EventCacheClear,
		Commands:  "cc plugin",
		SiteName:  "site1",
		ExitCode:  0,
		Duration:  312 * time.Millisecond,
		Timestamp: ts,
	})
	if !strings.Contains(clear, "clear drush cc plugin [site1] (312ms, exit 0)") {
		t.Fatalf("unexpected clear text: %q", clear)
	}

	dryRunClear := formatEventText(core.EngineEvent{
		Type:      core.EventCacheClear,
		Commands:  "cc plugin",
		DryRun:    true,
		Timestamp: ts,
	})
	if dryRunClear != "[15:04:05] clear drush cc plugin (dry-run, exit 0)" {
		t.Fatalf("unexpected dry-run clear text: %q", dryRunClear)
	}

	errLine := formatEventText(core.EngineEvent{
		Type:      core.EventError,
		File:      "web/modules/custom/foo/foo.php",
		Error:     errors.New("Lint: syntax error"),
		Timestamp: ts,
	})
	if !strings.Contains(errLine, "error web/modules/custom/foo/foo.php: Lint: syntax error") {
		t.Fatalf("unexpected error text: %q", errLine)
	}

	configLine := formatEventText(core.EngineEvent{
		Type:      core.EventConfigReload,
		Message:   "config reloaded: debounce",
		Timestamp: ts,
	})
	if configLine != "[15:04:05] config reloaded: debounce" {
		t.Fatalf("unexpected config text: %q", configLine)
	}

	configErrLine := formatEventText(core.EngineEvent{
		Type:      core.EventConfigReload,
		File:      "configs/config.yaml",
		Error:     errors.New("invalid YAML"),
		Timestamp: ts,
	})
	if configErrLine != "[15:04:05] error configs/config.yaml: invalid YAML" {
		t.Fatalf("unexpected config error text: %q", configErrLine)
	}

	unknownLine := formatEventText(core.EngineEvent{
		Type:      core.EventConfigReload,
		Timestamp: ts,
	})
	if unknownLine != "" {
		t.Fatalf("expected empty config text without message/error, got %q", unknownLine)
	}
}

func TestFormatEventJSON(t *testing.T) {
	ts := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	out := formatEventJSON(core.EngineEvent{
		Type:      core.EventCacheClear,
		Commands:  "cr",
		ExitCode:  1,
		Duration:  1500 * time.Millisecond,
		Stderr:    "boom\n",
		Timestamp: ts,
	})
	for _, want := range []string{
		`"type":"clear"`,
		`"commands":"cr"`,
		`"exitCode":1`,
		`"durationMs":1500`,
		`"stderr":"boom"`,
		`"time":"2026-01-02T15:04:05Z"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected JSON to contain %s, got %s", want, out)
		}
	}

	dryOut := formatEventJSON(core.EngineEvent{
		Type:      core.EventCacheClear,
		Commands:  "cr",
		DryRun:    true,
		Timestamp: ts,
	})
	if !strings.Contains(dryOut, `"dryRun":true`) || !strings.Contains(dryOut, `"commands":"cr"`) || strings.Contains(dryOut, `"exitCode"`) {
		t.Errorf("unexpected dry-run JSON: %s", dryOut)
	}

	errOut := formatEventJSON(core.EngineEvent{
		Type:      core.EventError,
		Error:     errors.New("lint failed"),
		Timestamp: ts,
	})
	if !strings.Contains(errOut, `"type":"error"`) || !strings.Contains(errOut, `"error":"lint failed"`) {
		t.Errorf("unexpected error JSON: %s", errOut)
	}

	configOut := formatEventJSON(core.EngineEvent{
		Type:      core.EventConfigReload,
		Message:   "config reloaded: debounce",
		Timestamp: ts,
	})
	if !strings.Contains(configOut, `"type":"config"`) || !strings.Contains(configOut, `"message":"config reloaded: debounce"`) {
		t.Errorf("unexpected config JSON: %s", configOut)
	}

	configErrOut := formatEventJSON(core.EngineEvent{
		Type:      core.EventConfigReload,
		File:      "configs/config.yaml",
		Error:     errors.New("invalid YAML"),
		Timestamp: ts,
	})
	if !strings.Contains(configErrOut, `"type":"config"`) || !strings.Contains(configErrOut, `"file":"configs/config.yaml"`) || !strings.Contains(configErrOut, `"error":"invalid YAML"`) {
		t.Errorf("unexpected config error JSON: %s", configErrOut)
	}
}

func waitHeadlessSubscribed(t *testing.T, bus *eventbus.EventBus) {
	t.Helper()
	waitFor(t, time.Second, func() bool {
		return bus.SubscriberCount(eventbus.TopicFileChange) >= 1 &&
			bus.SubscriberCount(eventbus.TopicCacheClear) >= 1 &&
			bus.SubscriberCount(eventbus.TopicError) >= 1 &&
			bus.SubscriberCount(eventbus.TopicConfig) >= 1
	})
}

func TestRunHeadlessOnPlainTextContract(t *testing.T) {
	bus := eventbus.New()
	out := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- RunHeadlessOn(ctx, bus, out, false) }()
	waitHeadlessSubscribed(t, bus)

	ts := time.Date(2026, 1, 2, 15, 4, 5, 0, time.Local)
	bus.Publish(eventbus.TopicFileChange, "ignored non-event payload")
	bus.Publish(eventbus.TopicFileChange, core.EngineEvent{
		Type:      core.EngineEventType(99),
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicFileChange, core.EngineEvent{
		Type:      core.EventChange,
		File:      "web/modules/custom/foo/foo.php",
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicFileChange, core.EngineEvent{
		Type:      core.EventChange,
		File:      "last.php",
		Changes:   3,
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicCacheClear, core.EngineEvent{
		Type:      core.EventCacheClear,
		Commands:  "cc plugin",
		SiteName:  "site1",
		ExitCode:  0,
		Duration:  312 * time.Millisecond,
		Stderr:    "warn one\nwarn two\n",
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicError, core.EngineEvent{
		Type:      core.EventError,
		File:      "bad.php",
		Error:     errors.New("syntax error"),
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicConfig, core.EngineEvent{
		Type:      core.EventConfigReload,
		Message:   "config reloaded: debounce",
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicConfig, core.EngineEvent{
		Type:      core.EventConfigReload,
		File:      "configs/config.yaml",
		Error:     errors.New("invalid YAML"),
		Timestamp: ts,
	})

	wantLines := []string{
		"[15:04:05] change web/modules/custom/foo/foo.php",
		"[15:04:05] change 3 files (last: last.php)",
		"[15:04:05] clear drush cc plugin [site1] (312ms, exit 0)",
		"  warn one",
		"  warn two",
		"[15:04:05] error bad.php: syntax error",
		"[15:04:05] config reloaded: debounce",
		"[15:04:05] error configs/config.yaml: invalid YAML",
	}
	waitFor(t, time.Second, func() bool {
		return strings.Count(strings.TrimRight(out.String(), "\n"), "\n")+1 >= len(wantLines)
	})
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunHeadlessOn returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("RunHeadlessOn did not stop after cancel")
	}
	gotLines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(gotLines) != len(wantLines) {
		t.Fatalf("got %d lines, want %d:\n%s", len(gotLines), len(wantLines), out.String())
	}
	for i := range wantLines {
		if gotLines[i] != wantLines[i] {
			t.Errorf("line %d = %q, want %q", i, gotLines[i], wantLines[i])
		}
	}
}

func TestRunHeadlessOnNDJSONContract(t *testing.T) {
	bus := eventbus.New()
	out := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- RunHeadlessOn(ctx, bus, out, true) }()
	waitHeadlessSubscribed(t, bus)

	ts := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	bus.Publish(eventbus.TopicFileChange, core.EngineEvent{
		Type:      core.EventChange,
		File:      "web/modules/custom/foo/foo.php",
		Changes:   2,
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicCacheClear, core.EngineEvent{
		Type:      core.EventCacheClear,
		Commands:  "cc plugin",
		SiteName:  "site1",
		ExitCode:  0,
		Duration:  12 * time.Millisecond,
		Stderr:    "rebuilt\n",
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicError, core.EngineEvent{
		Type:      core.EventError,
		Error:     errors.New("lint failed"),
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicConfig, core.EngineEvent{
		Type:      core.EventConfigReload,
		Message:   "config reloaded: debounce",
		Timestamp: ts,
	})
	bus.Publish(eventbus.TopicConfig, core.EngineEvent{
		Type:      core.EventConfigReload,
		File:      "configs/config.yaml",
		Error:     errors.New("invalid YAML"),
		Timestamp: ts,
	})

	waitFor(t, time.Second, func() bool {
		return strings.Count(strings.TrimRight(out.String(), "\n"), "\n")+1 >= 5
	})
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunHeadlessOn returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("RunHeadlessOn did not stop after cancel")
	}

	raw := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(raw) != 5 {
		t.Fatalf("expected 5 NDJSON lines, got %d:\n%s", len(raw), out.String())
	}
	var events []headlessEvent
	for _, line := range raw {
		var evt headlessEvent
		if err := json.Unmarshal([]byte(line), &evt); err != nil {
			t.Fatalf("invalid NDJSON line %q: %v", line, err)
		}
		events = append(events, evt)
	}
	if events[0].Type != "change" || events[0].File != "web/modules/custom/foo/foo.php" ||
		events[0].Changes != 2 || events[0].Time != "2026-01-02T15:04:05Z" {
		t.Errorf("unexpected change event: %+v", events[0])
	}
	if events[1].Type != "clear" || events[1].Commands != "cc plugin" ||
		events[1].Site != "site1" || events[1].ExitCode != 0 ||
		events[1].DurationMs != 12 || events[1].Stderr != "rebuilt" {
		t.Errorf("unexpected clear event: %+v", events[1])
	}
	if events[2].Type != "error" || events[2].Error != "lint failed" {
		t.Errorf("unexpected error event: %+v", events[2])
	}
	if events[3].Type != "config" || events[3].Message != "config reloaded: debounce" || events[3].Error != "" {
		t.Errorf("unexpected config event: %+v", events[3])
	}
	if events[4].Type != "config" || events[4].File != "configs/config.yaml" || events[4].Error != "invalid YAML" {
		t.Errorf("unexpected config error event: %+v", events[4])
	}
}

type failingWriter struct {
	err   error
	calls int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	w.calls++
	return 0, w.err
}

func TestRunHeadlessOnWriterErrorStops(t *testing.T) {
	for _, jsonMode := range []bool{false, true} {
		t.Run(map[bool]string{false: "text", true: "json"}[jsonMode], func(t *testing.T) {
			bus := eventbus.New()
			errWrite := errors.New("write failed")
			writer := &failingWriter{err: errWrite}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			done := make(chan error, 1)
			go func() { done <- RunHeadlessOn(ctx, bus, writer, jsonMode) }()
			waitHeadlessSubscribed(t, bus)

			bus.Publish(eventbus.TopicFileChange, core.EngineEvent{
				Type:      core.EventChange,
				File:      "a.php",
				Timestamp: time.Now(),
			})
			select {
			case err := <-done:
				if !errors.Is(err, errWrite) {
					t.Fatalf("expected writer error, got %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("RunHeadlessOn did not return after writer error")
			}
			if writer.calls != 1 {
				t.Errorf("expected 1 write attempt, got %d", writer.calls)
			}
		})
	}
}

func TestRunHeadlessOnContextCancel(t *testing.T) {
	t.Run("already canceled with nil bus", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		out := &syncBuffer{}
		if err := RunHeadlessOn(ctx, nil, out, false); err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if out.String() != "" {
			t.Fatalf("expected no output, got %q", out.String())
		}
	})

	t.Run("canceled while waiting with nil bus", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		out := &syncBuffer{}
		done := make(chan error, 1)
		go func() { done <- RunHeadlessOn(ctx, nil, out, true) }()
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("RunHeadlessOn did not stop after cancel")
		}
	})
}

func TestRunHeadlessOnUnsubscribesOnExit(t *testing.T) {
	cases := map[string]func(t *testing.T, ctx context.Context, cancel context.CancelFunc, bus *eventbus.EventBus, out *syncBuffer) error{
		"context cancel": func(t *testing.T, ctx context.Context, cancel context.CancelFunc, bus *eventbus.EventBus, out *syncBuffer) error {
			done := make(chan error, 1)
			go func() { done <- RunHeadlessOn(ctx, bus, out, false) }()
			waitHeadlessSubscribed(t, bus)
			cancel()
			return <-done
		},
		"writer error": func(t *testing.T, ctx context.Context, cancel context.CancelFunc, bus *eventbus.EventBus, out *syncBuffer) error {
			writer := &failingWriter{err: errors.New("write failed")}
			done := make(chan error, 1)
			go func() { done <- RunHeadlessOn(ctx, bus, writer, true) }()
			waitHeadlessSubscribed(t, bus)
			bus.Publish(eventbus.TopicFileChange, core.EngineEvent{
				Type:      core.EventChange,
				File:      "a.php",
				Timestamp: time.Now(),
			})
			return <-done
		},
	}
	for name, runTest := range cases {
		t.Run(name, func(t *testing.T) {
			bus := eventbus.New()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			_ = runTest(t, ctx, cancel, bus, &syncBuffer{})
			for _, topic := range []string{eventbus.TopicFileChange, eventbus.TopicCacheClear, eventbus.TopicError, eventbus.TopicConfig} {
				if got := bus.SubscriberCount(topic); got != 0 {
					t.Errorf("topic %s still has %d subscribers after exit", topic, got)
				}
			}
		})
	}
}
