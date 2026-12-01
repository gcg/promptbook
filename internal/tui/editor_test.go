package tui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/tui"
)

func typeText(t *testing.T, m tui.Model, s string) tui.Model {
	t.Helper()
	for _, r := range s {
		if r == '\n' {
			m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		} else {
			m = updateModel(t, m, keyRune(r))
		}
	}
	return m
}

func TestEditorCreateAndPreviewToggle(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	// Open new prompt editor with 'n'.
	m = updateModel(t, m, keyRune('n'))
	if !m.InEditor() {
		t.Fatalf("expected InEditor() == true after pressing 'n'")
	}

	// Title
	m = typeText(t, m, "Ship release checklist")
	// Tab -> Priority (normal -> high)
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyRight})
	// Tab -> Agent (type prefix 'cl' and autocomplete 'claude' with right arrow)
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = typeText(t, m, "cl")
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyRight})
	// Tab -> Due
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = typeText(t, m, "+2d")
	// Tab -> Body
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = typeText(t, m, "## Release\n\n- verify tests")

	// Toggle live Glamour preview with Ctrl+P.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlP})
	previewView := stripANSI(m.View())
	if !strings.Contains(previewView, "PREVIEW") || !strings.Contains(previewView, "Release") || !strings.Contains(previewView, "verify tests") {
		t.Fatalf("expected Glamour preview with heading and list item, got:\n%s", previewView)
	}

	// Save with Ctrl+S.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.InEditor() {
		t.Fatalf("expected InEditor() == false after Ctrl+S save, view:\n%s", stripANSI(m.View()))
	}

	prompts, warns := st.List()
	if len(warns) > 0 || len(prompts) != 1 {
		t.Fatalf("expected 1 saved prompt (warns=%v), got %d", warns, len(prompts))
	}
	p := prompts[0]
	if p.Title != "Ship release checklist" || p.Priority != model.PriorityHigh || p.Agent != "claude" || p.Due == nil {
		t.Fatalf("unexpected saved prompt fields: %+v", p)
	}
	if !strings.Contains(p.Body, "## Release") || !strings.Contains(p.Body, "- verify tests") {
		t.Fatalf("unexpected saved body: %q", p.Body)
	}
	if len(p.History) == 0 || p.History[0].Actor != "user" || p.History[0].Action != "created" {
		t.Fatalf("expected created history entry by user, got %+v", p.History)
	}
}

func TestEditorInvalidDueShowsInlineError(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	m = updateModel(t, m, keyRune('n'))
	m = typeText(t, m, "Invalid due task")
	// Tab past priority and agent to due.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = typeText(t, m, "not-a-date")
	// Tab to body and enter content that must not be lost.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = typeText(t, m, "Keep this body intact")

	// Attempt save with Ctrl+S.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if !m.InEditor() {
		t.Fatalf("expected editor to remain open on invalid due date")
	}
	view := stripANSI(m.View())
	if !strings.Contains(strings.ToLower(view), "invalid due") {
		t.Fatalf("expected inline due validation error, got:\n%s", view)
	}
	if !strings.Contains(view, "Keep this body intact") {
		t.Fatalf("expected body to be preserved after validation error, got:\n%s", view)
	}
	prompts, _ := st.List()
	if len(prompts) != 0 {
		t.Fatalf("expected no prompt saved on invalid due, got %d", len(prompts))
	}
}

func TestEditorErrorFocusesInvalidFieldEvenInPreview(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	m = updateModel(t, m, keyRune('n'))
	m = typeText(t, m, "Deploy check")
	// Tab to due and enter an invalid value.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = typeText(t, m, "bad")
	// Toggle preview on, then attempt save.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlP})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if !m.InEditor() {
		t.Fatalf("expected editor to remain open on invalid due")
	}

	// Due field must now be focused and editable despite preview being active.
	for range len("bad") {
		m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyBackspace})
	}
	m = typeText(t, m, "tomorrow 9am")
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.InEditor() {
		t.Fatalf("expected editor to save after fixing due to 'tomorrow 9am', view:\n%s", stripANSI(m.View()))
	}

	prompts, warns := st.List()
	if len(warns) > 0 || len(prompts) != 1 || prompts[0].Due == nil {
		t.Fatalf("expected 1 saved prompt with due date, got prompts=%d warns=%v", len(prompts), warns)
	}
	dueLocal := prompts[0].Due.Local()
	if dueLocal.Hour() != 9 || dueLocal.Minute() != 0 {
		t.Fatalf("expected due at 09:00 local, got %v", dueLocal)
	}
}

func TestEditorEmptyTitleErrorFocusesTitle(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	m = updateModel(t, m, keyRune('n'))
	// Move to body without entering a title.
	for range 4 {
		m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	}
	m = typeText(t, m, "Body text")
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if !m.InEditor() {
		t.Fatalf("expected editor to remain open when title is empty")
	}

	// Title must now be focused; typing immediately fills title and allows save.
	m = typeText(t, m, "Recovered title")
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.InEditor() {
		t.Fatalf("expected save to succeed after typing title, view:\n%s", stripANSI(m.View()))
	}
	prompts, _ := st.List()
	if len(prompts) != 1 || prompts[0].Title != "Recovered title" {
		t.Fatalf("expected saved prompt with title 'Recovered title', got %+v", prompts)
	}
}

func TestEditorEditExistingAndCustomAgent(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	existing := model.NewPrompt("ed0001", "Original title", "Original body", "user", now)
	st, loc := setupTestStore(t, existing)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	// Press 'e' to edit selected prompt.
	m = updateModel(t, m, keyRune('e'))
	if !m.InEditor() {
		t.Fatalf("expected InEditor() == true after pressing 'e'")
	}

	// Tab to agent (Title -> Priority -> Agent) and type custom agent directly.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = typeText(t, m, "my-custom-agent")

	// Save with Ctrl+S.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.InEditor() {
		t.Fatalf("expected InEditor() == false after saving edit")
	}

	saved, err := st.Get("ed0001")
	if err != nil {
		t.Fatalf("st.Get: %v", err)
	}
	if saved.Agent != "my-custom-agent" {
		t.Fatalf("expected agent my-custom-agent, got %q", saved.Agent)
	}
	last := saved.History[len(saved.History)-1]
	if last.Actor != "user" || last.Action != "updated" {
		t.Fatalf("expected updated history entry by user, got %+v", last)
	}
}

func TestEditorPreservesDueInstantAndScrollsPreview(t *testing.T) {
	origLocal := time.Local
	time.Local = time.FixedZone("TEST+03", 3*3600)
	t.Cleanup(func() { time.Local = origLocal })

	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	origDue := time.Date(2026, 12, 15, 14, 30, 0, 0, time.UTC)
	var bodyLines []string
	for i := 1; i <= 30; i++ {
		bodyLines = append(bodyLines, fmt.Sprintf("- Preview line %02d", i))
	}
	p := model.NewPrompt("tz0001", "UTC due task", strings.Join(bodyLines, "\n"), "user", now)
	p.Due = &origDue

	st, loc := setupTestStore(t, p)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 90, Height: 20})

	// Open editor on existing prompt and toggle Ctrl+P preview.
	m = updateModel(t, m, keyRune('e'))
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlP})
	topView := stripANSI(m.View())
	if !strings.Contains(topView, "Preview line 01") || strings.Contains(topView, "Preview line 30") {
		t.Fatalf("expected viewport to show top of preview initially, got:\n%s", topView)
	}

	// Scroll down in preview viewport and verify lower content becomes visible.
	for range 25 {
		m = updateModel(t, m, keyRune('j'))
	}
	scrolledView := stripANSI(m.View())
	if !strings.Contains(scrolledView, "Preview line 30") {
		t.Fatalf("expected Preview line 30 after scrolling preview viewport, got:\n%s", scrolledView)
	}

	// Save without modifying due; exact UTC instant must be preserved.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	saved, err := st.Get("tz0001")
	if err != nil {
		t.Fatalf("st.Get: %v", err)
	}
	if saved.Due == nil || !saved.Due.Equal(origDue) {
		t.Fatalf("expected due instant %v preserved, got %v", origDue, saved.Due)
	}
}

func TestEditorAgentAutocompleteInShortTerminal(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	// Short terminal height where a vertical dropdown would clip the top of the editor.
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 80, Height: 16})

	m = updateModel(t, m, keyRune('n'))
	m = typeText(t, m, "Compact terminal task")
	// Tab -> Priority -> Agent
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})

	// Down cycles presets directly without opening a tall popup: claude -> agy.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyDown})
	view := stripANSI(m.View())
	if !strings.Contains(view, "Title:") || !strings.Contains(view, "agy") {
		t.Fatalf("expected Title and inline agent 'agy' both visible in short terminal, got:\n%s", view)
	}

	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.InEditor() {
		t.Fatalf("expected editor to save, view:\n%s", stripANSI(m.View()))
	}
	prompts, _ := st.List()
	if len(prompts) != 1 || prompts[0].Agent != "agy" {
		t.Fatalf("expected saved prompt with agent 'agy', got %+v", prompts)
	}
}

func TestEditorEnterAdvancesFieldsAndNewlinesInBody(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	m = updateModel(t, m, keyRune('n'))
	// Title -> Enter -> Priority
	m = typeText(t, m, "Quick entry task")
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	// Priority (bump to high with Space) -> Enter -> Agent
	m = updateModel(t, m, keyRune(' '))
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	// Agent (type prefix 'cl', Enter accepts 'claude' and advances to Due)
	m = typeText(t, m, "cl")
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	// Due -> Enter -> Body
	m = typeText(t, m, "tomorrow 9am")
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	// Body: Enter inserts newlines as usual
	m = typeText(t, m, "Line 1\nLine 2")

	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.InEditor() {
		t.Fatalf("expected save to succeed, view:\n%s", stripANSI(m.View()))
	}

	prompts, warns := st.List()
	if len(warns) > 0 || len(prompts) != 1 {
		t.Fatalf("expected 1 saved prompt (warns=%v), got %d", warns, len(prompts))
	}
	p := prompts[0]
	if p.Title != "Quick entry task" || p.Priority != model.PriorityHigh || p.Agent != "claude" || p.Due == nil {
		t.Fatalf("unexpected saved fields: %+v", p)
	}
	if p.Body != "Line 1\nLine 2" {
		t.Fatalf("expected multiline body preserved, got %q", p.Body)
	}
}

func TestCursorBlinkMessagesForwardedInSearchAndEditor(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	// Enter search mode; Update returns initial blink cmd.
	next, blinkCmd := m.Update(keyRune('/'))
	m = next.(tui.Model)
	if blinkCmd == nil {
		t.Fatalf("expected non-nil blink cmd when entering search mode")
	}
	_, nextBlink := m.Update(blinkCmd())
	if nextBlink == nil {
		t.Fatalf("expected search mode to forward cursor.BlinkMsg and schedule next blink")
	}

	// Exit search and enter editor mode.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	next, blinkCmd = m.Update(keyRune('n'))
	m = next.(tui.Model)
	if blinkCmd == nil {
		t.Fatalf("expected non-nil blink cmd when entering editor mode")
	}
	_, nextBlink = m.Update(blinkCmd())
	if nextBlink == nil {
		t.Fatalf("expected editor mode to forward cursor.BlinkMsg and schedule next blink")
	}
}
