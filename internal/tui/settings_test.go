package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
	"github.com/gcg/promptbook/internal/tui"
)

func TestOnboardingCreatesStoreWithGitIgnoreChoice(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "packages", "api")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	loc := store.Location{
		StoreDir:     filepath.Join(sub, store.DirName),
		WorkspaceDir: sub,
		GitRoot:      root,
		Exists:       false,
	}

	m := tui.NewModel(nil, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})
	if !m.InOnboarding() {
		t.Fatalf("expected InOnboarding() == true when loc.Exists == false")
	}
	view := stripANSI(m.View())
	compact := strings.NewReplacer("│", "", " ", "", "\n", "").Replace(view)
	if !strings.Contains(compact, sub) || !strings.Contains(compact, root) {
		t.Fatalf("expected onboarding to offer CWD and git root, got:\n%s", view)
	}

	// Move to git tracking option (default CWD kept), toggle to local-only, and confirm.
	m = updateModel(t, m, keyRune('j'))
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeySpace})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if m.InOnboarding() {
		t.Fatalf("expected onboarding to finish after Enter, view:\n%s", stripANSI(m.View()))
	}
	st := store.Open(filepath.Join(sub, store.DirName))
	if !st.IsGitIgnored() {
		t.Fatalf("expected .promptbook/.gitignore to be created for local-only choice")
	}
	if _, err := os.Stat(st.PromptsDir()); err != nil {
		t.Fatalf("expected prompts dir to exist: %v", err)
	}
	if len(m.VisiblePrompts()) != 0 {
		t.Fatalf("expected empty list after onboarding, got %d", len(m.VisiblePrompts()))
	}
}

func TestSettingsToggleGitIgnoreAndHint(t *testing.T) {
	dir := filepath.Join(t.TempDir(), store.DirName)
	st, err := store.Init(dir, false) // start tracked in git
	if err != nil {
		t.Fatalf("store.Init: %v", err)
	}
	loc := store.Location{StoreDir: dir, WorkspaceDir: filepath.Dir(dir), Exists: true}

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})

	// Open settings with ','.
	m = updateModel(t, m, keyRune(','))
	if !m.InSettings() {
		t.Fatalf("expected InSettings() == true after pressing ','")
	}

	// Field 0 is git tracking: press space to switch from tracked -> local-only.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeySpace})
	if !st.IsGitIgnored() {
		t.Fatalf("expected .promptbook/.gitignore to be written on toggle")
	}
	view := stripANSI(m.View())
	if !strings.Contains(view, "git rm -r --cached .promptbook") {
		t.Fatalf("expected git rm hint in settings view, got:\n%s", view)
	}

	// Field 1: split breakpoint (default 110 -> 100 via Left).
	m = updateModel(t, m, keyRune('j'))
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyLeft})
	// Field 2: default sort (default -> priority via Right).
	m = updateModel(t, m, keyRune('j'))
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyRight})
	// Save and close with Enter.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if m.InSettings() {
		t.Fatalf("expected InSettings() == false after Enter")
	}
	cfg, err := st.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.SplitBreakpoint != 100 || cfg.DefaultSort != model.SortPriority {
		t.Fatalf("unexpected saved config: %+v", cfg)
	}
	if !m.IsSplitPane() {
		t.Fatalf("expected IsSplitPane() == true at width 100 after lowering breakpoint to 100")
	}
	if m.SortMode() != model.SortPriority {
		t.Fatalf("expected SortMode() == priority, got %s", m.SortMode())
	}
}

func TestSettingsIssueRepoField(t *testing.T) {
	dir := filepath.Join(t.TempDir(), store.DirName)
	st, err := store.Init(dir, true)
	if err != nil {
		t.Fatalf("store.Init: %v", err)
	}
	loc := store.Location{StoreDir: dir, WorkspaceDir: filepath.Dir(dir), Exists: true}

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})
	m = updateModel(t, m, keyRune(','))

	// Navigate to field 3 (Issue repo) via 3 Tabs; focusing field 3 must return a blink Cmd.
	var cmd tea.Cmd
	for range 3 {
		var next tea.Model
		next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyTab})
		m = next.(tui.Model)
	}
	if cmd == nil {
		t.Fatalf("expected non-nil blink Cmd when focusing Issue repo textinput")
	}
	for _, r := range "poltio/issues" {
		m = updateModel(t, m, keyRune(r))
	}
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.InSettings() {
		t.Fatalf("expected InSettings() == false after Enter")
	}
	cfg, err := st.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.IssueRepo != "poltio/issues" {
		t.Fatalf("expected saved IssueRepo poltio/issues, got %q", cfg.IssueRepo)
	}
}
