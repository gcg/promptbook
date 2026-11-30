package tui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promtbook/internal/model"
)

const splitPaneBreakpoint = 110

type styles struct {
	header, section, row, rowSelected, rowDone, muted, accent, danger lipgloss.Style
	badgeHigh, badgeNormal, badgeLow, pane, paneFocused, footer       lipgloss.Style
}

func defaultStyles() styles {
	type c = lipgloss.Color
	s := lipgloss.NewStyle
	return styles{
		header:      s().Bold(true).Foreground(c("230")).Background(c("62")).Padding(0, 1),
		section:     s().Bold(true).Foreground(c("245")).MarginTop(1),
		row:         s().Padding(0, 1),
		rowSelected: s().Bold(true).Foreground(c("230")).Background(c("238")).Padding(0, 1),
		rowDone:     s().Foreground(c("243")).Padding(0, 1),
		muted:       s().Foreground(c("244")),
		accent:      s().Foreground(c("81")).Bold(true),
		danger:      s().Foreground(c("203")).Bold(true),
		badgeHigh:   s().Foreground(c("203")).Bold(true),
		badgeNormal: s().Foreground(c("214")),
		badgeLow:    s().Foreground(c("75")),
		pane:        s().Border(lipgloss.RoundedBorder()).BorderForeground(c("238")).Padding(0, 1),
		paneFocused: s().Border(lipgloss.RoundedBorder()).BorderForeground(c("62")).Padding(0, 1),
		footer:      s().Foreground(c("245")).Padding(0, 1),
	}
}

func (s styles) priorityBadge(p model.Priority) string {
	switch p {
	case model.PriorityHigh:
		return s.badgeHigh.Render("[high]")
	case model.PriorityLow:
		return s.badgeLow.Render("[low]")
	default:
		return s.badgeNormal.Render("[normal]")
	}
}
