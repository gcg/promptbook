package tui_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promtbook/internal/model"
	"github.com/gcg/promtbook/internal/store"
	"github.com/gcg/promtbook/internal/tui"
)

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

func setupTestStore(t *testing.T, prompts ...model.Prompt) (*store.Store, store.Location) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), store.DirName)
	st, err := store.Init(dir, true)
	if err != nil {
		t.Fatalf("store.Init: %v", err)
	}
	for i := range prompts {
		p := prompts[i]
		if err := st.Save(&p); err != nil {
			t.Fatalf("st.Save(%s): %v", p.ID, err)
		}
	}
	loc := store.Location{
		StoreDir:     dir,
		WorkspaceDir: filepath.Dir(dir),
		Exists:       true,
	}
	return st, loc
}

func updateModel(t *testing.T, m tui.Model, msg tea.Msg) tui.Model {
	t.Helper()
	next, _ := m.Update(msg)
	got, ok := next.(tui.Model)
	if !ok {
		t.Fatalf("expected tui.Model, got %T", next)
	}
	return got
}

func keyRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func TestResponsiveBreakpoint(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)

	m = updateModel(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if m.IsSplitPane() {
		t.Fatalf("expected IsSplitPane() == false at width 80")
	}

	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if !m.IsSplitPane() {
		t.Fatalf("expected IsSplitPane() == true at width 120")
	}
}

func TestListSectionsAndSpaceToggleDone(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	donePrompt := model.NewPrompt("done01", "Already finished task", "Done body", "claude", now.Add(-2*time.Hour))
	donePrompt.Status = model.StatusDone
	donePrompt.AppendHistory("claude", "completed", "", now.Add(-time.Hour))

	openPrompt := model.NewPrompt("open01", "Active open task", "Open body", "user", now.Add(-30*time.Minute))

	st, loc := setupTestStore(t, donePrompt, openPrompt)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})

	view := m.View()
	openIdx := strings.Index(view, "Active open task")
	doneIdx := strings.Index(view, "Already finished task")
	if openIdx == -1 || doneIdx == -1 {
		t.Fatalf("expected both prompts in view, got:\n%s", view)
	}
	if openIdx >= doneIdx {
		t.Fatalf("expected open prompt to render above completed prompt (open=%d, done=%d)", openIdx, doneIdx)
	}

	// Press space to toggle the selected (open) prompt to done.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeySpace})

	saved, err := st.Get("open01")
	if err != nil {
		t.Fatalf("st.Get(open01): %v", err)
	}
	if saved.Status != model.StatusDone {
		t.Fatalf("expected status done after space toggle, got %q", saved.Status)
	}
	last := saved.History[len(saved.History)-1]
	if last.Actor != "user" || last.Action != "completed" {
		t.Fatalf("expected history entry actor=user action=completed, got %+v", last)
	}
}

func TestFilterAndSortKeys(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	pLow := model.NewPrompt("low001", "Low priority general", "body", "user", now.Add(-3*time.Hour))
	pLow.Priority = model.PriorityLow
	pLow.UpdatedAt = now.Add(-10 * time.Minute) // most recently updated

	pHigh := model.NewPrompt("hig001", "High priority claude", "body", "user", now.Add(-1*time.Hour))
	pHigh.Priority = model.PriorityHigh
	pHigh.Agent = "claude"
	pHigh.UpdatedAt = now.Add(-30 * time.Minute)

	pDone := model.NewPrompt("don001", "Completed normal", "body", "user", now.Add(-2*time.Hour))
	pDone.Status = model.StatusDone
	pDone.UpdatedAt = now.Add(-20 * time.Minute)

	st, loc := setupTestStore(t, pLow, pHigh, pDone)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})

	// Initial filter: all (3 prompts)
	if got := len(m.VisiblePrompts()); got != 3 {
		t.Fatalf("filter all: expected 3 prompts, got %d", got)
	}

	// 'f' -> open (2 prompts)
	m = updateModel(t, m, keyRune('f'))
	if got := len(m.VisiblePrompts()); got != 2 {
		t.Fatalf("filter open: expected 2 prompts, got %d", got)
	}

	// 'f' -> agent (1 prompt: pHigh)
	m = updateModel(t, m, keyRune('f'))
	vis := m.VisiblePrompts()
	if len(vis) != 1 || vis[0].ID != "hig001" {
		t.Fatalf("filter agent: expected [hig001], got %+v", vis)
	}

	// 'f' -> priority (high priority: 1 prompt: pHigh)
	m = updateModel(t, m, keyRune('f'))
	vis = m.VisiblePrompts()
	if len(vis) != 1 || vis[0].ID != "hig001" {
		t.Fatalf("filter priority: expected [hig001], got %+v", vis)
	}

	// 'f' -> wraps back to all (3 prompts)
	m = updateModel(t, m, keyRune('f'))
	if got := len(m.VisiblePrompts()); got != 3 {
		t.Fatalf("filter wrap all: expected 3 prompts, got %d", got)
	}

	// Cycle sort with 's': default -> priority -> created -> updated -> default
	m = updateModel(t, m, keyRune('s')) // priority
	if m.SortMode() != model.SortPriority || m.VisiblePrompts()[0].ID != "hig001" {
		t.Fatalf("sort priority: mode=%s first=%s", m.SortMode(), m.VisiblePrompts()[0].ID)
	}

	m = updateModel(t, m, keyRune('s')) // created (newest first: hig001)
	if m.SortMode() != model.SortCreated || m.VisiblePrompts()[0].ID != "hig001" {
		t.Fatalf("sort created: mode=%s first=%s", m.SortMode(), m.VisiblePrompts()[0].ID)
	}

	m = updateModel(t, m, keyRune('s')) // updated (most recent: low001)
	if m.SortMode() != model.SortUpdated || m.VisiblePrompts()[0].ID != "low001" {
		t.Fatalf("sort updated: mode=%s first=%s", m.SortMode(), m.VisiblePrompts()[0].ID)
	}

	m = updateModel(t, m, keyRune('s')) // wraps back to default
	if m.SortMode() != model.SortDefault {
		t.Fatalf("sort wrap default: mode=%s", m.SortMode())
	}
}

func TestNarrowDrillInViewer(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	p := model.NewPrompt("vw0001", "Viewer prompt title", "## Heading\n\nDetailed markdown body content.", "user", now)
	p.AppendHistory("claude", "note", "investigated root cause", now.Add(time.Minute))

	st, loc := setupTestStore(t, p)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})

	if m.IsSplitPane() {
		t.Fatalf("expected narrow mode at width 80")
	}

	// Press enter to drill into full-screen viewer.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.InViewer() {
		t.Fatalf("expected InViewer() == true after pressing enter in narrow mode")
	}
	view := stripANSI(m.View())
	if !strings.Contains(view, "Detailed markdown body content.") {
		t.Fatalf("expected rendered body in viewer, got:\n%s", view)
	}
	if !strings.Contains(view, "investigated root cause") || !strings.Contains(view, "claude") {
		t.Fatalf("expected activity log in viewer, got:\n%s", view)
	}

	// Press esc to return to list.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.InViewer() {
		t.Fatalf("expected InViewer() == false after pressing esc")
	}
}

func TestListScrollsWithinViewportHeight(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	prompts := make([]model.Prompt, 25)
	for i := range prompts {
		prompts[i] = model.NewPrompt(fmt.Sprintf("p%05d", i), fmt.Sprintf("Prompt item %02d", i), "body", "user", now.Add(-time.Duration(i)*time.Minute))
	}
	st, loc := setupTestStore(t, prompts...)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 80, Height: 12})

	lines := strings.Split(stripANSI(m.View()), "\n")
	if len(lines) > 12 {
		t.Fatalf("expected view height <= 12 lines, got %d", len(lines))
	}
	if !strings.Contains(lines[0], "promptbook") {
		t.Fatalf("expected header on first line, got %q", lines[0])
	}

	// Navigate down 20 rows and ensure height stays bounded and item 20 is visible.
	for range 20 {
		m = updateModel(t, m, keyRune('j'))
	}
	view := stripANSI(m.View())
	lines = strings.Split(view, "\n")
	if len(lines) > 12 {
		t.Fatalf("expected scrolled view height <= 12 lines, got %d", len(lines))
	}
	if !strings.Contains(view, "Prompt item 20") {
		t.Fatalf("expected Prompt item 20 in scrolled viewport, got:\n%s", view)
	}
}

func TestSplitPaneViewerWidthAccountsForPadding(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	longBody := strings.Repeat("word ", 80)
	p := model.NewPrompt("sp0001", "Split pane prompt", longBody, "user", now)

	st, loc := setupTestStore(t, p)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})

	// leftW = max(36, 120*42/100) = 50; rsW = 120 - 50 - 4 = 66; viewer width = rsW - 2 = 64.
	if got := m.ViewerWidth(); got != 64 {
		t.Fatalf("expected split-pane ViewerWidth() == 64, got %d", got)
	}
	lines := strings.Split(stripANSI(m.View()), "\n")
	if len(lines) > 24 {
		t.Fatalf("expected split-pane view height <= 24 lines, got %d", len(lines))
	}
}

func TestNarrowModalsFitWithinTerminalWidth(t *testing.T) {
	const narrowW = 70
	assertFits := func(t *testing.T, name, view string) {
		t.Helper()
		// Skip header/footer lines; check every line in the modal body.
		lines := strings.Split(view, "\n")
		if len(lines) < 3 {
			t.Fatalf("%s: unexpected short view:\n%s", name, stripANSI(view))
		}
		for i, line := range lines[1 : len(lines)-1] {
			if w := lipgloss.Width(line); w > narrowW {
				t.Fatalf("%s line %d exceeds width %d (got %d): %q", name, i, narrowW, w, stripANSI(line))
			}
		}
	}

	// Help and Settings modals.
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: narrowW, Height: 24})

	helpM := updateModel(t, m, keyRune('?'))
	assertFits(t, "help", helpM.View())

	settingsM := updateModel(t, m, keyRune(','))
	assertFits(t, "settings", settingsM.View())

	// Onboarding modal.
	onbLoc := store.Location{
		StoreDir:     filepath.Join(t.TempDir(), store.DirName),
		WorkspaceDir: "/tmp/very/long/workspace/path/for/narrow/pane",
		GitRoot:      "/tmp/very/long/workspace",
		Exists:       false,
	}
	onbM := tui.NewModel(nil, onbLoc)
	onbM = updateModel(t, onbM, tea.WindowSizeMsg{Width: narrowW, Height: 24})
	assertFits(t, "onboarding", onbM.View())
}

func TestViewerDisplaysLocalTimestamps(t *testing.T) {
	dueUTC := time.Date(2026, 12, 1, 5, 30, 0, 0, time.UTC)
	histUTC := time.Date(2026, 11, 30, 8, 15, 0, 0, time.UTC)
	p := model.NewPrompt("tz0001", "Timezone prompt", "body", "user", histUTC)
	p.Due = &dueUTC

	st, loc := setupTestStore(t, p)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	view := stripANSI(m.View())
	wantDue := "due: " + dueUTC.Local().Format("2006-01-02 15:04")
	wantHist := histUTC.Local().Format("2006-01-02 15:04")
	if !strings.Contains(view, wantDue) {
		t.Fatalf("expected viewer to contain local due %q, got:\n%s", wantDue, view)
	}
	if !strings.Contains(view, wantHist) {
		t.Fatalf("expected viewer to contain local history timestamp %q, got:\n%s", wantHist, view)
	}
}

func TestListShowsDueAndOverdueBadges(t *testing.T) {
	now := time.Now()
	past := now.Add(-2 * time.Hour).UTC()
	tmrwLocal := time.Date(now.Year(), now.Month(), now.Day()+1, 7, 0, 0, 0, time.Local)
	tmrwUTC := tmrwLocal.UTC()

	pOverdue := model.NewPrompt("ovd001", "Overdue open task", "body", "user", now.UTC())
	pOverdue.Due = &past

	pTomorrow := model.NewPrompt("tmr001", "Tomorrow open task", "body", "user", now.UTC())
	pTomorrow.Due = &tmrwUTC

	pDonePast := model.NewPrompt("dnp001", "Done past-due task", "body", "user", now.UTC())
	pDonePast.Status = model.StatusDone
	pDonePast.Due = &past

	st, loc := setupTestStore(t, pOverdue, pTomorrow, pDonePast)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})

	view := stripANSI(m.View())
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "Overdue open task") && !strings.Contains(line, "OVERDUE") {
			t.Fatalf("expected OVERDUE badge on overdue open row, got: %q", line)
		}
		if strings.Contains(line, "Tomorrow open task") && !strings.Contains(line, "tmrw 07:00") {
			t.Fatalf("expected 'tmrw 07:00' badge on tomorrow open row, got: %q", line)
		}
		if strings.Contains(line, "Done past-due task") && strings.Contains(line, "OVERDUE") {
			t.Fatalf("expected NO OVERDUE badge on done row, got: %q", line)
		}
	}
}
