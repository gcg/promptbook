package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promptbook/internal/model"
	"github.com/muesli/termenv"
)

func TestMarkdownUsesNativeANSIPalette(t *testing.T) {
	cfg := markdownStyleConfig()
	if cfg.Document.Color != nil {
		t.Fatalf("expected Document.Color to be nil (inherit terminal default fg), got %q", *cfg.Document.Color)
	}

	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	body := "## Context\n\nPlain body text with `inline code` and a [link](https://example.com).\n\n1. First item\n2. Second item\n\n```go\nmu.Lock()\ndefer mu.Unlock()\n```"
	p := model.NewPrompt("thm001", "Theme test", body, "user", now)

	v := promptViewer{vp: viewport.New(60, 20), width: 60}
	out := v.renderMarkdown(body, 60)

	for _, forbidden := range []string{"\x1b[38;5;", "\x1b[48;5;", "\x1b[38;2;", "\x1b[48;2;"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("rendered markdown must only use terminal-native ANSI 0-15 colors, found %q in:\n%q", forbidden, out)
		}
	}
	if !strings.Contains(out, "Plain body text") || !strings.Contains(out, "inline code") || !strings.Contains(out, "mu") {
		t.Fatalf("expected rendered markdown to contain body text, inline code, and code block, got:\n%q", out)
	}

	// Output should be identical whether HasDarkBackground is true or false
	// (tmux often fails OSC 11 queries and defaults to dark).
	origDark := lipgloss.HasDarkBackground()
	t.Cleanup(func() { lipgloss.SetHasDarkBackground(origDark) })

	lipgloss.SetHasDarkBackground(true)
	v.setPrompt(&p, IssueStateUnknown)
	darkView := v.vp.View()

	lipgloss.SetHasDarkBackground(false)
	v.rendered = false
	v.setPrompt(&p, IssueStateUnknown)
	lightView := v.vp.View()

	if darkView != lightView {
		t.Fatalf("expected identical native ANSI output regardless of HasDarkBackground")
	}

	// Renderer should be cached and reused for the same wrap width.
	r1 := getMarkdownRenderer(60)
	r2 := getMarkdownRenderer(60)
	if r1 == nil || r1 != r2 {
		t.Fatalf("expected getMarkdownRenderer(60) to return cached renderer instance")
	}
}

func TestEditorUsesNativeANSIPaletteWithoutBackgroundFill(t *testing.T) {
	origProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(origProfile) })

	origDark := lipgloss.HasDarkBackground()
	t.Cleanup(func() { lipgloss.SetHasDarkBackground(origDark) })

	renderFor := func(dark bool, typed bool) string {
		lipgloss.SetHasDarkBackground(dark)
		ed := NewEditorModel(nil, 90, 24)
		// Tab 4 times: Title -> Priority -> Agent -> Due -> Body.
		for range 4 {
			ed.Update(tea.KeyMsg{Type: tea.KeyTab})
		}
		if typed {
			for _, r := range "# Heading\nBody text with `code`" {
				if r == '\n' {
					ed.Update(tea.KeyMsg{Type: tea.KeyEnter})
				} else {
					ed.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
				}
			}
		}
		return ed.View()
	}

	// Neither empty body nor typed body should emit explicit background fills (e.g. ANSI 40 black)
	// or 256-color/truecolor escapes, on either dark or light terminal detection.
	forbidden := []string{"\x1b[40m", ";40m", "\x1b[48;5;", "\x1b[48;2;", "\x1b[38;5;", "\x1b[38;2;"}
	for _, typed := range []bool{false, true} {
		darkView := renderFor(true, typed)
		lightView := renderFor(false, typed)
		if !strings.Contains(darkView, "\x1b[") {
			t.Fatalf("expected ANSI escape sequences in rendered editor view (typed=%v)", typed)
		}
		if darkView != lightView {
			t.Fatalf("expected identical native ANSI editor output regardless of HasDarkBackground (typed=%v)", typed)
		}
		for _, seq := range forbidden {
			if strings.Contains(darkView, seq) {
				t.Fatalf("editor view (typed=%v) must not emit %q, got:\n%q", typed, seq, darkView)
			}
		}
	}
}
