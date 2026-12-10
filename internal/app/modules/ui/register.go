package ui

import (
	"context"

	"github.com/irving-frias/drupal-watcher/internal/app"
	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
	"github.com/irving-frias/drupal-watcher/internal/app/modules/orchestrator"
	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/internal/ui"
	"github.com/irving-frias/drupal-watcher/pkg/core"
	"github.com/samber/do/v2"
)

// Register is a no-op; the UI has no services to provide.
func Register(i do.Injector) error {
	return nil
}

// Run starts the TUI. Call this after all services are resolved.
// It blocks until the user quits.
func Run(ctx context.Context, i do.Injector) error {
	bus := do.MustInvoke[*eventbus.EventBus](i)
	workDir := do.MustInvoke[app.WorkDir](i)
	cfg := do.MustInvoke[*config.Config](i)
	engine := do.MustInvoke[*orchestrator.Engine](i)

	bufferSize := cfg.GetEventBufferSize()
	if bufferSize <= 0 {
		bufferSize = 100
	}
	eventChan := make(chan core.EngineEvent, bufferSize)

	if bus != nil {
		forward := func(event any) {
			evt, ok := event.(core.EngineEvent)
			if !ok {
				return
			}
			select {
			case eventChan <- evt:
			case <-ctx.Done():
			}
		}
		bus.Subscribe(eventbus.TopicFileChange, forward)
		bus.Subscribe(eventbus.TopicCacheClear, forward)
		bus.Subscribe(eventbus.TopicError, forward)
	}

	return ui.RunContext(ctx, eventChan, engine, string(workDir), cfg.GetShowLogo())
}
