package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/glamour"
	"github.com/gcg/promtbook/internal/model"
)

type promptViewer struct {
	vp                         viewport.Model
	width, rendererWrap, lastW int
	renderer                   *glamour.TermRenderer
	rendererStyle              string
	lastID                     string
	lastUpdated                time.Time
	lastStyle                  string
	rendered                   bool
}

func (v *promptViewer) setSize(w, h int) {
	v.width, v.vp.Width, v.vp.Height = max(10, w), max(10, w), max(4, h)
}

func (v *promptViewer) setPrompt(p *model.Prompt) {
	var id string
	var updated time.Time
	if p != nil {
		id, updated = p.ID, p.UpdatedAt
	}
	style := markdownStyleName()
	if v.rendered && v.lastID == id && v.lastUpdated.Equal(updated) && v.lastW == v.width && v.lastStyle == style {
		return
	}
	v.lastID, v.lastUpdated, v.lastW, v.lastStyle, v.rendered = id, updated, v.width, style, true
	if p == nil {
		v.vp.SetContent(styleMuted.Render("No prompt selected."))
	} else {
		v.vp.SetContent(v.renderPrompt(*p))
	}
	v.vp.GotoTop()
}

func (v *promptViewer) renderPrompt(p model.Prompt) string {
	meta := []string{"id: " + p.ID}
	if p.Agent != "" {
		meta = append(meta, "agent: @"+p.Agent)
	}
	if p.Due != nil {
		meta = append(meta, "due: "+p.Due.Local().Format("2006-01-02 15:04"))
	}
	body := styleMuted.Render("(no description)") + "\n"
	if trimmed := strings.TrimSpace(p.Body); trimmed != "" {
		body = v.renderMarkdown(trimmed, max(20, v.width-2))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s %s\n%s\n\n%s\n%s\n",
		styleAccent.Render(p.Title), priorityBadge(p.Priority), styleMuted.Render("["+string(p.Status)+"]"),
		styleMuted.Render(strings.Join(meta, "  •  ")), body, styleSection.Render("ACTIVITY LOG"))
	if len(p.History) == 0 {
		b.WriteString(styleMuted.Render("  (no activity)") + "\n")
	}
	for _, h := range p.History {
		line := fmt.Sprintf("  %s  %-8s  %s", h.At.Local().Format("2006-01-02 15:04"), h.Actor, h.Action)
		if h.Detail != "" {
			line += " — " + h.Detail
		}
		b.WriteString(styleMuted.Render(line) + "\n")
	}
	return b.String()
}

func (v *promptViewer) renderMarkdown(md string, wrap int) string {
	style := markdownStyleName()
	if v.renderer == nil || v.rendererWrap != wrap || v.rendererStyle != style {
		v.renderer, _ = glamour.NewTermRenderer(glamour.WithStandardStyle(style), glamour.WithWordWrap(wrap))
		v.rendererWrap = wrap
		v.rendererStyle = style
	}
	if v.renderer != nil {
		if out, err := v.renderer.Render(md); err == nil {
			return strings.TrimRight(out, "\n") + "\n"
		}
	}
	return md + "\n"
}
