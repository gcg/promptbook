package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promtbook/internal/store"
)

type SettingsModel struct {
	store                  *store.Store
	cfg                    store.Config
	gitIgnore, showGitHint bool
	field                  int
	errMsg                 string
}

func NewSettingsModel(st *store.Store) SettingsModel {
	s := SettingsModel{store: st, cfg: store.DefaultConfig()}
	if st != nil {
		if loaded, err := st.LoadConfig(); err == nil {
			s.cfg = loaded
		}
		s.gitIgnore = st.IsGitIgnored()
	}
	return s
}

func (s *SettingsModel) Update(msg tea.KeyMsg) (bool, bool) {
	switch k := msg.String(); k {
	case "esc":
		return false, true
	case "j", "down", "tab":
		s.field = (s.field + 1) % 3
	case "k", "up", "shift+tab":
		s.field = (s.field + 2) % 3
	case " ", "left", "right":
		delta := 1
		if k == "left" {
			delta = -1
		}
		if s.field == 0 {
			if next := !s.gitIgnore; s.store != nil {
				if err := s.store.SetGitIgnored(next); err != nil {
					s.errMsg = err.Error()
					return false, false
				}
			}
			s.gitIgnore, s.showGitHint, s.errMsg = !s.gitIgnore, !s.gitIgnore, ""
		} else if s.field == 1 {
			s.cfg.SplitBreakpoint = min(240, max(60, s.cfg.SplitBreakpoint+delta*10))
		} else {
			s.cfg.DefaultSort = cycleStep(sortCycle, s.cfg.DefaultSort, delta)
		}
	case "enter", "ctrl+s":
		if s.store != nil {
			if err := s.store.SaveConfig(s.cfg); err != nil {
				s.errMsg = err.Error()
				return false, false
			}
		}
		return true, false
	}
	return false, false
}

func (s SettingsModel) View() string {
	gitMode := "Track in git"
	if s.gitIgnore {
		gitMode = "Local-only (.promptbook/.gitignore)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%s Git tracking:      %s\n%s Split breakpoint:  %d cols\n%s Default sort:      %s\n",
		styleAccent.Render("Settings"), focusMark(s.field == 0), gitMode, focusMark(s.field == 1), s.cfg.SplitBreakpoint, focusMark(s.field == 2), s.cfg.DefaultSort)
	if s.showGitHint {
		b.WriteString("\n" + styleMuted.Render("Hint: if previously tracked, run: git rm -r --cached .promptbook"))
	}
	if s.errMsg != "" {
		b.WriteString("\n" + styleDanger.Render("Error: "+s.errMsg))
	}
	return stylePaneFocused.Render(b.String())
}
