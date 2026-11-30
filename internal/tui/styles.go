package tui

import (
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promtbook/internal/model"
)

const splitPaneBreakpoint = 110

var (
	styleHeader      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#F8FAFC"}).Background(lipgloss.AdaptiveColor{Light: "#4F46E5", Dark: "#5B5FEF"}).Padding(0, 1)
	styleSection     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#475569", Dark: "#94A3B8"})
	styleRow         = lipgloss.NewStyle().Padding(0, 1)
	styleRowSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#F8FAFC"}).Background(lipgloss.AdaptiveColor{Light: "#E2E8F0", Dark: "#334155"}).Padding(0, 1)
	styleRowDone     = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#64748B"}).Padding(0, 1)
	styleMuted       = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#94A3B8"})
	styleAccent      = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#38BDF8"}).Bold(true)
	styleDanger      = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#FB7185"}).Bold(true)
	stylePane        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#475569"}).Padding(0, 1)
	stylePaneFocused = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.AdaptiveColor{Light: "#4F46E5", Dark: "#818CF8"}).Padding(0, 1)
	styleFooter      = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#475569", Dark: "#94A3B8"}).Padding(0, 1)

	stylePriorityHigh   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#FB7185"}).Bold(true)
	stylePriorityNormal = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"})
	stylePriorityLow    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#60A5FA"})

	styleMDSyntax     = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#94A3B8", Dark: "#64748B"})
	styleMDHeading    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#4F46E5", Dark: "#818CF8"})
	styleMDBold       = lipgloss.NewStyle().Bold(true)
	styleMDItalic     = lipgloss.NewStyle().Italic(true)
	styleMDBoldItalic = lipgloss.NewStyle().Bold(true).Italic(true)
	styleMDCode       = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"})
	styleMDQuote      = lipgloss.NewStyle().Italic(true).Foreground(lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#94A3B8"})
	styleMDBullet     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#38BDF8"})
	styleMDLink       = lipgloss.NewStyle().Underline(true).Foreground(lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#38BDF8"})
)

func markdownStyleName() string {
	if lipgloss.HasDarkBackground() {
		return "dark"
	}
	return "light"
}

func priorityBadge(p model.Priority) string {
	switch p {
	case model.PriorityHigh:
		return stylePriorityHigh.Render("[high]")
	case model.PriorityLow:
		return stylePriorityLow.Render("[low]")
	default:
		return stylePriorityNormal.Render("[normal]")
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
		return styleMuted.Render("today " + dl.Format("15:04"))
	case dy == ty && dm == tm && dd == td:
		return styleMuted.Render("tmrw " + dl.Format("15:04"))
	default:
		return styleMuted.Render(dl.Format("01-02 15:04"))
	}
}
