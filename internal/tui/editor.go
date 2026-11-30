package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promtbook/internal/model"
)

const (
	edTitle = iota
	edPriority
	edAgent
	edDue
	edBody
	edFieldCount
)

var (
	agentPresets  = []string{"any", "claude", "agy", "codex", "gemini", "cursor", "copilot", "opencode", "aider", "custom"}
	priorityCycle = []model.Priority{model.PriorityLow, model.PriorityNormal, model.PriorityHigh}
)

type EditorModel struct {
	editing                        *model.Prompt
	title, due, customAg           textinput.Model
	body                           textarea.Model
	priority                       model.Priority
	agent, errMsg, notice          string
	field, agentIdx, width, height int
	agentOpen, customMode, preview bool
	viewer                         promptViewer
}

func NewEditorModel(p *model.Prompt, width, height int) EditorModel {
	title, due, custom, body := textinput.New(), textinput.New(), textinput.New(), textarea.New()
	title.Placeholder, title.CharLimit = "Prompt title", 200
	due.Placeholder, due.CharLimit = "optional (+2h, +3d, tomorrow 9am, YYYY-MM-DD)", 64
	custom.Placeholder, custom.CharLimit = "custom agent name", 64
	body.Placeholder, body.ShowLineNumbers = "Markdown body...", false
	e := EditorModel{title: title, due: due, customAg: custom, body: body, priority: model.PriorityNormal, viewer: promptViewer{vp: viewport.New(60, 10), width: 60}}
	if p != nil {
		cp := *p
		e.editing, e.agent = &cp, cp.Agent
		e.title.SetValue(cp.Title)
		e.body.SetValue(cp.Body)
		if cp.Priority != "" {
			e.priority = cp.Priority
		}
		if cp.Due != nil {
			e.due.SetValue(cp.Due.Local().Format("2006-01-02 15:04"))
		}
	}
	e.SetSize(width, height)
	e.syncFocus()
	return e
}

func (e *EditorModel) SetSize(w, h int) {
	e.width, e.height = max(40, w), max(16, h)
	inner, bodyW, bodyH := max(24, e.width-12), max(24, e.width-6), max(5, e.height-12)
	e.title.Width, e.due.Width, e.customAg.Width = inner, inner, min(32, inner)
	e.body.SetWidth(bodyW)
	e.body.SetHeight(bodyH)
	e.viewer.setSize(bodyW, bodyH)
	if e.preview {
		e.viewer.vp.SetContent(e.viewer.renderMarkdown(e.body.Value(), max(20, e.width-6)))
	}
}

func (e *EditorModel) syncFocus() tea.Cmd {
	e.title.Blur()
	e.due.Blur()
	e.body.Blur()
	switch e.field {
	case edTitle:
		return e.title.Focus()
	case edDue:
		return e.due.Focus()
	case edBody:
		return e.body.Focus()
	}
	return nil
}

func (e *EditorModel) Update(msg tea.KeyMsg) (*model.Prompt, bool, tea.Cmd) {
	k := msg.String()
	e.errMsg = ""
	switch {
	case k == "ctrl+p":
		if e.preview = !e.preview; e.preview {
			e.viewer.vp.SetContent(e.viewer.renderMarkdown(e.body.Value(), max(20, e.width-6)))
			e.viewer.vp.GotoTop()
			e.field = edBody
		}
		return nil, false, e.syncFocus()
	case k == "ctrl+s":
		p, errField, err := e.buildPrompt()
		if err != nil {
			e.errMsg = err.Error()
			if errField >= 0 {
				e.field = errField
				e.agentOpen, e.customMode = false, false
				if errField == edBody {
					e.preview = false
				}
				return nil, false, e.syncFocus()
			}
			return nil, false, nil
		}
		return p, true, nil
	case e.agentOpen:
		return nil, false, e.updateAgentPopup(msg)
	case k == "esc":
		return nil, true, nil
	case k == "tab" || k == "shift+tab":
		e.field = (e.field + map[string]int{"tab": 1, "shift+tab": edFieldCount - 1}[k]) % edFieldCount
		return nil, false, e.syncFocus()
	case e.preview && e.field == edBody:
		var cmd tea.Cmd
		e.viewer.vp, cmd = e.viewer.vp.Update(msg)
		return nil, false, cmd
	}
	var cmd tea.Cmd
	switch e.field {
	case edTitle:
		e.title, cmd = e.title.Update(msg)
	case edPriority:
		if k == "right" || k == "l" || k == " " || k == "enter" {
			e.priority = cycleStep(priorityCycle, e.priority, 1)
		} else if k == "left" || k == "h" {
			e.priority = cycleStep(priorityCycle, e.priority, -1)
		}
	case edAgent:
		if k == "enter" || k == " " {
			e.agentOpen, e.agentIdx = true, max(0, slices.Index(agentPresets, e.agent))
			if e.agent != "" && slices.Index(agentPresets, e.agent) == -1 {
				e.agentIdx = len(agentPresets) - 1
			}
		}
	case edDue:
		e.due, cmd = e.due.Update(msg)
	case edBody:
		e.body, cmd = e.body.Update(msg)
	}
	return nil, false, cmd
}

func (e *EditorModel) updateAgentPopup(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	if e.customMode {
		if k == "esc" || k == "enter" {
			if k == "enter" {
				e.agent, e.agentOpen = strings.TrimSpace(e.customAg.Value()), false
			}
			e.customMode = false
			e.customAg.Blur()
			return nil
		}
		var cmd tea.Cmd
		e.customAg, cmd = e.customAg.Update(msg)
		return cmd
	}
	switch k {
	case "esc":
		e.agentOpen = false
	case "j", "down":
		e.agentIdx = (e.agentIdx + 1) % len(agentPresets)
	case "k", "up":
		e.agentIdx = (e.agentIdx + len(agentPresets) - 1) % len(agentPresets)
	case "enter", " ":
		if chosen := agentPresets[e.agentIdx]; chosen == "custom" {
			e.customMode = true
			e.customAg.SetValue(e.agent)
			e.customAg.Focus()
			return textinput.Blink
		} else {
			if chosen == "any" {
				chosen = ""
			}
			e.agent, e.agentOpen = chosen, false
		}
	}
	return nil
}

func (e *EditorModel) buildPrompt() (*model.Prompt, int, error) {
	title := strings.TrimSpace(e.title.Value())
	if title == "" {
		return nil, edTitle, errors.New("title is required")
	}
	var due *time.Time
	if raw := strings.TrimSpace(e.due.Value()); raw != "" {
		t, err := model.ParseDue(raw, time.Now())
		if err != nil {
			return nil, edDue, err
		}
		due = &t
	}
	now := time.Now().UTC()
	var p model.Prompt
	if e.editing == nil {
		p = model.NewPrompt("", title, e.body.Value(), "user", now)
	} else {
		p = *e.editing
		p.Title, p.Body = title, e.body.Value()
		p.AppendHistory("user", "updated", "", now)
	}
	p.Priority, p.Agent, p.Due = e.priority, strings.TrimSpace(e.agent), due
	return &p, -1, nil
}

func (e *EditorModel) checkExternalChange(prompts []model.Prompt) {
	if e.editing == nil {
		return
	}
	for _, p := range prompts {
		if p.ID != e.editing.ID {
			continue
		}
		if !p.UpdatedAt.Equal(e.editing.UpdatedAt) ||
			p.Title != e.editing.Title ||
			p.Body != e.editing.Body ||
			p.Status != e.editing.Status ||
			p.Priority != e.editing.Priority ||
			p.Agent != e.editing.Agent {
			e.notice = "Note: this prompt changed on disk — your unsaved edits are preserved"
		}
		return
	}
	e.notice = "Note: this prompt changed on disk (removed) — your unsaved edits are preserved"
}

func (e EditorModel) View() string {
	lbl := func(f int, name string) string { return focusMark(e.field == f) + " " + styleMuted.Render(name+":") }
	agentVal := "any"
	if e.agent != "" {
		agentVal = "@" + e.agent
	}
	out := fmt.Sprintf("%s %s\n%s %s   %s %s\n%s %s\n",
		lbl(edTitle, "Title"), e.title.View(), lbl(edPriority, "Priority"), priorityBadge(e.priority),
		lbl(edAgent, "Agent"), agentVal, lbl(edDue, "Due"), e.due.View())
	if e.notice != "" {
		out += styleAccent.Render("  "+e.notice) + "\n"
	}
	if e.errMsg != "" {
		out += styleDanger.Render("  Error: "+e.errMsg) + "\n"
	}
	if e.agentOpen {
		items := make([]string, len(agentPresets))
		for i, name := range agentPresets {
			if items[i] = "  " + name; i == e.agentIdx {
				items[i] = styleRowSelected.Render("> " + name)
			}
		}
		if e.customMode {
			items = append(items, e.customAg.View())
		}
		out += stylePaneFocused.Render(styleAccent.Render("Select Agent")+"\n"+strings.Join(items, "\n")) + "\n"
	}
	if e.preview {
		out += styleSection.Render("PREVIEW") + "\n" + e.viewer.vp.View()
	} else {
		out += lbl(edBody, "Body") + "\n" + e.body.View()
	}
	return stylePaneFocused.Width(max(36, e.width-2)).Render(out)
}
