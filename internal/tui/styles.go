package tui

import (
	"fmt"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promtbook/internal/model"
)

const (
	splitPaneBreakpoint = 110
	minTermWidth        = 40
	minTermHeight       = 10
)

var (
	// Terminal-native ANSI 0-15 palette so Promptbook inherits the user's
	// terminal/tmux colorscheme automatically on both dark and light themes.
	styleAccent        = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true)
	styleCyan          = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styleSuccess       = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleWarn          = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleDanger        = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	styleMuted         = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleSection       = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Bold(true)
	styleBorder        = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleBorderFocused = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))

	styleRow         = lipgloss.NewStyle()
	styleRowSelected = lipgloss.NewStyle().Bold(true)
	styleRowDone     = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Faint(true)
	styleFooter      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleFooterKey   = lipgloss.NewStyle().Bold(true)

	stylePriorityHigh   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	stylePriorityNormal = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	stylePriorityLow    = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))

	styleMDSyntax     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleMDHeading    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("4"))
	styleMDBold       = lipgloss.NewStyle().Bold(true)
	styleMDItalic     = lipgloss.NewStyle().Italic(true)
	styleMDBoldItalic = lipgloss.NewStyle().Bold(true).Italic(true)
	styleMDCode       = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleMDQuote      = lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("8"))
	styleMDBullet     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	styleMDLink       = lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Color("6"))
)

func markdownStyleName() string {
	if lipgloss.HasDarkBackground() {
		return "dark"
	}
	return "light"
}

func priorityDot(p model.Priority) string {
	switch p {
	case model.PriorityHigh:
		return stylePriorityHigh.Render("●")
	case model.PriorityLow:
		return stylePriorityLow.Render("●")
	default:
		return stylePriorityNormal.Render("●")
	}
}

func priorityLabel(p model.Priority) string {
	name := string(p)
	if name == "" {
		name = string(model.PriorityNormal)
	}
	return priorityDot(p) + " " + styleMuted.Render(name)
}

func priorityLegend(width int) string {
	switch {
	case width >= 90:
		return fmt.Sprintf("%s %s  %s %s  %s %s",
			priorityDot(model.PriorityHigh), styleMuted.Render("high"),
			priorityDot(model.PriorityNormal), styleMuted.Render("normal"),
			priorityDot(model.PriorityLow), styleMuted.Render("low"))
	case width >= 60:
		return fmt.Sprintf("%s %s %s %s %s %s",
			priorityDot(model.PriorityHigh), styleMuted.Render("hi"),
			priorityDot(model.PriorityNormal), styleMuted.Render("mid"),
			priorityDot(model.PriorityLow), styleMuted.Render("lo"))
	default:
		return ""
	}
}

func dueBadge(due *time.Time, status model.Status, now time.Time) string {
	if due == nil || status != model.StatusOpen {
		return ""
	}
	if due.Before(now) {
		return styleDanger.Render("OVERDUE")
	}
	dl, nl := due.Local(), now.Local()
	dy, dm, dd := dl.Date()
	ny, nm, nd := nl.Date()
	ty, tm, td := nl.AddDate(0, 0, 1).Date()
	switch {
	case dy == ny && dm == nm && dd == nd:
		return styleWarn.Render("today " + dl.Format("15:04"))
	case dy == ty && dm == tm && dd == td:
		return styleMuted.Render("tmrw " + dl.Format("15:04"))
	default:
		return styleMuted.Render(dl.Format("01-02 15:04"))
	}
}
