package tui

import (
	"fmt"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promptbook/internal/store"
)

type OnboardingModel struct {
	loc                                 store.Location
	hasGitChoice, useGitRoot, gitIgnore bool
	field, width, height                int
	errMsg                              string
}

func NewOnboardingModel(loc store.Location) OnboardingModel {
	return OnboardingModel{loc: loc, hasGitChoice: loc.GitRoot != "" && filepath.Clean(loc.GitRoot) != filepath.Clean(loc.WorkspaceDir), width: 80, height: 24}
}

func (o *OnboardingModel) SetWidth(w int)   { o.width = w }
func (o *OnboardingModel) SetSize(w, h int) { o.width, o.height = w, h }

func (o *OnboardingModel) Update(msg tea.KeyMsg) (string, string, bool, bool) {
	o.errMsg = ""
	switch msg.String() {
	case "j", "down", "tab", "k", "up", "shift+tab":
		if o.hasGitChoice {
			o.field = 1 - o.field
		}
	case " ", "left", "right":
		if o.hasGitChoice && o.field == 0 {
			o.useGitRoot = !o.useGitRoot
		} else {
			o.gitIgnore = !o.gitIgnore
		}
	case "enter":
		ws := o.loc.WorkspaceDir
		if o.hasGitChoice && o.useGitRoot {
			ws = o.loc.GitRoot
		}
		return filepath.Join(ws, store.DirName), ws, o.gitIgnore, true
	}
	return "", "", false, false
}

func (o OnboardingModel) View() string {
	w, h := o.width, o.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	gitIdx, track := 0, "Track in git (shared)"
	if o.gitIgnore {
		track = "Local-only (.promptbook/.gitignore)"
	}
	wrapW := max(16, w-6)
	var out string
	if o.hasGitChoice {
		ws, alt := "CWD: "+o.loc.WorkspaceDir, "Git root: "+o.loc.GitRoot
		if o.useGitRoot {
			ws, alt = alt, ws
		}
		out += fmt.Sprintf("%s Location:\n%s\n%s\n\n",
			focusMark(o.field == 0),
			lipgloss.NewStyle().Bold(true).Width(wrapW).Render("  "+ws),
			styleMuted.Width(wrapW).Render("  (alt: "+alt+")"))
		gitIdx = 1
	} else {
		out += lipgloss.NewStyle().Width(wrapW).Render("  Location:  "+o.loc.WorkspaceDir) + "\n\n"
	}
	out += fmt.Sprintf("%s Git mode:  %s\n", focusMark(o.field == gitIdx), styleRowSelected.Render(track))
	if o.errMsg != "" {
		out += "\n" + styleDanger.Render("Error: "+o.errMsg)
	}
	return renderTitledPane(styleAccent.Render("Initialize Promptbook"), "", out, max(20, w), max(10, h-1), true)
}
