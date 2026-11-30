package tui

import (
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promtbook/internal/model"
)

func TestAdaptiveThemeDarkAndLight(t *testing.T) {
	origDark := lipgloss.HasDarkBackground()
	t.Cleanup(func() { lipgloss.SetHasDarkBackground(origDark) })

	lipgloss.SetHasDarkBackground(true)
	if got := markdownStyleName(); got != "dark" {
		t.Fatalf("expected dark markdown style, got %q", got)
	}

	lipgloss.SetHasDarkBackground(false)
	if got := markdownStyleName(); got != "light" {
		t.Fatalf("expected light markdown style, got %q", got)
	}

	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	p := model.NewPrompt("thm001", "Theme test", "# Heading\n\nSome `inline code` text.", "user", now)

	v := promptViewer{vp: viewport.New(60, 20), width: 60}
	lipgloss.SetHasDarkBackground(true)
	v.setPrompt(&p)
	if v.rendererStyle != "dark" {
		t.Fatalf("expected viewer rendererStyle=dark, got %q", v.rendererStyle)
	}

	lipgloss.SetHasDarkBackground(false)
	v.setPrompt(&p)
	if v.rendererStyle != "light" {
		t.Fatalf("expected viewer rendererStyle=light after theme switch, got %q", v.rendererStyle)
	}
}
