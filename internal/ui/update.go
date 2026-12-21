package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/internal/drupal"
	"github.com/irving-frias/drupal-watcher/internal/drush"
	"github.com/irving-frias/drupal-watcher/internal/training"
	"github.com/irving-frias/drupal-watcher/internal/utils"
	"github.com/irving-frias/drupal-watcher/internal/xdebug"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.recalcLayout()
		return m, nil

	case fsCompleteMsg:
		m.fsCompletions = msg.completions
		m.fsCompleteIdx = 0
		return m, nil

	case xdebugResultMsg:
		if msg.err != nil {
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   "Failed to disable Xdebug: " + msg.err.Error(),
				Style:     errorStyle,
			})
			return m, nil
		}
		m.xdebugActive = false
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Xdebug has been disabled",
			Style:     successStyle,
		})
		m.recalcLayout()
		return m, nil

	case tea.KeyMsg:
		if m.filterPanelOpen {
			switch msg.String() {
			case "enter":
				val := strings.TrimSpace(m.filterInput.Value())
				m.extFilter = normalizeExt(val)
				m.completions = nil
				m.fsCompletions = nil
				m.filterPanelOpen = false
				m.filterInput.Blur()
				m.filterInput.SetValue("")
				if m.extFilter != "" {
					m.pushLocal(eventLine{
						Timestamp: time.Now().Format("15:04:05"),
						Content:   fmt.Sprintf("Filtering events by extension: %s", cyan.Render(m.extFilter)),
						Style:     infoStyle,
					})
				} else {
					m.pushLocal(eventLine{
						Timestamp: time.Now().Format("15:04:05"),
						Content:   "Extension filter cleared",
						Style:     infoStyle,
					})
				}
				m.viewport.SetContent(m.renderEvents())
				return m, nil
			case "esc":
				m.filterPanelOpen = false
				m.filterInput.Blur()
				m.filterInput.SetValue("")
				return m, nil
			default:
				var cmd tea.Cmd
				m.filterInput, cmd = m.filterInput.Update(msg)
				return m, cmd
			}
		}

		switch msg.String() {
		case "ctrl+c", "ctrl+d":
			return m, tea.Quit

		case "ctrl+x":
			if m.xdebugActive {
				root := m.root
				return m, func() tea.Msg {
					return xdebugResultMsg{err: xdebug.DisableAt(root)}
				}
			}
			return m, nil

		case "f2":
			m.filterPanelOpen = !m.filterPanelOpen
			if m.filterPanelOpen {
				m.filterInput.Focus()
			} else {
				m.filterInput.Blur()
			}
			return m, nil

		case "f4":
			m.powerMode.Toggle()
			status := "disabled"
			if m.powerMode.IsActive() {
				status = "enabled"
			}
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   "PowerMode " + status,
				Style:     infoStyle,
			})
			return m, nil

		case "insert":
			m.completions = nil
			m.fsCompletions = nil
			m.input.SetValue(m.input.Value() + " .")
			m.input.CursorEnd()
			return m, scanFSForCompletion(m.root)

		case "delete", "ctrl+backspace":
			if m.completions != nil || m.fsCompletions != nil {
				m.completions = nil
				m.fsCompletions = nil
				m.completionIdx = 0
				m.fsCompleteIdx = 0
			}
			return m, nil

		case "?":
			if m.input.Value() != "" {
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
			if m.filterPanelOpen {
				m.filterPanelOpen = false
				m.filterInput.Blur()
			}
			m.showHelp = !m.showHelp
			return m, nil

		case "r":
			if m.input.Value() != "" {
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
			if m.filterPanelOpen || m.showHelp {
				return m, nil
			}
			m.trainingSuggestion = training.Random()
			if m.trainingSuggestion == nil {
				m.trainingSuggestion = &training.Suggestion{
					Title:       "No suggestion",
					Description: "Keep working!",
				}
			}
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   fmt.Sprintf("💡 %s: %s", m.trainingSuggestion.Title, m.trainingSuggestion.Description),
				Style:     infoStyle,
			})
			return m, nil

		case "p":
			if m.input.Value() != "" {
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
			if m.filterPanelOpen || m.showHelp {
				return m, nil
			}
			return m, m.toggleLogPause()

		case "esc":
			if m.filterPanelOpen {
				m.filterPanelOpen = false
				m.filterInput.Blur()
				m.filterInput.SetValue("")
				return m, nil
			}
			if m.showHelp {
				m.showHelp = false
				return m, nil
			}

		case "home":
			if m.input.Value() != "" {
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
			m.viewport.GotoTop()
			return m, nil

		case "end":
			if m.input.Value() != "" {
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
			if !m.showHelp {
				m.autoScroll = !m.autoScroll
				if m.autoScroll {
					m.viewport.GotoBottom()
				}
			}
			return m, nil

		case "pgup", "pgdown":
			if !m.showHelp {
				m.autoScroll = false
				var cmd tea.Cmd
				m.viewport, cmd = m.viewport.Update(msg)
				return m, cmd
			}

		case "tab":
			m.completeInput()
			return m, nil

		case "up":
			if m.showHelp {
				return m, nil
			}
			if len(m.history) == 0 {
				return m, nil
			}
			if m.historyIdx == -1 {
				m.historyIdx = len(m.history) - 1
			} else if m.historyIdx > 0 {
				m.historyIdx--
			} else {
				return m, nil
			}
			m.input.SetValue(m.history[m.historyIdx])
			m.input.CursorEnd()
			return m, nil

		case "down":
			if m.showHelp {
				return m, nil
			}
			if m.historyIdx == -1 {
				return m, nil
			}
			if m.historyIdx < len(m.history)-1 {
				m.historyIdx++
				m.input.SetValue(m.history[m.historyIdx])
				m.input.CursorEnd()
			} else {
				m.historyIdx = -1
				m.input.SetValue("")
			}
			return m, nil

		case "enter":
			if m.showHelp {
				m.showHelp = false
				return m, nil
			}
			cmd := strings.TrimSpace(m.input.Value())
			m.input.SetValue("")
			m.historyIdx = -1
			m.completions = nil
			if cmd == "" {
				return m, nil
			}
			m.addToHistory(cmd)
			return m, m.executeCommand(cmd)

		default:
			if msg.String() != "" {
				m.completions = nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

	case tea.MouseMsg:
		if !m.showHelp {
			m.autoScroll = false
			var cmd tea.Cmd
			m.viewport, cmd = m.viewport.Update(msg)
			return m, cmd
		}

	case tickMsg:
		m.updateStatus()
		m.powerMode.Tick()
		m.logo.Tick()
		m.viewport.SetContent(m.renderEvents())
		if m.autoScroll {
			m.viewport.GotoBottom()
		}
		return m, tickCmd()

	case twigDebugResultMsg:
		m.handleTwigDebugResult(msg)
		return m, nil

	case engineEventMsg:
		evt := msg.Event
		ts := evt.Timestamp.Format("15:04:05")
		switch evt.Type {
		case core.EventChange:
			line := fmt.Sprintf("Change detected: %s", evt.File)
			if evt.Changes > 1 {
				line = fmt.Sprintf("%d changes detected (last: %s)", evt.Changes, evt.File)
			}
			m.pushEvent(eventLine{
				Timestamp: ts,
				Content:   line,
				Style:     infoStyle,
				Kind:      kindChange,
				File:      evt.File,
			})
		case core.EventCacheClear:
			icon := successStyle
			if evt.ExitCode != 0 {
				icon = errorStyle
				m.errorCount++
				errText := evt.Stderr
				if errText == "" {
					errText = fmt.Sprintf("drush %s exited %d", evt.Commands, evt.ExitCode)
				}
				m.lastError = errText
			}
			if output := strings.TrimSpace(evt.Stderr); output != "" {
				m.lastClearOutput = output
			}
			if evt.Duration > 0 {
				m.lastClearMs = evt.Duration.Milliseconds()
			}
			tag := ""
			if evt.SiteName != "" {
				tag = " [" + evt.SiteName + "]"
				m.siteClears[evt.SiteName]++
			}
			line := fmt.Sprintf("drush %s%s (%v, exit %d)", evt.Commands, tag, evt.Duration.Round(time.Millisecond), evt.ExitCode)
			if evt.DryRun {
				line = fmt.Sprintf("drush %s%s (dry-run, exit %d)", evt.Commands, tag, evt.ExitCode)
			}
			if evt.Stderr != "" {
				line += "\n" + dim.Render(evt.Stderr)
			}
			m.pushEvent(eventLine{
				Timestamp: ts,
				Content:   line,
				Style:     icon,
				Kind:      kindClear,
				Site:      evt.SiteName,
				File:      evt.File,
			})
		case core.EventError:
			content := fmt.Sprintf("Error: %v", evt.Error)
			if evt.File != "" {
				content = fmt.Sprintf("Error in %s: %v", evt.File, evt.Error)
			}
			m.errorCount++
			m.lastError = content
			m.pushEvent(eventLine{
				Timestamp: ts,
				Content:   content,
				Style:     errorStyle,
				Kind:      kindError,
				File:      evt.File,
			})
		case core.EventConfigReload:
			if evt.Error != nil {
				content := fmt.Sprintf("Config reload failed: %v", evt.Error)
				if evt.File != "" {
					content = fmt.Sprintf("Config reload failed (%s): %v", evt.File, evt.Error)
				}
				m.errorCount++
				m.lastError = content
				m.pushEvent(eventLine{
					Timestamp: ts,
					Content:   content,
					Style:     errorStyle,
					Kind:      kindError,
					File:      evt.File,
				})
			} else if evt.Message != "" {
				m.pushEvent(eventLine{
					Timestamp: ts,
					Content:   evt.Message,
					Style:     infoStyle,
					Kind:      kindSystem,
				})
			}
		}
		m.powerMode.Punch(evt.Changes)
		m.viewport.SetContent(m.renderEvents())
		if m.autoScroll {
			m.viewport.GotoBottom()
		}
		return m, listenForEvents(m.eventChan)
	}

	return m, nil
}

// recalcLayout recomputes all panel dimensions from the current terminal size
// and visible banners.
func (m *Model) recalcLayout() {
	if m.width <= 0 || m.height <= 0 {
		return
	}
	cw := m.width - 2 // content width (terminal minus border chars)
	if cw < 10 {
		cw = 10
	}
	statusStyle = statusStyle.Width(cw)
	cmdStyle = cmdStyle.Width(cw)
	helpStyle = helpStyle.Width(cw - 4)

	vpHeight := m.height - 9 // status(4) + events_border(2) + input(3)
	if m.showStar {
		vpHeight -= 3
	}
	if m.xdebugActive {
		vpHeight -= 3
	}
	if vpHeight < 5 {
		vpHeight = 5
	}

	// Hide the logo panel on narrow terminals so the event log stays readable.
	if m.showLogo && m.width >= logoThresholdWidth && cw > logoPanelWidth+8 {
		m.logoW = logoPanelWidth
	} else {
		m.logoW = 0
	}

	eventsW := cw - m.logoW
	if eventsW < 20 {
		eventsW = 20
	}
	eventsStyle = eventsStyle.Width(eventsW)
	viewportWidth := eventsW - 4 // minus border(2) + padding(2)
	if viewportWidth < 10 {
		viewportWidth = 10
	}
	m.viewport.SetWidth(viewportWidth)
	m.viewport.SetHeight(vpHeight)
	m.input.SetWidth(cw - 6)

	if m.logoW > 0 {
		logoStyle = logoStyle.Width(m.logoW)
	}
	m.viewport.SetContent(m.renderEvents())
	if m.autoScroll {
		m.viewport.GotoBottom()
	}
}

// toggleLogPause pauses or resumes engine event log updates.
func (m *Model) toggleLogPause() tea.Cmd {
	m.logPaused = !m.logPaused
	if !m.logPaused {
		paused := m.pausedEvents
		m.pausedEvents = 0
		text := "Event log resumed"
		if paused > 0 {
			text = fmt.Sprintf("Event log resumed (%d events while paused)", paused)
		}
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   text,
			Style:     infoStyle,
		})
		m.viewport.SetContent(m.renderEvents())
		if m.autoScroll {
			m.viewport.GotoBottom()
		}
		return nil
	}
	m.pushLocal(eventLine{
		Timestamp: time.Now().Format("15:04:05"),
		Content:   "Event log paused — press p or type resume to continue",
		Style:     warnStyle,
	})
	m.viewport.SetContent(m.renderEvents())
	return nil
}

func scanFSForCompletion(root string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		done := make(chan []string, 1)
		go func() {
			var dirs []string
			_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return filepath.SkipDir
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if d.IsDir() && strings.HasPrefix(d.Name(), ".") && d.Name() != "." {
					return filepath.SkipDir
				}
				if !d.IsDir() {
					return nil
				}
				rel, _ := filepath.Rel(root, path)
				if rel == "." {
					return nil
				}
				dirs = append(dirs, "./"+rel+"/")
				return nil
			})
			done <- dirs
		}()
		select {
		case dirs := <-done:
			return fsCompleteMsg{completions: dirs}
		case <-ctx.Done():
			return fsCompleteMsg{completions: nil}
		}
	}
}

func openURL(url string) tea.Cmd {
	return func() tea.Msg {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("open", url)
		case "linux":
			cmd = exec.Command("xdg-open", url)
		case "windows":
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
		default:
			cmd = exec.Command("open", url)
		}
		_ = cmd.Start()
		return nil
	}
}

func (m *Model) completeInput() {
	input := strings.TrimSpace(m.input.Value())
	parts := strings.Fields(input)

	if m.fsCompletions != nil {
		m.fsCompleteIdx = (m.fsCompleteIdx + 1) % len(m.fsCompletions)
		m.input.SetValue(m.fsCompletions[m.fsCompleteIdx])
		m.input.CursorEnd()
		return
	}

	if m.completions != nil {
		m.completionIdx = (m.completionIdx + 1) % len(m.completions)
		newVal := m.completions[m.completionIdx]
		if len(parts) >= 2 && parts[0] == "filter" {
			newVal = "filter " + newVal
		} else {
			newVal += " "
		}
		m.input.SetValue(newVal)
		m.input.CursorEnd()
		return
	}

	if input == "" {
		m.completions = commands
		m.completionIdx = 0
		m.input.SetValue(m.completions[m.completionIdx] + " ")
		m.input.CursorEnd()
		return
	}

	if len(parts) == 1 && !strings.HasSuffix(input, " ") {
		prefix := parts[0]
		var matches []string
		for _, cmd := range commands {
			if strings.HasPrefix(cmd, prefix) && cmd != prefix {
				matches = append(matches, cmd)
			}
		}
		if len(matches) > 0 {
			m.completions = matches
			m.completionIdx = 0
			m.input.SetValue(m.completions[m.completionIdx] + " ")
			m.input.CursorEnd()
		}
		return
	}

	if len(parts) == 2 && parts[0] == "twig:debug" && !strings.HasSuffix(input, " ") {
		prefix := parts[1]
		for _, opt := range []string{"on", "off"} {
			if strings.HasPrefix(opt, prefix) {
				m.input.SetValue("twig:debug " + opt)
				m.input.CursorEnd()
				return
			}
		}
		return
	}

	if len(parts) == 2 && parts[0] == "lint" && !strings.HasSuffix(input, " ") {
		prefix := parts[1]
		for _, opt := range []string{"on", "off"} {
			if strings.HasPrefix(opt, prefix) {
				m.input.SetValue("lint " + opt)
				m.input.CursorEnd()
				return
			}
		}
		return
	}

	if len(parts) >= 2 && parts[0] == "filter" && !strings.HasSuffix(input, " ") {
		prefix := parts[1]
		var matches []string
		for name := range m.siteClears {
			if strings.HasPrefix(name, prefix) {
				matches = append(matches, name)
			}
		}
		if len(matches) > 0 {
			m.completions = matches
			m.completionIdx = 0
			m.input.SetValue("filter " + m.completions[m.completionIdx])
			m.input.CursorEnd()
		}
		return
	}
}

// copyText returns the most relevant text for the copy command: the last
// error, then the last non-empty drush clear output, then the latest event.
func (m *Model) copyText() string {
	if m.lastError != "" {
		return m.lastError
	}
	if m.lastClearOutput != "" {
		return m.lastClearOutput
	}
	for i := len(m.events) - 1; i >= 0; i-- {
		if m.events[i].Kind != kindSystem {
			return stripANSI(m.events[i].Content)
		}
	}
	return ""
}

func (m *Model) executeCommand(cmd string) tea.Cmd {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return nil
	}

	switch parts[0] {
	case "status":
		changes, clears := m.engineInfo.Stats()
		uptime := time.Since(m.engineInfo.StartTime())
		filterDesc := "none"
		if m.hasActiveFilters() {
			var f []string
			if m.siteFilter != "" {
				f = append(f, "site="+m.siteFilter)
			}
			if m.extFilter != "" {
				f = append(f, "ext="+m.extFilter)
			}
			if m.typeFilter != "" {
				f = append(f, "type="+m.typeFilter)
			}
			filterDesc = strings.Join(f, ", ")
		}
		pauseDesc := "running"
		if m.logPaused {
			pauseDesc = fmt.Sprintf("paused (%d pending)", m.pausedEvents)
		}
		lintDesc := ""
		if ctrl, ok := m.engineInfo.(LintController); ok {
			if !ctrl.LintAvailable() {
				lintDesc = " | Lint: unavailable"
			} else if ctrl.LintEnabled() {
				lintDesc = " | Lint: enabled"
			} else {
				lintDesc = " | Lint: disabled"
			}
		}
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content: fmt.Sprintf("PID %d | Changes: %d | Clears: %d | Errors: %d | Uptime: %s\nRoot: %s\nFilters: %s | Log: %s | Memory: %.1f MB%s",
				m.status.PID, changes, clears, m.errorCount, utils.FormatDuration(uptime),
				m.root, filterDesc, pauseDesc, m.status.AllocMB, lintDesc),
			Style: infoStyle,
		})
		if m.lastError != "" {
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   "Last error: " + m.lastError,
				Style:     warnStyle,
			})
		}
	case "help":
		m.showHelp = true
	case "filter":
		m.applyFilterCommand(parts)
		m.viewport.SetContent(m.renderEvents())
		if m.autoScroll {
			m.viewport.GotoBottom()
		}
	case "clear":
		m.events = m.events[:0]
		m.viewport.SetContent(m.renderEvents())
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Event log cleared",
			Style:     infoStyle,
		})
	case "copy":
		text := m.copyText()
		if text == "" {
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   "Nothing to copy yet",
				Style:     warnStyle,
			})
			return nil
		}
		if err := clipboard.WriteAll(text); err != nil {
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   fmt.Sprintf("Copy failed: %v", err),
				Style:     errorStyle,
			})
		} else {
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   "Copied last error/output/event to clipboard",
				Style:     successStyle,
			})
		}
	case "pause":
		if !m.logPaused {
			return m.toggleLogPause()
		}
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Event log is already paused",
			Style:     infoStyle,
		})
	case "resume":
		if m.logPaused {
			return m.toggleLogPause()
		}
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Event log is not paused",
			Style:     infoStyle,
		})
	case "stats":
		if len(m.siteClears) == 0 {
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   "No site-specific clears yet",
				Style:     infoStyle,
			})
		} else {
			var sb strings.Builder
			sb.WriteString("Clears per site: ")
			first := true
			for name, count := range m.siteClears {
				if !first {
					sb.WriteString(", ")
				}
				fmt.Fprintf(&sb, "%s: %d", cyan.Render(name), count)
				first = false
			}
			m.pushLocal(eventLine{
				Timestamp: time.Now().Format("15:04:05"),
				Content:   sb.String(),
				Style:     infoStyle,
			})
		}
	case "lint":
		return m.handleLint(parts)
	case "twig:debug":
		return m.handleTwigDebug(parts)

	case "star":
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Opening " + cyan.Render("github.com/irving-frias/drupal-watcher") + " in your browser...",
			Style:     infoStyle,
		})
		return openURL("https://github.com/irving-frias/drupal-watcher")

	case "dismiss":
		m.showStar = false
		writeStarDismissed(m.root)
		m.recalcLayout()
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Star banner dismissed permanently. Type " + cyan.Render("star") + " to reopen.",
			Style:     infoStyle,
		})

	case "logo":
		m.showLogo = !m.showLogo
		m.recalcLayout()
		status := "disabled"
		if m.showLogo {
			status = "enabled"
		}
		_ = config.SaveLogoPreference(m.root, m.showLogo)
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Drupal logo " + status,
			Style:     infoStyle,
		})

	case "powermode":
		m.powerMode.Toggle()
		status := "disabled"
		if m.powerMode.IsActive() {
			status = "enabled"
		}
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "PowerMode " + status,
			Style:     infoStyle,
		})

	case "stop", "quit", "exit":
		return tea.Quit
	default:
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   fmt.Sprintf("Unknown: %s. Type help.", cmd),
			Style:     warnStyle,
		})
	}
	return nil
}

// handleLint toggles linting for the current session.
func (m *Model) handleLint(parts []string) tea.Cmd {
	ctrl, ok := m.engineInfo.(LintController)
	if !ok || !ctrl.LintAvailable() {
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Linting is not available for this session",
			Style:     warnStyle,
		})
		return nil
	}
	if len(parts) == 1 {
		state := "disabled"
		if ctrl.LintEnabled() {
			state = "enabled"
		}
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Linting is " + state,
			Style:     infoStyle,
		})
		return nil
	}
	if len(parts) != 2 || (parts[1] != "on" && parts[1] != "off") {
		m.pushLocal(eventLine{
			Timestamp: time.Now().Format("15:04:05"),
			Content:   "Usage: lint on|off",
			Style:     warnStyle,
		})
		return nil
	}
	enabled := parts[1] == "on"
	ctrl.SetLintEnabled(enabled)
	state := "disabled"
	if enabled {
		state = "enabled"
	}
	m.pushLocal(eventLine{
		Timestamp: time.Now().Format("15:04:05"),
		Content:   "Linting " + state + " for this session",
		Style:     infoStyle,
	})
	return nil
}

// handleTwigDebug validates the "twig:debug on|off" command and starts the
// asynchronous drush invocation.
func (m *Model) handleTwigDebug(parts []string) tea.Cmd {
	ts := time.Now().Format("15:04:05")
	if len(parts) < 2 {
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   "Usage: twig:debug on|off",
			Style:     warnStyle,
		})
		return nil
	}
	mode := strings.ToLower(parts[1])
	switch mode {
	case "on", "enable", "enabled", "true", "1":
		mode = "on"
	case "off", "disable", "disabled", "false", "0":
		mode = "off"
	default:
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   fmt.Sprintf("Unknown twig:debug mode %q (use on or off)", parts[1]),
			Style:     warnStyle,
		})
		return nil
	}
	m.pushLocal(eventLine{
		Timestamp: ts,
		Content:   fmt.Sprintf("Running drush twig:debug %s...", mode),
		Style:     infoStyle,
	})
	m.viewport.SetContent(m.renderEvents())
	if m.autoScroll {
		m.viewport.GotoBottom()
	}
	return m.runTwigDebug(mode)
}

func (m *Model) runTwigDebug(mode string) tea.Cmd {
	root := m.root
	return func() tea.Msg {
		cfg, err := config.NewManager().LoadConfig(root)
		if err != nil {
			return twigDebugResultMsg{mode: mode, err: err}
		}
		dir, absErr := filepath.Abs(root)
		if absErr != nil {
			dir = root
		}
		if cfg.DrupalRoot != nil && *cfg.DrupalRoot != "" {
			dir = drupal.DocrootBase(dir, *cfg.DrupalRoot)
		}
		drushBase := drush.GetCmdForDir(cfg, dir)
		args := append(append([]string(nil), cfg.DrushArgs...), "twig:debug", mode)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return twigDebugResultMsg{
			mode:   mode,
			result: drush.RunContext(ctx, drushBase, args, dir),
		}
	}
}

func (m *Model) handleTwigDebugResult(msg twigDebugResultMsg) {
	ts := time.Now().Format("15:04:05")
	switch {
	case msg.err != nil:
		m.errorCount++
		m.lastError = msg.err.Error()
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   fmt.Sprintf("twig:debug %s failed: %v", msg.mode, msg.err),
			Style:     errorStyle,
		})
	case msg.result.ExitCode != 0:
		out := strings.TrimSpace(msg.result.Stderr)
		if out == "" {
			out = strings.TrimSpace(msg.result.Stdout)
		}
		if out == "" {
			out = fmt.Sprintf("drush twig:debug %s exited %d", msg.mode, msg.result.ExitCode)
		}
		m.errorCount++
		m.lastError = out
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   fmt.Sprintf("twig:debug %s failed: %s", msg.mode, out),
			Style:     errorStyle,
		})
	default:
		text := "Twig debug disabled"
		if msg.mode == "on" {
			text = "Twig debug enabled (cache auto-disabled)"
		}
		if out := strings.TrimSpace(msg.result.Stdout); out != "" {
			text += " — " + out
		}
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   text,
			Style:     successStyle,
		})
	}
	m.viewport.SetContent(m.renderEvents())
	if m.autoScroll {
		m.viewport.GotoBottom()
	}
}

// applyFilterCommand parses "filter ..." variants:
//
//	filter                -> clear all filters
//	filter clear          -> clear all filters
//	filter ext .twig      -> filter by extension
//	filter type error     -> filter by event kind (change|clear|error)
//	filter site <name>    -> filter by site
//	filter <name>         -> filter by site (legacy shorthand)
func (m *Model) applyFilterCommand(parts []string) {
	ts := time.Now().Format("15:04:05")
	reset := func() {
		m.clearFilters()
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   "Filters cleared",
			Style:     infoStyle,
		})
	}
	if len(parts) < 2 || parts[1] == "clear" {
		reset()
		return
	}
	switch parts[1] {
	case "ext", "extension":
		if len(parts) < 3 {
			m.extFilter = ""
			m.pushLocal(eventLine{Timestamp: ts, Content: "Extension filter cleared", Style: infoStyle})
			return
		}
		m.extFilter = normalizeExt(parts[2])
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   fmt.Sprintf("Filtering events by extension: %s", cyan.Render(m.extFilter)),
			Style:     infoStyle,
		})
	case "type":
		if len(parts) < 3 {
			m.typeFilter = ""
			m.pushLocal(eventLine{Timestamp: ts, Content: "Type filter cleared", Style: infoStyle})
			return
		}
		kind := strings.ToLower(parts[2])
		switch kind {
		case kindChange, "changes", "file":
			kind = kindChange
		case kindClear, "clears", "drush":
			kind = kindClear
		case kindError, "errors":
			kind = kindError
		default:
			m.pushLocal(eventLine{
				Timestamp: ts,
				Content:   fmt.Sprintf("Unknown type %q (use change, clear, or error)", parts[2]),
				Style:     warnStyle,
			})
			return
		}
		m.typeFilter = kind
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   fmt.Sprintf("Filtering events by type: %s", cyan.Render(m.typeFilter)),
			Style:     infoStyle,
		})
	case "site":
		if len(parts) < 3 {
			m.siteFilter = ""
			m.pushLocal(eventLine{Timestamp: ts, Content: "Site filter cleared", Style: infoStyle})
			return
		}
		m.siteFilter = parts[2]
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   fmt.Sprintf("Filtering events by site: %s", cyan.Render(m.siteFilter)),
			Style:     infoStyle,
		})
	default:
		m.siteFilter = parts[1]
		m.pushLocal(eventLine{
			Timestamp: ts,
			Content:   fmt.Sprintf("Filtering events by site: %s", cyan.Render(m.siteFilter)),
			Style:     infoStyle,
		})
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
