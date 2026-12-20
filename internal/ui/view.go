package ui

import (
	"fmt"
	"math"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func sparkline(vals []float64, max int) string {
	if len(vals) == 0 {
		return ""
	}
	chars := []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}
	mx := 0.0
	for _, v := range vals {
		if v > mx {
			mx = v
		}
	}
	if mx == 0 {
		mx = 1
	}
	n := len(vals)
	if n > max {
		n = max
		vals = vals[len(vals)-max:]
	}
	var b strings.Builder
	for _, v := range vals {
		idx := int(math.Round((v / mx) * 7))
		if idx < 0 {
			idx = 0
		}
		if idx > 7 {
			idx = 7
		}
		b.WriteString(chars[idx])
	}
	return b.String()
}

func (m *Model) renderStatus() string {
	s := m.status
	statusDot := green.Render("●")
	if !s.Running {
		statusDot = red.Render("●")
	}

	left := fmt.Sprintf("%s drupal-watcher  PID: %d  Uptime: %s",
		statusDot, s.PID, s.Uptime)

	right := ""
	if !m.autoScroll {
		right = dim.Render(" [scroll locked]")
	}
	if m.logPaused {
		right += yellow.Render(fmt.Sprintf(" ⏸ log paused (%d)", m.pausedEvents))
	}
	if m.siteFilter != "" {
		right += cyan.Render(" [site: " + m.siteFilter + "]")
	}
	if m.extFilter != "" {
		right += cyan.Render(" [ext: " + m.extFilter + "]")
	}
	if m.typeFilter != "" {
		right += cyan.Render(" [type: " + m.typeFilter + "]")
	}
	if m.powerMode.SkullTimer() > 0 {
		right += lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Bold(true).Render(" 💀 MASSIVE BATCH")
	}
	if m.powerMode.Cooling() && m.powerMode.Combo() > 0 {
		right += lipgloss.NewStyle().Foreground(lipgloss.Color("63")).Render(" ❄ cooling")
	}

	statusLine := left + right

	memColor := green
	if s.AllocMB >= 500 {
		memColor = red
	} else if s.AllocMB >= 100 {
		memColor = yellow
	}

	spark := sparkline(m.memHistory, sparklineSize)
	sparkStr := ""
	if spark != "" {
		sparkStr = "  " + dim.Render(spark)
	}

	memLine := fmt.Sprintf("Memory: %s%s  |  Changes: %d  |  Clears: %d",
		memColor.Render(fmt.Sprintf("%.1f MB", s.AllocMB)),
		sparkStr, s.Changes, s.Clears)
	if m.errorCount > 0 {
		memLine += fmt.Sprintf("  |  %s", red.Render(fmt.Sprintf("Errors: %d", m.errorCount)))
	}
	if m.lastClearMs > 0 {
		memLine += fmt.Sprintf("  |  Last: %dms", m.lastClearMs)
	}

	comboStr := m.powerMode.RenderCombo()
	if comboStr != "" {
		energyBar := m.powerMode.RenderEnergyBar(8)
		memLine += "  |  " + comboStr + "  " + energyBar
	}

	if len(m.siteClears) > 0 {
		var names []string
		for name := range m.siteClears {
			names = append(names, name)
		}
		sort.Strings(names)
		var parts []string
		for _, name := range names {
			parts = append(parts, fmt.Sprintf("%s: %d", cyan.Render(name), m.siteClears[name]))
		}
		memLine += "  |  " + strings.Join(parts, "  ")
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		statusLine,
		memLine,
	)
}

func truncateANSI(s string, maxW int) string {
	w := ansi.StringWidth(s)
	if w <= maxW {
		return s
	}
	return ansi.Truncate(s, maxW, "")
}

func (m *Model) renderEvents() string {
	if len(m.events) == 0 {
		return dim.Render("Waiting for file changes...")
	}

	maxW := m.viewport.Width()

	var lines []string
	for _, e := range m.events {
		if !m.matchesFilters(e) {
			continue
		}
		ts := dim.Render(e.Timestamp)
		icon := e.Style.String()
		content := e.Content
		if e.Count > 1 {
			content = fmt.Sprintf("%dx %s", e.Count, e.Content)
		}
		line := fmt.Sprintf("%s %s %s", ts, icon, content)
		if ansi.StringWidth(line) > maxW {
			wrapped := ansi.Wrap(line, maxW, "")
			parts := strings.Split(wrapped, "\n")
			for i, p := range parts {
				if i > 0 {
					p = "  " + p
				}
				lines = append(lines, p)
			}
		} else {
			lines = append(lines, line)
		}
	}

	if len(lines) == 0 {
		if m.hasActiveFilters() {
			return dim.Render("No events match the active filters")
		}
		return dim.Render("Waiting for file changes...")
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderInput() string {
	prefix := "> "
	if m.historyIdx != -1 {
		prefix = dim.Render("(history) > ")
	}
	return fmt.Sprintf("%s%s", prefix, m.input.View())
}

func (m *Model) renderStarBanner() string {
	if !m.showStar {
		return ""
	}
	return fmt.Sprintf("%s  Like this project? Star it on GitHub!  %s",
		yellow.Render("★"),
		dim.Render("type 'star' to open · 'dismiss' to hide"),
	)
}

func (m *Model) renderHelp() string {
	var b strings.Builder
	b.WriteString(bold.Render("  drupal-watcher — Commands"))
	b.WriteString("\n" + dim.Render("  ───────────────────────────────────"))
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("\n  %s    Show watcher status and runtime stats", green.Render("status")))
	b.WriteString(fmt.Sprintf("\n  %s      Show clear counts per site", green.Render("stats")))
	b.WriteString(fmt.Sprintf("\n  %s  <site>          Filter events by site name", green.Render("filter")))
	b.WriteString(fmt.Sprintf("\n  %s  ext <.ext>      Filter events by file extension", green.Render("filter")))
	b.WriteString(fmt.Sprintf("\n  %s  type <kind>     Filter by type: change, clear, error", green.Render("filter")))
	b.WriteString(fmt.Sprintf("\n  %s  clear           Remove all active filters", green.Render("filter")))
	b.WriteString(fmt.Sprintf("\n  %s       Clear the event log", green.Render("clear")))
	b.WriteString(fmt.Sprintf("\n  %s        Copy the last error, clear output, or event", green.Render("copy")))
	b.WriteString(fmt.Sprintf("\n  %s       Pause/resume event log updates", green.Render("pause")))
	b.WriteString(fmt.Sprintf("\n  %s on|off  Toggle linting for this session", green.Render("lint")))
	b.WriteString(fmt.Sprintf("\n  %s on|off  Toggle Twig debug mode via drush", green.Render("twig:debug")))
	b.WriteString(fmt.Sprintf("\n  %s       Show this help", green.Render("help")))
	b.WriteString(fmt.Sprintf("\n  %s        Stop the watcher and exit", green.Render("stop")))
	b.WriteString(fmt.Sprintf("\n  %s        Open GitHub star page", green.Render("star")))
	b.WriteString(fmt.Sprintf("\n  %s     Permanently dismiss star banner", green.Render("dismiss")))
	b.WriteString(fmt.Sprintf("\n  %s        Toggle Drupal logo side panel", green.Render("logo")))
	b.WriteString(fmt.Sprintf("\n  %s    Toggle PowerMode visual effects", green.Render("powermode")))
	b.WriteString("\n" + dim.Render("  Keys"))
	b.WriteString("\n" + dim.Render("  ───────────────────────────────────"))
	b.WriteString(fmt.Sprintf("\n  %s    Quit", dim.Render("ctrl+c / ctrl+d")))
	b.WriteString(fmt.Sprintf("\n  %s   Page up/down in event log", dim.Render("pgup / pgdn")))
	b.WriteString(fmt.Sprintf("\n  %s    Scroll to top (empty input)", dim.Render("home")))
	b.WriteString(fmt.Sprintf("\n  %s   Toggle auto-scroll (empty input)", dim.Render("end")))
	b.WriteString(fmt.Sprintf("\n  %s         Toggle this help (empty input) / Esc", dim.Render("?")))
	b.WriteString(fmt.Sprintf("\n  %s    Navigate command history", dim.Render("↑ / ↓")))
	b.WriteString(fmt.Sprintf("\n  %s         Mouse wheel to scroll", dim.Render("scroll")))
	b.WriteString(fmt.Sprintf("\n  %s Tab   Complete commands / site names", dim.Render("tab")))
	b.WriteString(fmt.Sprintf("\n  %s  Insert  File system path scan completion", dim.Render("insert")))
	b.WriteString(fmt.Sprintf("\n  %s Delete  Cancel pending completions", dim.Render("delete")))
	b.WriteString(fmt.Sprintf("\n  %s   F2     Open extension filter panel", dim.Render("f2")))
	b.WriteString(fmt.Sprintf("\n  %s   r      Context-aware training suggestion (empty input)", dim.Render("r")))
	b.WriteString(fmt.Sprintf("\n  %s   p      Pause/resume the event log (empty input)", dim.Render("p")))
	b.WriteString(fmt.Sprintf("\n  %s   F4     Toggle PowerMode effects", dim.Render("f4")))
	b.WriteString(fmt.Sprintf("\n  %s Ctrl+X   Disable Xdebug if detected", dim.Render("ctrl+x")))
	b.WriteString("\n\n" + dim.Render("  Press ? or Esc to close help"))
	return b.String()
}

func (m *Model) View() tea.View {
	v := tea.NewView(m.renderView())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m *Model) renderView() string {
	borderColor := m.powerMode.BorderColor()
	if m.powerMode.Level() > 0 || m.powerMode.Cooling() {
		statusStyle = statusStyle.BorderForeground(borderColor)
		if m.powerMode.PulseFrames()%2 == 0 {
			eventsStyle = eventsStyle.BorderForeground(borderColor)
			logoStyle = logoStyle.BorderForeground(borderColor)
		} else {
			eventsStyle = eventsStyle.BorderForeground(lipgloss.Color("33"))
			logoStyle = logoStyle.BorderForeground(lipgloss.Color("33"))
		}
	} else {
		statusStyle = statusStyle.BorderForeground(lipgloss.Color("62"))
		eventsStyle = eventsStyle.BorderForeground(lipgloss.Color("33"))
		logoStyle = logoStyle.BorderForeground(lipgloss.Color("39"))
	}
	status := statusStyle.Render(m.renderStatus())

	if m.showHelp {
		content := helpStyle.Render(m.renderHelp())
		return lipgloss.JoinVertical(lipgloss.Left, status, content)
	}

	if m.filterPanelOpen {
		panel := m.renderFilterPanel()
		return lipgloss.JoinVertical(lipgloss.Left, status, panel)
	}

	eventsContent := m.viewport.View()
	var middle string
	if m.showLogo && m.logoW > 0 {
		logoContentH := m.viewport.Height()
		logoPanel := logoStyle.Render(m.logo.Render(m.logoW-4, logoContentH))
		eventsBox := eventsStyle.Render(eventsContent)
		middle = lipgloss.JoinHorizontal(lipgloss.Top, eventsBox, logoPanel)
	} else {
		middle = eventsStyle.Render(eventsContent)
	}

	input := cmdStyle.Render(m.renderInput())

	parts := []string{status, middle}
	if m.showStar {
		parts = append(parts, starStyle.Render(m.renderStarBanner()))
	}
	if m.xdebugActive {
		parts = append(parts, xdebugStyle.Render(m.renderXdebugBanner()))
	}
	parts = append(parts, input)

	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m *Model) renderXdebugBanner() string {
	return fmt.Sprintf("⚠ Xdebug is active — performance may be degraded  %s", dim.Render("[Ctrl+X to disable]"))
}

func (m *Model) renderFilterPanel() string {
	var b strings.Builder
	b.WriteString(bold.Render("  Filter by extension"))
	b.WriteString("\n" + dim.Render("  ───────────────────────────────────"))
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("\n  %s", dim.Render("Type an extension like .php, .twig, .yml (empty clears ext filter)")))
	b.WriteString("\n  " + dim.Render("Press Enter to apply, Esc to cancel"))
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("\n  %s", m.filterInput.View()))
	if m.hasActiveFilters() {
		b.WriteString("\n\n  " + dim.Render("Active filters:"))
		if m.siteFilter != "" {
			b.WriteString(fmt.Sprintf("\n    site: %s", cyan.Render(m.siteFilter)))
		}
		if m.extFilter != "" {
			b.WriteString(fmt.Sprintf("\n    ext:  %s", cyan.Render(m.extFilter)))
		}
		if m.typeFilter != "" {
			b.WriteString(fmt.Sprintf("\n    type: %s", cyan.Render(m.typeFilter)))
		}
	}
	return b.String()
}
