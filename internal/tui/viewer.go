package tui

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/gcg/promptbook/internal/model"
)

var (
	glamourMu    sync.Mutex
	glamourCache = map[int]*glamour.TermRenderer{}
)

func getMarkdownRenderer(wrap int) *glamour.TermRenderer {
	glamourMu.Lock()
	defer glamourMu.Unlock()
	if r, ok := glamourCache[wrap]; ok {
		return r
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(defaultMarkdownStyle),
		glamour.WithChromaFormatter("terminal16"),
		glamour.WithWordWrap(wrap),
	)
	if err != nil {
		return nil
	}
	if len(glamourCache) >= 8 {
		clear(glamourCache)
	}
	glamourCache[wrap] = r
	return r
}

type promptViewer struct {
	vp             viewport.Model
	width          int
	lastW          int
	lastID         string
	lastUpdated    time.Time
	lastIssueState IssueState
	rendered       bool
	repo           string // default "owner/name" for bare #N links
}

func (v *promptViewer) setSize(w, h int) {
	v.width, v.vp.Width, v.vp.Height = max(10, w), max(10, w), max(4, h)
}

func (v *promptViewer) setPrompt(p *model.Prompt, issueState IssueState) {
	var id string
	var updated time.Time
	if p != nil {
		id, updated = p.ID, p.UpdatedAt
	}
	if v.rendered && v.lastID == id && v.lastUpdated.Equal(updated) && v.lastW == v.width && v.lastIssueState == issueState {
		return
	}
	sameItem := v.rendered && v.lastID == id
	v.lastID, v.lastUpdated, v.lastW, v.lastIssueState, v.rendered = id, updated, v.width, issueState, true
	if p == nil {
		v.vp.SetContent(styleMuted.Render("No prompt selected."))
	} else {
		v.vp.SetContent(v.renderPrompt(*p, issueState))
	}
	if !sameItem {
		v.vp.GotoTop()
	} else {
		v.vp.SetYOffset(v.vp.YOffset)
	}
}

func (v *promptViewer) scrollMeta(id string) string {
	if id == "" {
		return ""
	}
	if v.vp.TotalLineCount() > v.vp.Height {
		pct := int(math.Round(v.vp.ScrollPercent() * 100))
		return styleMuted.Render(fmt.Sprintf("%s · %d%%", id, pct))
	}
	return styleMuted.Render(id)
}

func (v *promptViewer) renderPrompt(p model.Prompt, issueState IssueState) string {
	now := time.Now()
	sep := styleMuted.Render("  ·  ")
	var statusChip string
	switch p.Status {
	case model.StatusDone:
		statusChip = styleSuccess.Render("✓ done")
	case model.StatusActive:
		statusChip = styleAccent.Render(planBookGlyph + " active")
	case model.StatusPending:
		statusChip = styleMuted.Render(planBookGlyph + " pending")
	default:
		statusChip = styleMuted.Render("○ open")
	}
	var chips []string
	if p.IsPlan() {
		chips = append(chips, styleAccent.Render("plan"))
	}
	chips = append(chips, priorityLabel(p.Priority))
	if p.Agent != "" {
		chips = append(chips, styleCyan.Render("@"+p.Agent))
	}
	if p.Due != nil {
		dueStr := "due: " + p.Due.Local().Format("2006-01-02 15:04")
		if p.IsOpen() && p.Due.Before(now) {
			chips = append(chips, styleDanger.Render(dueStr+" (OVERDUE)"))
		} else {
			chips = append(chips, styleWarn.Render(dueStr))
		}
	}
	chips = append(chips, statusChip)
	if ref := formatIssueRef(p.Issue); ref != "" {
		chip := hyperlink(strings.TrimSpace(p.Issue), styleCyan.Render(ref))
		switch issueState {
		case IssueStateOpen:
			chip += " " + styleSuccess.Render("(open)")
		case IssueStateClosed:
			chip += " " + styleMuted.Render("(closed)")
		}
		chips = append(chips, chip)
	}

	body := styleMuted.Render("(no description)") + "\n"
	if trimmed := strings.TrimSpace(p.Body); trimmed != "" {
		body = linkifyRefs(v.renderMarkdown(trimmed, max(16, v.width-1)), v.repo)
	}

	actHeader := styleSection.Render(fmt.Sprintf("ACTIVITY (%d)", len(p.History)))
	ruleW := max(0, v.width-lipgloss.Width(actHeader)-1)
	if ruleW > 0 {
		actHeader += " " + styleBorder.Render(strings.Repeat("─", ruleW))
	}

	var b strings.Builder
	if len(p.History) == 0 {
		b.WriteString(styleMuted.Render("  (no activity)") + "\n")
	}
	for _, h := range p.History {
		prefix := fmt.Sprintf("  %s  %-8s  %s", h.At.Local().Format("2006-01-02 15:04"), h.Actor, h.Action)
		if h.Detail == "" {
			for _, l := range wrapPlainLines(prefix, max(12, v.width)) {
				b.WriteString(styleMuted.Render(l) + "\n")
			}
			continue
		}
		single := prefix + " — " + h.Detail
		if !strings.Contains(h.Detail, "\n") && lipgloss.Width(single) <= v.width {
			b.WriteString(styleMuted.Render(single) + "\n")
			continue
		}
		b.WriteString(styleMuted.Render(prefix) + "\n")
		for _, l := range wrapPlainLines(h.Detail, max(12, v.width-4)) {
			b.WriteString(styleMuted.Render("    "+l) + "\n")
		}
	}
	return fmt.Sprintf("%s\n\n%s\n%s\n", strings.Join(chips, sep), body, actHeader) + linkifyRefs(b.String(), v.repo)
}

func wrapPlainLines(s string, width int) []string {
	if width <= 0 {
		return []string{s}
	}
	wrapped := ansi.Wordwrap(s, width, "")
	raw := strings.Split(wrapped, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if lipgloss.Width(line) <= width {
			out = append(out, line)
			continue
		}
		out = append(out, strings.Split(ansi.Hardwrap(line, width, true), "\n")...)
	}
	return out
}

func formatIssueRef(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) >= 4 && parts[2] == "issues" && parts[3] != "" {
		return parts[0] + "/" + parts[1] + "#" + parts[3]
	}
	return rawURL
}

func (v *promptViewer) renderMarkdown(md string, wrap int) string {
	if r := getMarkdownRenderer(wrap); r != nil {
		if out, err := r.Render(md); err == nil {
			return strings.TrimRight(out, "\n") + "\n"
		}
	}
	return md + "\n"
}
