package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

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

	errLine := formatEventText(core.EngineEvent{
		Type:      core.EventError,
		File:      "web/modules/custom/foo/foo.php",
		Error:     errors.New("Lint: syntax error"),
		Timestamp: ts,
	})
	if !strings.Contains(errLine, "error web/modules/custom/foo/foo.php: Lint: syntax error") {
		t.Fatalf("unexpected error text: %q", errLine)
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

	errOut := formatEventJSON(core.EngineEvent{
		Type:      core.EventError,
		Error:     errors.New("lint failed"),
		Timestamp: ts,
	})
	if !strings.Contains(errOut, `"type":"error"`) || !strings.Contains(errOut, `"error":"lint failed"`) {
		t.Errorf("unexpected error JSON: %s", errOut)
	}
}
