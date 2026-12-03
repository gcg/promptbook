package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promptbook/internal/store"
)

const settingsFieldCount = 4

type SettingsModel struct {
	store                  *store.Store
	cfg                    store.Config
	issueRepo              textinput.Model
	gitIgnore, showGitHint bool
	field, width, height   int
	errMsg                 string
}

func NewSettingsModel(st *store.Store) SettingsModel {
	ti := textinput.New()
	ti.Placeholder, ti.CharLimit, ti.Width = "(current repo, e.g. poltio/issues)", 128, 36
	s := SettingsModel{store: st, cfg: store.DefaultConfig(), issueRepo: ti, width: 80, height: 24}
	if st != nil {
		if loaded, err := st.LoadConfig(); err == nil {
			s.cfg = loaded
		}
		s.gitIgnore = st.IsGitIgnored()
	}
	s.issueRepo.SetValue(s.cfg.IssueRepo)
	return s
}

func (s *SettingsModel) SetSize(w, h int) { s.width, s.height = w, h }

func (s *SettingsModel) syncFocus() {
	if s.field == 3 {
		s.issueRepo.Focus()
	} else {
		s.issueRepo.Blur()
	}
}

func (s *SettingsModel) Update(msg tea.KeyMsg) (bool, bool) {
	k := msg.String()
	if s.field == 3 {
		switch k {
		case "esc":
			return false, true
		case "down", "tab":
			s.field = (s.field + 1) % settingsFieldCount
			s.syncFocus()
			return false, false
		case "up", "shift+tab":
			s.field = (s.field + settingsFieldCount - 1) % settingsFieldCount
			s.syncFocus()
			return false, false
		case "enter", "ctrl+s":
			return s.save()
		default:
			s.issueRepo, _ = s.issueRepo.Update(msg)
			return false, false
		}
	}
	switch k {
	case "esc":
		return false, true
	case "j", "down", "tab":
		s.field = (s.field + 1) % settingsFieldCount
		s.syncFocus()
	case "k", "up", "shift+tab":
		s.field = (s.field + settingsFieldCount - 1) % settingsFieldCount
		s.syncFocus()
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
		} else if s.field == 2 {
			s.cfg.DefaultSort = cycleStep(sortCycle, s.cfg.DefaultSort, delta)
		}
	case "enter", "ctrl+s":
		return s.save()
	}
	return false, false
}

func (s *SettingsModel) save() (bool, bool) {
	s.cfg.IssueRepo = strings.TrimSpace(s.issueRepo.Value())
	if s.store != nil {
		if err := s.store.SaveConfig(s.cfg); err != nil {
			s.errMsg = err.Error()
			return false, false
		}
	}
	return true, false
}

func (s SettingsModel) View() string {
	gitMode := "Track in git"
	if s.gitIgnore {
		gitMode = "Local-only (.promptbook/.gitignore)"
	}
	out := fmt.Sprintf("%s Git tracking:      %s\n%s Split breakpoint:  %d cols\n%s Default sort:      %s\n%s Issue repo:        %s\n",
		focusMark(s.field == 0), gitMode, focusMark(s.field == 1), s.cfg.SplitBreakpoint, focusMark(s.field == 2), s.cfg.DefaultSort, focusMark(s.field == 3), s.issueRepo.View())
	if s.showGitHint {
		out += "\n" + styleMuted.Render("Hint: if previously tracked, run: git rm -r --cached .promptbook")
	}
	if s.errMsg != "" {
		out += "\n" + styleDanger.Render("Error: "+s.errMsg)
	}
	w, h := s.width, s.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return renderTitledPane(styleAccent.Render("Settings"), "", out, max(20, w), max(8, h-1), true)
}
