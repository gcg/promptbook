package tui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promptbook/internal/dispatch"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
)

func (m *Model) dispatchSelected() tea.Cmd {
	p := m.selectedPrompt()
	if p == nil || m.store == nil {
		return nil
	}
	if p.IsDone() {
		m.statusMsg = "Reopen prompt before dispatching"
		return nil
	}
	cfg, err := m.store.LoadConfig()
	if err != nil {
		cfg = store.DefaultConfig()
	}
	return m.startPromptDispatch(*p, cfg, false, m.nowTime())
}

func (m *Model) autoDispatchDue(at time.Time) tea.Cmd {
	if m.store == nil || m.mode == modeOnboarding {
		return nil
	}
	now := at
	if now.IsZero() {
		now = m.nowTime()
	}
	cfg, err := m.store.LoadConfig()
	if err != nil {
		cfg = store.DefaultConfig()
	}
	editingID := ""
	if m.mode == modeEditor && m.editor.editing != nil {
		editingID = m.editor.editing.ID
	}
	var cmds []tea.Cmd
	for _, p := range m.all {
		if p.ID == editingID || !p.IsDueForAutoFire(now) || dispatch.ResolveAgent(p, cfg, "") == "" {
			continue
		}
		if cmd := m.startPromptDispatch(p, cfg, true, now); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) startPromptDispatch(p model.Prompt, cfg store.Config, auto bool, now time.Time) tea.Cmd {
	st := m.store
	if st == nil {
		return nil
	}
	if m.dispatchPending == nil {
		m.dispatchPending = map[string]bool{}
	}
	if m.dispatchPending[p.ID] {
		return nil
	}
	// Re-read fresh state from disk so external changes (CLI/other TUI) are respected.
	fresh, err := st.Get(p.ID)
	if err != nil {
		if !auto {
			m.statusMsg = "dispatch failed: " + err.Error()
		}
		return nil
	}
	if auto && !fresh.IsDueForAutoFire(now) {
		return nil
	}
	if !auto && fresh.IsDone() {
		m.statusMsg = "Reopen prompt before dispatching"
		return nil
	}
	if dispatch.ResolveAgent(fresh, cfg, "") == "" {
		if !auto {
			m.statusMsg = "dispatch failed: no agent assigned"
		}
		return nil
	}

	prev := fresh.DispatchedAt
	t := now.UTC()
	fresh.DispatchedAt = &t
	if err := st.Save(&fresh); err != nil {
		m.statusMsg = "dispatch failed: " + err.Error()
		return nil
	}
	m.dispatchPending[fresh.ID] = true
	for i := range m.all {
		if m.all[i].ID == fresh.ID {
			m.all[i].DispatchedAt = fresh.DispatchedAt
			break
		}
	}

	// Pass an immutable snapshot with nil History into the goroutine to avoid any shared-slice race.
	snap := fresh
	snap.History = nil
	disp := m.activeDispatcher()
	workDir := m.loc.WorkspaceDir
	return func() tea.Msg {
		res, err := disp.Dispatch(context.Background(), dispatch.Request{
			Prompt:  snap,
			WorkDir: workDir,
			Config:  cfg,
		})
		return DispatchResultMsg{
			ID:             snap.ID,
			PrevDispatched: prev,
			DispatchedAt:   t,
			Result:         res,
			Err:            err,
			Auto:           auto,
		}
	}
}

func (m *Model) handleDispatchResult(msg DispatchResultMsg) {
	delete(m.dispatchPending, msg.ID)
	if m.store != nil {
		fresh, err := m.store.Get(msg.ID)
		if err == nil {
			if msg.Err != nil {
				fresh.DispatchedAt = msg.PrevDispatched
				if rbErr := m.store.Save(&fresh); rbErr != nil {
					m.statusMsg = fmt.Sprintf("dispatch failed: %v (rollback failed: %v)", msg.Err, rbErr)
					m.reload()
					return
				}
			} else {
				detail := fmt.Sprintf("%s via %s (%s)", msg.Result.Agent, msg.Result.Backend, msg.Result.Mode)
				if msg.Result.TargetID != "" {
					detail += " target=" + msg.Result.TargetID
				} else if msg.Result.Fallback {
					detail += " fallback"
				}
				actor := "user"
				if msg.Auto {
					actor = "auto"
				}
				fresh.AppendHistory(actor, "dispatched", detail, msg.DispatchedAt)
				if saveErr := m.store.Save(&fresh); saveErr != nil {
					m.statusMsg = fmt.Sprintf("dispatched [%s], but history save failed: %v", msg.ID, saveErr)
					m.reload()
					return
				}
			}
		} else if !errors.Is(err, store.ErrNotFound) && msg.Err == nil {
			m.statusMsg = fmt.Sprintf("dispatched [%s], but reload failed: %v", msg.ID, err)
			m.reload()
			return
		}
	}

	if msg.Err != nil {
		m.statusMsg = "dispatch failed: " + msg.Err.Error()
	} else {
		prefix := "✓ Dispatched"
		if msg.Auto {
			prefix = "✓ Auto-dispatched"
		}
		extra := ""
		if msg.Result.TargetID != "" {
			extra = " → " + msg.Result.TargetID
		} else if msg.Result.Fallback {
			extra = " (new)"
		}
		m.statusMsg = fmt.Sprintf("%s [%s] to @%s via %s%s", prefix, msg.ID, msg.Result.Agent, msg.Result.Backend, extra)
	}
	m.reload()
	if m.mode == modeEditor {
		m.editor.checkExternalChange(m.all)
	}
}
