package ui

import (
	"time"

	"github.com/irving-frias/drupal-watcher/internal/drush"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

type tickMsg time.Time

type engineEventMsg struct {
	Event core.EngineEvent
}

type fsCompleteMsg struct {
	completions []string
}

type twigDebugResultMsg struct {
	mode   string
	result drush.DrushResult
	err    error
}

type xdebugResultMsg struct {
	err error
}
