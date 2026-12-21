package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
	"github.com/irving-frias/drupal-watcher/pkg/core"
	"github.com/samber/do/v2"
)

// headlessEvent is the streaming JSON representation of an EngineEvent.
type headlessEvent struct {
	Type       string `json:"type"`
	Time       string `json:"time"`
	File       string `json:"file,omitempty"`
	Site       string `json:"site,omitempty"`
	Changes    int    `json:"changes,omitempty"`
	Commands   string `json:"commands,omitempty"`
	ExitCode   int    `json:"exitCode,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	DryRun     bool   `json:"dryRun,omitempty"`
	Message    string `json:"message,omitempty"`
	Error      string `json:"error,omitempty"`
}

// RunHeadless runs the watcher without the TUI, streaming events to stdout.
func RunHeadless(ctx context.Context, i do.Injector, jsonMode bool) error {
	return RunHeadlessTo(ctx, i, os.Stdout, jsonMode)
}

// RunHeadlessTo runs the watcher without the TUI, streaming events to out.
func RunHeadlessTo(ctx context.Context, i do.Injector, out io.Writer, jsonMode bool) error {
	bus := do.MustInvoke[*eventbus.EventBus](i)
	return RunHeadlessOn(ctx, bus, out, jsonMode)
}

// subscribeEngineEvents forwards engine events from all topics to forward
// until the returned cleanup function is called.
func subscribeEngineEvents(bus *eventbus.EventBus, forward func(any)) func() {
	if bus == nil {
		return func() {}
	}
	unsubs := []func(){
		bus.SubscribeCancelable(eventbus.TopicFileChange, forward),
		bus.SubscribeCancelable(eventbus.TopicCacheClear, forward),
		bus.SubscribeCancelable(eventbus.TopicError, forward),
		bus.SubscribeCancelable(eventbus.TopicConfig, forward),
	}
	return func() {
		for _, unsub := range unsubs {
			unsub()
		}
	}
}

// RunHeadlessOn streams events from bus to out as plain text or NDJSON.
func RunHeadlessOn(ctx context.Context, bus *eventbus.EventBus, out io.Writer, jsonMode bool) error {
	ch := make(chan core.EngineEvent, 256)
	forward := func(event any) {
		evt, ok := event.(core.EngineEvent)
		if !ok {
			return
		}
		select {
		case ch <- evt:
		case <-ctx.Done():
		}
	}
	unsub := subscribeEngineEvents(bus, forward)
	defer unsub()

	for {
		select {
		case <-ctx.Done():
			return nil
		case evt := <-ch:
			var line string
			if jsonMode {
				line = formatEventJSON(evt)
			} else {
				line = formatEventText(evt)
			}
			if line != "" {
				if _, err := fmt.Fprintln(out, line); err != nil {
					return err
				}
			}
		}
	}
}

func eventTypeName(t core.EngineEventType) string {
	switch t {
	case core.EventChange:
		return "change"
	case core.EventCacheClear:
		return "clear"
	case core.EventError:
		return "error"
	case core.EventConfigReload:
		return "config"
	default:
		return "unknown"
	}
}

func formatEventText(evt core.EngineEvent) string {
	ts := evt.Timestamp.Local().Format("15:04:05")
	switch evt.Type {
	case core.EventChange:
		if evt.Changes > 1 {
			return fmt.Sprintf("[%s] change %d files (last: %s)", ts, evt.Changes, evt.File)
		}
		return fmt.Sprintf("[%s] change %s", ts, evt.File)
	case core.EventCacheClear:
		site := ""
		if evt.SiteName != "" {
			site = " [" + evt.SiteName + "]"
		}
		var line string
		if evt.DryRun {
			line = fmt.Sprintf("[%s] clear drush %s%s (dry-run, exit %d)", ts, evt.Commands, site, evt.ExitCode)
		} else {
			line = fmt.Sprintf("[%s] clear drush %s%s (%s, exit %d)",
				ts, evt.Commands, site, evt.Duration.Round(time.Millisecond), evt.ExitCode)
		}
		if stderr := strings.TrimSpace(evt.Stderr); stderr != "" {
			line += "\n  " + strings.ReplaceAll(stderr, "\n", "\n  ")
		}
		return line
	case core.EventError:
		if evt.File != "" {
			return fmt.Sprintf("[%s] error %s: %v", ts, evt.File, evt.Error)
		}
		return fmt.Sprintf("[%s] error %v", ts, evt.Error)
	case core.EventConfigReload:
		if evt.Error != nil {
			if evt.File != "" {
				return fmt.Sprintf("[%s] error %s: %v", ts, evt.File, evt.Error)
			}
			return fmt.Sprintf("[%s] error %v", ts, evt.Error)
		}
		if evt.Message != "" {
			return fmt.Sprintf("[%s] %s", ts, evt.Message)
		}
		return ""
	default:
		return ""
	}
}

func formatEventJSON(evt core.EngineEvent) string {
	rec := headlessEvent{
		Type:       eventTypeName(evt.Type),
		Time:       evt.Timestamp.Format(time.RFC3339Nano),
		File:       evt.File,
		Site:       evt.SiteName,
		Changes:    evt.Changes,
		Commands:   evt.Commands,
		ExitCode:   evt.ExitCode,
		DurationMs: evt.Duration.Milliseconds(),
		Stderr:     strings.TrimSpace(evt.Stderr),
		DryRun:     evt.DryRun,
		Message:    evt.Message,
	}
	if evt.Error != nil {
		rec.Error = evt.Error.Error()
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return ""
	}
	return string(b)
}
