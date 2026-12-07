package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promptbook/internal/model"
)

const (
	edTitle = iota
	edPriority
	edAgent
	edDue
	edBody
	edAutoFire
	edDispatchMode
	edFieldCount
)

var (
	agentPresets      = []string{"claude", "agy", "codex", "gemini", "cursor", "copilot", "opencode", "aider"}
	priorityCycle     = []model.Priority{model.PriorityLow, model.PriorityNormal, model.PriorityHigh}
	dispatchModeCycle = []model.DispatchMode{model.DispatchNew, model.DispatchReuse}
)

type EditorModel struct {
	editing              *model.Prompt
	title, agent, due    textinput.Model
	body                 textarea.Model
	priority             model.Priority
	autoFire             bool
	dispatchMode         model.DispatchMode
	errMsg, notice       string
	field, width, height int
	preview              bool
	viewer               promptViewer
}

func NewEditorModel(p *model.Prompt, width, height int) EditorModel {
	title, agent, due, body := textinput.New(), textinput.New(), textinput.New(), textarea.New()
	applyNativeTextInputStyles(&title)
	applyNativeTextInputStyles(&agent)
	applyNativeTextInputStyles(&due)
	applyNativeTextareaStyles(&body)
	title.Placeholder, title.CharLimit = "Prompt title", 200
	agent.Placeholder, agent.CharLimit = "any (type or ↓)", 64
	agent.ShowSuggestions = true
	agent.SetSuggestions(agentPresets)
	agent.KeyMap.AcceptSuggestion = key.NewBinding(key.WithKeys("right"))
	agent.KeyMap.NextSuggestion = key.NewBinding(key.WithKeys("down"))
	agent.KeyMap.PrevSuggestion = key.NewBinding(key.WithKeys("up"))
	due.Placeholder, due.CharLimit = "optional (+2h, +3d, tomorrow 9am, YYYY-MM-DD)", 64
	body.Placeholder, body.ShowLineNumbers = "Markdown body...", false
	e := EditorModel{title: title, agent: agent, due: due, body: body, priority: model.PriorityNormal, dispatchMode: model.DispatchNew, viewer: promptViewer{vp: viewport.New(60, 10), width: 60}}
	if p != nil {
		cp := *p
		e.editing = &cp
		e.title.SetValue(cp.Title)
		e.agent.SetValue(cp.Agent)
		e.body.SetValue(cp.Body)
		e.autoFire = cp.AutoFire
		e.dispatchMode = cp.EffectiveDispatchMode()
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
	inner, bodyW, bodyH := max(24, e.width-12), max(24, e.width-6), max(5, e.height-13)
	if e.width < 56 {
		bodyH = max(3, e.height-15)
	}
	agentW := inner
	if e.width >= 56 {
		agentW = max(16, e.width-38)
	}
	e.title.Width, e.agent.Width, e.due.Width = inner, agentW, inner
	e.body.SetWidth(bodyW)
	e.body.SetHeight(bodyH)
	e.viewer.setSize(bodyW, bodyH)
	if e.preview {
		e.viewer.vp.SetContent(e.viewer.renderMarkdown(e.body.Value(), max(20, e.width-6)))
	}
}

func (e *EditorModel) syncFocus() tea.Cmd {
	e.title.Blur()
	e.agent.Blur()
	e.due.Blur()
	e.body.Blur()
	switch e.field {
	case edTitle:
		return e.title.Focus()
	case edAgent:
		return e.agent.Focus()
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
				if errField == edBody {
					e.preview = false
				}
				return nil, false, e.syncFocus()
			}
			return nil, false, nil
		}
		return p, true, nil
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
		if k == "enter" {
			e.field = edPriority
			return nil, false, e.syncFocus()
		}
		e.title, cmd = e.title.Update(msg)
	case edPriority:
		if k == "enter" {
			e.field = edAgent
			return nil, false, e.syncFocus()
		} else if k == "right" || k == "l" || k == " " {
			e.priority = cycleStep(priorityCycle, e.priority, 1)
		} else if k == "left" || k == "h" {
			e.priority = cycleStep(priorityCycle, e.priority, -1)
		}
	case edAgent:
		if k == "enter" {
			if sug := e.agent.CurrentSuggestion(); sug != "" && !strings.EqualFold(e.agent.Value(), sug) {
				e.agent.SetValue(sug)
				e.agent.CursorEnd()
			}
			e.field = edDue
			return nil, false, e.syncFocus()
		}
		cmd = e.updateAgentInput(msg)
	case edDue:
		if k == "enter" {
			e.field = edBody
			return nil, false, e.syncFocus()
		}
		e.due, cmd = e.due.Update(msg)
	case edBody:
		e.body, cmd = e.body.Update(msg)
	case edAutoFire:
		if k == "enter" {
			e.field = edDispatchMode
			return nil, false, e.syncFocus()
		} else if k == "right" || k == "left" || k == "l" || k == "h" || k == " " {
			e.autoFire = !e.autoFire
		}
	case edDispatchMode:
		if k == "enter" {
			e.field = edTitle
			return nil, false, e.syncFocus()
		} else if k == "right" || k == "l" || k == " " {
			e.dispatchMode = cycleStep(dispatchModeCycle, e.dispatchMode, 1)
		} else if k == "left" || k == "h" {
			e.dispatchMode = cycleStep(dispatchModeCycle, e.dispatchMode, -1)
		}
	}
	return nil, false, cmd
}

// UpdateMsg forwards non-key Bubble Tea messages (such as cursor.BlinkMsg) to the focused input.
func (e *EditorModel) UpdateMsg(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch e.field {
	case edTitle:
		e.title, cmd = e.title.Update(msg)
	case edAgent:
		e.agent, cmd = e.agent.Update(msg)
	case edDue:
		e.due, cmd = e.due.Update(msg)
	case edBody:
		if !e.preview {
			e.body, cmd = e.body.Update(msg)
		}
	}
	return cmd
}

func (e *EditorModel) updateAgentInput(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	val := e.agent.Value()
	switch k {
	case "down", "up":
		if val == "" {
			if k == "down" {
				e.agent.SetValue(agentPresets[0])
			} else {
				e.agent.SetValue(agentPresets[len(agentPresets)-1])
			}
			e.agent.CursorEnd()
			return nil
		}
		if idx := slices.Index(agentPresets, strings.ToLower(val)); idx >= 0 && len(e.agent.MatchedSuggestions()) <= 1 {
			step := 1
			if k == "up" {
				step = -1
			}
			next := (idx + step + len(agentPresets)) % len(agentPresets)
			e.agent.SetValue(agentPresets[next])
			e.agent.CursorEnd()
			return nil
		}
	}
	var cmd tea.Cmd
	e.agent, cmd = e.agent.Update(msg)
	return cmd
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
	agent := strings.TrimPrefix(strings.TrimSpace(e.agent.Value()), "@")
	if strings.EqualFold(agent, "any") {
		agent = ""
	}
	if e.editing != nil && due != nil && due.After(now) && (e.editing.Due == nil || !e.editing.Due.Equal(*due)) {
		p.ClearDispatched()
	}
	p.Priority, p.Agent, p.Due = e.priority, agent, due
	p.AutoFire = e.autoFire
	if e.dispatchMode == model.DispatchReuse {
		p.DispatchMode = model.DispatchReuse
	} else {
		p.DispatchMode = ""
	}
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
	metaRow := fmt.Sprintf("%s %s   %s %s", lbl(edPriority, "Priority"), priorityLabel(e.priority), lbl(edAgent, "Agent"), e.agent.View())
	if e.width < 56 {
		metaRow = fmt.Sprintf("%s %s\n%s %s", lbl(edPriority, "Priority"), priorityLabel(e.priority), lbl(edAgent, "Agent"), e.agent.View())
	}
	out := fmt.Sprintf("%s %s\n%s\n%s %s\n",
		lbl(edTitle, "Title"), e.title.View(), metaRow, lbl(edDue, "Due"), e.due.View())
	if e.notice != "" {
		out += styleAccent.Render("  "+e.notice) + "\n"
	}
	if e.errMsg != "" {
		out += styleDanger.Render("  Error: "+e.errMsg) + "\n"
	}
	if e.preview {
		out += styleSection.Render("PREVIEW") + "\n" + e.viewer.vp.View()
	} else {
		out += lbl(edBody, "Body") + "\n" + highlightMarkdownTextarea(e.body.View(), e.body.Value())
	}
	autoVal := styleMuted.Render("off")
	if e.autoFire {
		autoVal = styleSuccess.Render("on")
	}
	modeVal := styleAccent.Render(string(e.dispatchMode))
	dispatchRow := fmt.Sprintf("%s %s   %s %s", lbl(edAutoFire, "Auto-fire"), autoVal, lbl(edDispatchMode, "Dispatch"), modeVal)
	if e.width < 56 {
		dispatchRow = fmt.Sprintf("%s %s\n%s %s", lbl(edAutoFire, "Auto-fire"), autoVal, lbl(edDispatchMode, "Dispatch"), modeVal)
	}
	out += "\n" + dispatchRow
	title := styleAccent.Render("New Prompt")
	right := ""
	if e.editing != nil {
		title = styleAccent.Render("Edit Prompt")
		right = styleMuted.Render(e.editing.ID)
	}
	return renderTitledPane(title, right, out, max(36, e.width), max(12, e.height-1), true)
}
