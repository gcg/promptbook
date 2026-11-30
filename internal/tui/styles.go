package tui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promtbook/internal/model"
)

const splitPaneBreakpoint = 110

var (
	styleHeader      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).Padding(0, 1)
	styleSection     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("245"))
	styleRow         = lipgloss.NewStyle().Padding(0, 1)
	styleRowSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("238")).Padding(0, 1)
	styleRowDone     = lipgloss.NewStyle().Foreground(lipgloss.Color("243")).Padding(0, 1)
	styleMuted       = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleAccent      = lipgloss.NewStyle().Foreground(lipgloss.Color("81")).Bold(true)
	styleDanger      = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
	stylePane        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("238")).Padding(0, 1)
	stylePaneFocused = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("62")).Padding(0, 1)
	styleFooter      = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Padding(0, 1)
)

func priorityBadge(p model.Priority) string {
	switch p {
	case model.PriorityHigh:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true).Render("[high]")
	case model.PriorityLow:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("75")).Render("[low]")
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render("[normal]")
	}
}
