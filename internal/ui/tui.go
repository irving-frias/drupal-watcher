package ui

import (
	"context"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func programOptions() []tea.ProgramOption {
	if os.Getenv("NO_COLOR") != "" {
		return []tea.ProgramOption{tea.WithColorProfile(colorprofile.Ascii)}
	}
	return nil
}

func Run(eventChan <-chan core.EngineEvent, info EngineInfo, root string, showLogo bool) error {
	m := NewModel(eventChan, info, root, showLogo)
	p := tea.NewProgram(m, programOptions()...)
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}

func RunContext(ctx context.Context, eventChan <-chan core.EngineEvent, info EngineInfo, root string, showLogo bool) error {
	m := NewModel(eventChan, info, root, showLogo)
	p := tea.NewProgram(m, programOptions()...)

	go func() {
		<-ctx.Done()
		p.Quit()
	}()

	_, err := p.Run()
	return err
}
