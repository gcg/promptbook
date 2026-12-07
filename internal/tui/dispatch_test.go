package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promptbook/internal/dispatch"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
)

func testRexDispatcher(calls *int) *dispatch.Dispatcher {
	return dispatch.New(func(_ context.Context, _, _, _ string, _ ...string) (string, error) {
		*calls++
		return "[]", nil
	}, func(k string) string {
		if k == "REX_SESSION" {
			return "s1"
		}
		return ""
	})
}

func TestEditorDispatchFields(t *testing.T) {
	ed := NewEditorModel(nil, 100, 30)
	ed.title.SetValue("Scheduled task")
	ed.agent.SetValue("claude")

	// Tab to Auto-fire (field 5) and toggle on, then tab to DispatchMode (field 6) and switch to reuse.
	for range 5 {
		ed.Update(tea.KeyMsg{Type: tea.KeyTab})
	}
	ed.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	ed.Update(tea.KeyMsg{Type: tea.KeyTab})
	ed.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})

	saved, done, _ := ed.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if !done || saved == nil {
		t.Fatalf("expected save to succeed, got saved=%v done=%v err=%q", saved, done, ed.errMsg)
	}
	if !saved.AutoFire || saved.DispatchMode != model.DispatchReuse {
		t.Fatalf("expected AutoFire=true DispatchMode=reuse, got %+v", saved)
	}
	if !strings.Contains(ed.View(), "Auto-fire") || !strings.Contains(ed.View(), "Dispatch") {
		t.Fatalf("expected editor view to render dispatch controls")
	}

	// Narrow editor keeps Dispatch row visible.
	ed.SetSize(48, 18)
	if !strings.Contains(ed.View(), "Dispatch") {
		t.Fatalf("expected narrow editor view to show Dispatch control")
	}
}

func TestTUIManualDispatchAndAutoDueTick(t *testing.T) {
	ws := t.TempDir()
	st, err := store.Init(filepath.Join(ws, ".promptbook"), true)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	past := now.Add(-5 * time.Minute)

	pAuto := model.NewPrompt("aut001", "Auto task", "body", "user", now)
	pAuto.Agent, pAuto.Due, pAuto.AutoFire = "claude", &past, true
	pManual := model.NewPrompt("man001", "Manual task", "body", "user", now)
	pManual.Agent, pManual.Due, pManual.AutoFire = "agy", &past, false
	pDone := model.NewPrompt("don001", "Done task", "body", "user", now)
	pDone.Agent, pDone.Status = "claude", model.StatusDone
	for _, p := range []*model.Prompt{&pAuto, &pManual, &pDone} {
		if err := st.Save(p); err != nil {
			t.Fatalf("Save(%s): %v", p.ID, err)
		}
	}

	calls := 0
	m := NewModel(st, store.Location{StoreDir: filepath.Join(ws, ".promptbook"), WorkspaceDir: ws, Exists: true}).
		WithDispatcher(testRexDispatcher(&calls)).
		WithClock(func() time.Time { return now })
	m.dueTickInterval = time.Millisecond

	// DueTickMsg fires only aut001.
	nextModel, cmd := m.Update(DueTickMsg{At: now})
	m = nextModel.(Model)
	if cmd == nil {
		t.Fatalf("expected due tick cmd")
	}
	var drain func(tea.Cmd)
	drain = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, sub := range msg {
				drain(sub)
			}
		case DispatchResultMsg:
			nm, _ := m.Update(msg)
			m = nm.(Model)
		}
	}
	drain(cmd)
	if calls != 1 {
		t.Fatalf("expected 1 auto-dispatch call, got %d", calls)
	}
	if !strings.Contains(m.statusMsg, "Auto-dispatched [aut001]") {
		t.Fatalf("unexpected statusMsg: %q", m.statusMsg)
	}

	// Second DueTickMsg does not re-fire aut001.
	beforeCalls := calls
	nm, _ := m.Update(DueTickMsg{At: now.Add(30 * time.Second)})
	m = nm.(Model)
	if calls != beforeCalls {
		t.Fatalf("second due tick should not re-fire")
	}

	// Manual 'x' on man001 dispatches it.
	for i, p := range m.visible {
		if p.ID == "man001" {
			m.cursor = i
			break
		}
	}
	nm, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = nm.(Model)
	if cmd == nil {
		t.Fatalf("expected dispatch cmd on 'x'")
	}
	nm, _ = m.Update(cmd())
	m = nm.(Model)
	if !strings.Contains(m.statusMsg, "Dispatched [man001]") {
		t.Fatalf("unexpected manual dispatch status: %q", m.statusMsg)
	}

	// Manual 'x' on done prompt shows friendly notice instead of dispatching.
	for i, p := range m.visible {
		if p.ID == "don001" {
			m.cursor = i
			break
		}
	}
	nm, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = nm.(Model)
	if cmd != nil || !strings.Contains(m.statusMsg, "Reopen") {
		t.Fatalf("expected done prompt guard, got cmd=%v status=%q", cmd, m.statusMsg)
	}

	// Failed dispatch rolls back DispatchedAt on main loop.
	failDisp := dispatch.New(func(_ context.Context, _, _, _ string, _ ...string) (string, error) {
		return "", errors.New("rex down")
	}, func(k string) string {
		if k == "REX_SESSION" {
			return "s1"
		}
		return ""
	})
	pFail := model.NewPrompt("fl0001", "Fail task", "body", "user", now)
	pFail.Agent = "claude"
	if err := st.Save(&pFail); err != nil {
		t.Fatalf("Save(fl0001): %v", err)
	}
	m = m.WithDispatcher(failDisp)
	m.reload()
	for i, p := range m.visible {
		if p.ID == "fl0001" {
			m.cursor = i
			break
		}
	}
	nm, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = nm.(Model)
	nm, _ = m.Update(cmd())
	m = nm.(Model)
	if !strings.Contains(m.statusMsg, "dispatch failed") {
		t.Fatalf("expected failure status, got %q", m.statusMsg)
	}
	gotFail, _ := st.Get("fl0001")
	if gotFail.DispatchedAt != nil {
		t.Fatalf("expected DispatchedAt rolled back after failure, got %v", gotFail.DispatchedAt)
	}
}
