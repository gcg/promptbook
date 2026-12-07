package tui

import (
	"context"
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
	return m.startPromptDispatch(*p, false, m.nowTime())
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
	var cmds []tea.Cmd
	for _, p := range m.all {
		if !p.IsDueForAutoFire(now) || dispatch.ResolveAgent(p, cfg, "") == "" {
			continue
		}
		if cmd := m.startPromptDispatch(p, true, now); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) startPromptDispatch(p model.Prompt, auto bool, now time.Time) tea.Cmd {
	st := m.store
	if st == nil {
		return nil
	}
	cfg, err := st.LoadConfig()
	if err != nil {
		cfg = store.DefaultConfig()
	}
	prev := p.DispatchedAt
	t := now.UTC()
	p.DispatchedAt = &t
	if err := st.Save(&p); err != nil {
		m.statusMsg = "dispatch failed: " + err.Error()
		return nil
	}
	// Update in-memory copy immediately so another tick cannot double-fire.
	for i := range m.all {
		if m.all[i].ID == p.ID {
			m.all[i].DispatchedAt = p.DispatchedAt
			break
		}
	}

	disp := m.activeDispatcher()
	workDir := m.loc.WorkspaceDir
	return func() tea.Msg {
		res, err := disp.Dispatch(context.Background(), dispatch.Request{
			Prompt:  p,
			WorkDir: workDir,
			Config:  cfg,
		})
		if err != nil {
			p.DispatchedAt = prev
			_ = st.Save(&p)
			return DispatchResultMsg{ID: p.ID, Err: err, Auto: auto}
		}
		detail := fmt.Sprintf("%s via %s (%s)", res.Agent, res.Backend, res.Mode)
		if res.TargetID != "" {
			detail += " target=" + res.TargetID
		} else if res.Fallback {
			detail += " fallback"
		}
		actor := "user"
		if auto {
			actor = "auto"
		}
		p.AppendHistory(actor, "dispatched", detail, t)
		_ = st.Save(&p)
		return DispatchResultMsg{ID: p.ID, Result: res, Auto: auto}
	}
}
