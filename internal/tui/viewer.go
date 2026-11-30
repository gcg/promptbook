package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/gcg/promtbook/internal/model"
)

type promptViewer struct {
	vp     viewport.Model
	styles styles
	width  int
}

func newPromptViewer(st styles) promptViewer {
	return promptViewer{vp: viewport.New(60, 20), styles: st, width: 60}
}

func (v *promptViewer) setSize(w, h int) {
	v.width = max(10, w)
	v.vp.Width, v.vp.Height = v.width, max(4, h)
}

func (v *promptViewer) setPrompt(p *model.Prompt) {
	if p == nil {
		v.vp.SetContent(v.styles.muted.Render("No prompt selected."))
	} else {
		v.vp.SetContent(v.renderPrompt(*p))
	}
	v.vp.GotoTop()
}

func (v *promptViewer) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	v.vp, cmd = v.vp.Update(msg)
	return cmd
}

func (v promptViewer) view() string { return v.vp.View() }

func (v promptViewer) renderPrompt(p model.Prompt) string {
	var b strings.Builder
	statusLabel := "[open]"
	if p.Status == model.StatusDone {
		statusLabel = "[done]"
	}
	fmt.Fprintf(&b, "%s  %s %s\n", v.styles.accent.Render(p.Title), v.styles.priorityBadge(p.Priority), v.styles.muted.Render(statusLabel))
	meta := []string{"id: " + p.ID}
	if p.Agent != "" {
		meta = append(meta, "agent: @"+p.Agent)
	}
	if p.Due != nil {
		meta = append(meta, "due: "+p.Due.Format("2006-01-02 15:04"))
	}
	b.WriteString(v.styles.muted.Render(strings.Join(meta, "  •  ")) + "\n\n")
	if body := strings.TrimSpace(p.Body); body == "" {
		b.WriteString(v.styles.muted.Render("(no description)") + "\n")
	} else {
		b.WriteString(renderMarkdown(body, v.width-2))
	}
	b.WriteString("\n" + v.styles.section.Render("ACTIVITY LOG") + "\n")
	if len(p.History) == 0 {
		b.WriteString(v.styles.muted.Render("  (no activity)") + "\n")
	}
	for _, h := range p.History {
		line := fmt.Sprintf("  %s  %-8s  %s", h.At.Format("2006-01-02 15:04"), h.Actor, h.Action)
		if h.Detail != "" {
			line += " — " + h.Detail
		}
		b.WriteString(v.styles.muted.Render(line) + "\n")
	}
	return b.String()
}

func renderMarkdown(md string, wrap int) string {
	if r, err := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(max(20, wrap))); err == nil {
		if out, err := r.Render(md); err == nil {
			return strings.TrimRight(out, "\n") + "\n"
		}
	}
	return md + "\n"
}
