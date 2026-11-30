package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promtbook/internal/store"
)

type OnboardingModel struct {
	loc                                 store.Location
	hasGitChoice, useGitRoot, gitIgnore bool
	field                               int
	errMsg                              string
}

func NewOnboardingModel(loc store.Location) OnboardingModel {
	return OnboardingModel{loc: loc, hasGitChoice: loc.GitRoot != "" && filepath.Clean(loc.GitRoot) != filepath.Clean(loc.WorkspaceDir)}
}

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
	var b strings.Builder
	b.WriteString(styleAccent.Render("Initialize Promptbook") + "\n\n")
	gitIdx := 0
	if o.hasGitChoice {
		ws, alt := "CWD: "+o.loc.WorkspaceDir, "Git root: "+o.loc.GitRoot
		if o.useGitRoot {
			ws, alt = alt, ws
		}
		fmt.Fprintf(&b, "%s Location:  %s\n              %s\n\n", focusMark(o.field == 0), styleRowSelected.Render(ws), styleMuted.Render("(alt: "+alt+")"))
		gitIdx = 1
	} else {
		fmt.Fprintf(&b, "  Location:  %s\n\n", o.loc.WorkspaceDir)
	}
	track := "Track in git (shared)"
	if o.gitIgnore {
		track = "Local-only (.promptbook/.gitignore)"
	}
	fmt.Fprintf(&b, "%s Git mode:  %s\n", focusMark(o.field == gitIdx), styleRowSelected.Render(track))
	if o.errMsg != "" {
		b.WriteString("\n" + styleDanger.Render("Error: "+o.errMsg))
	}
	return stylePaneFocused.Render(b.String())
}
