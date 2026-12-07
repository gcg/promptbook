package tui_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
	"github.com/gcg/promptbook/internal/tui"
)

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]|\x1b\]8;[^\x1b\a]*(\x1b\\|\a)`)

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

	due := now.Add(2 * time.Hour)
	pHigh.Due = &due

	planPending := model.NewPlan("pln001", "Pending plan", "body", "https://github.com/poltio/issues/issues/1", "claude", now.Add(-4*time.Hour))
	planActive := model.NewPlan("pln002", "Active plan", "body", "", "claude", now.Add(-5*time.Hour))
	planActive.Status = model.StatusActive

	st, loc := setupTestStore(t, pLow, pHigh, pDone, planPending, planActive)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})

	// Initial filter: all (5 items)
	if got := len(m.VisiblePrompts()); got != 5 {
		t.Fatalf("filter all: expected 5 items, got %d", got)
	}
	// 'f' -> tasks (3 prompts)
	m = updateModel(t, m, keyRune('f'))
	if got := len(m.VisiblePrompts()); got != 3 {
		t.Fatalf("filter tasks: expected 3 items, got %d", got)
	}
	// 'f' -> plans (2 plans)
	m = updateModel(t, m, keyRune('f'))
	if got := len(m.VisiblePrompts()); got != 2 {
		t.Fatalf("filter plans: expected 2 items, got %d", got)
	}
	// 'f' -> open (4 unfinished: 2 open tasks + 1 pending plan + 1 active plan)
	m = updateModel(t, m, keyRune('f'))
	if got := len(m.VisiblePrompts()); got != 4 {
		t.Fatalf("filter open: expected 4 items, got %d", got)
	}
	// 'f' -> due (1 item: pHigh)
	m = updateModel(t, m, keyRune('f'))
	if vis := m.VisiblePrompts(); len(vis) != 1 || vis[0].ID != "hig001" {
		t.Fatalf("filter due: expected [hig001], got %+v", vis)
	}
	// 'f' -> completed (1 item: pDone)
	m = updateModel(t, m, keyRune('f'))
	if vis := m.VisiblePrompts(); len(vis) != 1 || vis[0].ID != "don001" {
		t.Fatalf("filter completed: expected [don001], got %+v", vis)
	}
	// 'f' -> wraps back to all (5 items)
	m = updateModel(t, m, keyRune('f'))
	if got := len(m.VisiblePrompts()); got != 5 {
		t.Fatalf("filter wrap all: expected 5 items, got %d", got)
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

	// leftW = max(38, 120*42/100) = 50; 1-col gap; rightW = 120 - 50 - 1 = 69; viewer width = rightW - 4 = 65.
	if got := m.ViewerWidth(); got != 65 {
		t.Fatalf("expected split-pane ViewerWidth() == 65, got %d", got)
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

func TestPaneBordersNeverBreakAndNoTriangles(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	due := now.Add(2 * time.Hour)
	p1 := model.NewPrompt("uni001", "Fix auth race condition 🚀 日本語テスト very long title that must truncate", "## Context\n\nSome `inline code` and details.", "user", now)
	p1.Priority = model.PriorityHigh
	p1.Agent = "claude"
	p1.Due = &due
	p2 := model.NewPrompt("uni002", "Completed task with emoji ✨", "Done", "user", now.Add(-time.Hour))
	p2.Status = model.StatusDone

	st, loc := setupTestStore(t, p1, p2)
	widths := []int{48, 72, 109, 110, 120, 160}
	for _, w := range widths {
		m := tui.NewModel(st, loc)
		m = updateModel(t, m, tea.WindowSizeMsg{Width: w, Height: 22})
		view := m.View()
		lines := strings.Split(view, "\n")
		if len(lines) != 22 {
			t.Fatalf("width=%d: expected exact height 22, got %d", w, len(lines))
		}
		// Check every bordered pane line (lines 0..len-2) has exact width w and intact borders.
		for i, line := range lines[:len(lines)-1] {
			if gotW := lipgloss.Width(line); gotW != w {
				t.Fatalf("width=%d line %d: expected display width %d, got %d: %q", w, i, w, gotW, stripANSI(line))
			}
			plain := stripANSI(line)
			switch i {
			case 0:
				if !strings.HasPrefix(plain, "╭") || !strings.HasSuffix(plain, "╮") {
					t.Fatalf("width=%d: top border broken: %q", w, plain)
				}
			case len(lines) - 2:
				if !strings.HasPrefix(plain, "╰") || !strings.HasSuffix(plain, "╯") {
					t.Fatalf("width=%d: bottom border broken: %q", w, plain)
				}
			default:
				if !strings.HasPrefix(plain, "│") || !strings.HasSuffix(plain, "│") {
					t.Fatalf("width=%d line %d: side border broken: %q", w, i, plain)
				}
			}
		}
		footer := lines[len(lines)-1]
		if fw := lipgloss.Width(footer); fw > w {
			t.Fatalf("width=%d: footer exceeds width (%d > %d): %q", w, fw, w, stripANSI(footer))
		}
		plainAll := stripANSI(view)
		for _, tri := range []string{"▲", "▽", "▸", "▾", "▶", "◀"} {
			if strings.Contains(plainAll, tri) {
				t.Fatalf("width=%d: unexpected triangle %q in view:\n%s", w, tri, plainAll)
			}
		}
	}
}

func TestMinimumTerminalSizeGuard(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 30, Height: 8})
	view := stripANSI(m.View())
	if !strings.Contains(view, "Terminal too small") {
		t.Fatalf("expected minimum size message, got:\n%s", view)
	}
}

func TestInlinePriorityCycleAndHistory(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	p := model.NewPrompt("pr0001", "Triage task", "body", "user", now)
	st, loc := setupTestStore(t, p)

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})

	// normal -> high
	m = updateModel(t, m, keyRune('p'))
	saved, err := st.Get("pr0001")
	if err != nil {
		t.Fatalf("st.Get: %v", err)
	}
	if saved.Priority != model.PriorityHigh {
		t.Fatalf("expected priority high after first 'p', got %q", saved.Priority)
	}
	last := saved.History[len(saved.History)-1]
	if last.Action != "updated" || !strings.Contains(last.Detail, "high") {
		t.Fatalf("expected priority history entry, got %+v", last)
	}
	view := stripANSI(m.View())
	if !strings.Contains(view, "Priority: high") {
		t.Fatalf("expected priority toast in footer, got:\n%s", view)
	}

	// high -> low -> normal
	m = updateModel(t, m, keyRune('p'))
	if saved, _ = st.Get("pr0001"); saved.Priority != model.PriorityLow {
		t.Fatalf("expected priority low after second 'p', got %q", saved.Priority)
	}
	m = updateModel(t, m, keyRune('p'))
	if saved, _ = st.Get("pr0001"); saved.Priority != model.PriorityNormal {
		t.Fatalf("expected priority normal after third 'p', got %q", saved.Priority)
	}
}

func TestCopySelectedPromptOSC52(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	p := model.NewPrompt("cp0001", "Copy me", "Prompt markdown body", "user", now)
	st, loc := setupTestStore(t, p)

	var buf bytes.Buffer
	m := tui.NewModel(st, loc).WithClipboardWriter(&buf)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})

	next, cmd := m.Update(keyRune('y'))
	m = next.(tui.Model)
	if cmd == nil {
		t.Fatalf("expected clipboard tea.Cmd on 'y'")
	}
	cmd()

	wantB64 := base64.StdEncoding.EncodeToString([]byte("Prompt markdown body"))
	if !strings.Contains(buf.String(), wantB64) {
		t.Fatalf("expected OSC 52 payload containing %q, got %q", wantB64, buf.String())
	}
	if !strings.Contains(stripANSI(m.View()), "Copied to clipboard") {
		t.Fatalf("expected clipboard toast in footer")
	}
}

func TestTabTogglesSplitPaneFocusAndProgressLegend(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	pOpen := model.NewPrompt("op0001", "Open task", "body", "user", now)
	pDone := model.NewPrompt("dn0001", "Done task", "body", "user", now.Add(-time.Hour))
	pDone.Status = model.StatusDone
	st, loc := setupTestStore(t, pOpen, pDone)

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})

	if m.IsPreviewFocused() {
		t.Fatalf("expected list focused initially")
	}
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if !m.IsPreviewFocused() {
		t.Fatalf("expected preview focused after Tab")
	}
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if m.IsPreviewFocused() {
		t.Fatalf("expected list focused after second Tab")
	}

	view := stripANSI(m.View())
	for _, want := range []string{"1/2", "OPEN (1)", "COMPLETED (1)", "○", "✓", "● high", "● normal", "● low"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in split-pane view, got:\n%s", want, view)
		}
	}

	// Narrow width (72): compact legend.
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 72, Height: 20})
	narrowView := stripANSI(m.View())
	if !strings.Contains(narrowView, "● hi") || !strings.Contains(narrowView, "● mid") || !strings.Contains(narrowView, "● lo") {
		t.Fatalf("expected compact priority legend at width 72, got:\n%s", narrowView)
	}
}

func TestActivityWrapsWithoutHorizontalClipping(t *testing.T) {
	now := time.Date(2026, 12, 1, 13, 13, 0, 0, time.UTC)
	p := model.NewPrompt("act001", "Post-merge check", "Short body.", "claude", now)
	p.AppendHistory("claude", "completed", "Checked 13:12 EET, ~2h after deploy. v1.0.15 liveness probe healthy with zero restarts and TAIL_MARKER_VISIBLE.", now.Add(time.Minute))

	st, loc := setupTestStore(t, p)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})

	view := stripANSI(m.View())
	if !strings.Contains(view, "TAIL_MARKER_VISIBLE") {
		t.Fatalf("expected wrapped activity detail tail to be visible, got:\n%s", view)
	}
	for i, line := range strings.Split(m.View(), "\n")[:23] {
		if gotW := lipgloss.Width(line); gotW != 120 {
			t.Fatalf("line %d exceeded/shortened width 120 (got %d): %q", i, gotW, stripANSI(line))
		}
	}
}

func TestSplitPaneEnterOpensFullScreenViewerAndRestoresWidth(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var bodyLines []string
	for i := range 30 {
		bodyLines = append(bodyLines, fmt.Sprintf("Body paragraph line %02d", i))
	}
	p := model.NewPrompt("fs0001", "Long prompt", strings.Join(bodyLines, "\n\n"), "claude", now)
	p.AppendHistory("claude", "completed", "FINAL_ACTIVITY_NOTE", now.Add(time.Minute))

	st, loc := setupTestStore(t, p)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 20})

	splitW := m.ViewerWidth()
	if splitW != 65 {
		t.Fatalf("expected split-pane ViewerWidth 65, got %d", splitW)
	}

	// Enter opens full-screen viewer even in split-pane mode.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.InViewer() {
		t.Fatalf("expected InViewer() == true after Enter in split-pane mode")
	}
	if got := m.ViewerWidth(); got != 116 {
		t.Fatalf("expected full-screen ViewerWidth 116 (120-4), got %d", got)
	}

	// 'G' jumps to bottom revealing activity; 'g' jumps back to top.
	m = updateModel(t, m, keyRune('G'))
	if !strings.Contains(stripANSI(m.View()), "FINAL_ACTIVITY_NOTE") {
		t.Fatalf("expected FINAL_ACTIVITY_NOTE after pressing G, got:\n%s", stripANSI(m.View()))
	}
	m = updateModel(t, m, keyRune('g'))
	if !strings.Contains(stripANSI(m.View()), "Body paragraph line 00") {
		t.Fatalf("expected top of body after pressing g, got:\n%s", stripANSI(m.View()))
	}

	// Esc returns to split-pane and restores split viewer width.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.InViewer() {
		t.Fatalf("expected InViewer() == false after Esc")
	}
	if got := m.ViewerWidth(); got != splitW {
		t.Fatalf("expected ViewerWidth restored to %d, got %d", splitW, got)
	}
}

func TestMouseWheelScrollsRightPaneLeftListAndFullViewer(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var bodyLines []string
	for i := range 25 {
		bodyLines = append(bodyLines, fmt.Sprintf("Scroll line %02d", i))
	}
	p1 := model.NewPrompt("ms0001", "First prompt", strings.Join(bodyLines, "\n\n"), "claude", now)
	p1.AppendHistory("claude", "completed", "BOTTOM_NOTE_MS", now.Add(time.Minute))
	p2 := model.NewPrompt("ms0002", "Second prompt", "Second body", "claude", now.Add(-time.Hour))

	st, loc := setupTestStore(t, p1, p2)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 16})

	if strings.Contains(stripANSI(m.View()), "BOTTOM_NOTE_MS") {
		t.Fatalf("expected BOTTOM_NOTE_MS to be below fold before scrolling")
	}

	// Mouse wheel down over right preview pane (X=90 > leftW=50) scrolls preview, not list.
	for range 25 {
		m = updateModel(t, m, tea.MouseMsg{X: 90, Y: 8, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	}
	view := stripANSI(m.View())
	if !strings.Contains(view, "BOTTOM_NOTE_MS") {
		t.Fatalf("expected mouse wheel over right pane to scroll to BOTTOM_NOTE_MS, got:\n%s", view)
	}
	if !strings.Contains(view, "▎○ ● First prompt") {
		t.Fatalf("expected selection to remain on First prompt, got:\n%s", view)
	}

	// Mouse wheel down over left list pane (X=10 <= leftW=50) moves list selection to Second prompt.
	m = updateModel(t, m, tea.MouseMsg{X: 10, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if !strings.Contains(stripANSI(m.View()), "Second body") {
		t.Fatalf("expected mouse wheel over left pane to select Second prompt, got:\n%s", stripANSI(m.View()))
	}

	// Mouse wheel up over left pane returns to First prompt, then Enter -> mouse wheel down in full-screen viewer.
	m = updateModel(t, m, tea.MouseMsg{X: 10, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if strings.Contains(stripANSI(m.View()), "BOTTOM_NOTE_MS") {
		t.Fatalf("expected BOTTOM_NOTE_MS to be below fold in full-screen viewer before scrolling")
	}
	for range 25 {
		m = updateModel(t, m, tea.MouseMsg{X: 40, Y: 8, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	}
	if !strings.Contains(stripANSI(m.View()), "BOTTOM_NOTE_MS") {
		t.Fatalf("expected mouse wheel in full-screen viewer to scroll to BOTTOM_NOTE_MS, got:\n%s", stripANSI(m.View()))
	}
}

func TestPlanIconAndConfirmedSpaceTransitions(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	plan := model.NewPlan("pln01", "OAuth PKCE", "Plan details", "https://github.com/poltio/issues/issues/42", "claude", now)
	st, loc := setupTestStore(t, plan)

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})
	view := stripANSI(m.View())
	if !strings.Contains(view, "\uf02d") {
		t.Fatalf("expected Nerd Font book glyph \\uf02d in plan row, got:\n%s", view)
	}
	for _, diamond := range []string{"◇", "◈", "◆"} {
		if strings.Contains(view, diamond) {
			t.Fatalf("did not expect diamond glyph %q in view", diamond)
		}
	}

	// Space on pending plan asks confirmation; 'n' cancels without writing.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeySpace})
	if !strings.Contains(strings.ToLower(stripANSI(m.View())), "active manually") {
		t.Fatalf("expected manual active confirmation prompt, got:\n%s", stripANSI(m.View()))
	}
	m = updateModel(t, m, keyRune('n'))
	got, _ := st.Get("pln01")
	if got.Status != model.StatusPending {
		t.Fatalf("expected pending after cancel, got %q", got.Status)
	}

	// Space + 'y' moves pending -> active; second Space + 'y' moves active -> done.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeySpace})
	m = updateModel(t, m, keyRune('y'))
	got, _ = st.Get("pln01")
	if got.Status != model.StatusActive || got.History[len(got.History)-1].Action != "activated" {
		t.Fatalf("expected active/activated after confirm, got %+v", got)
	}
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeySpace})
	if !strings.Contains(strings.ToLower(stripANSI(m.View())), "done manually") {
		t.Fatalf("expected manual done confirmation prompt, got:\n%s", stripANSI(m.View()))
	}
	m = updateModel(t, m, keyRune('y'))
	got, _ = st.Get("pln01")
	if got.Status != model.StatusDone || got.History[len(got.History)-1].Action != "completed" {
		t.Fatalf("expected done/completed after second confirm, got %+v", got)
	}
}

func TestViewerPlanChipsOpenIssueAndEditorPreservesPlanFields(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	plan := model.NewPlan("pln02", "Linked Plan", "Body text", "https://github.com/poltio/issues/issues/42", "claude", now)
	plan.Status = model.StatusActive
	badPlan := model.NewPlan("pln03", "Bad URL Plan", "Body", "file:///etc/passwd", "claude", now.Add(-time.Minute))
	task := model.NewPrompt("tsk01", "Plain Task", "Body", "user", now.Add(-2*time.Minute))
	st, loc := setupTestStore(t, plan, badPlan, task)

	var opened []string
	m := tui.NewModel(st, loc).WithURLOpener(func(u string) error {
		opened = append(opened, u)
		return nil
	})
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})

	// Enter detail viewer on Linked Plan -> renders plan/active/poltio/issues#42 and footer "o issue".
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	view := stripANSI(m.View())
	for _, want := range []string{"plan", "active", "poltio/issues#42", "o issue"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in plan viewer, got:\n%s", want, view)
		}
	}
	// Press 'o' -> opens full GitHub URL.
	m = updateModel(t, m, keyRune('o'))
	if len(opened) != 1 || opened[0] != "https://github.com/poltio/issues/issues/42" {
		t.Fatalf("expected opener called with issue URL, got %v", opened)
	}

	// Edit plan via 'e' and save -> preserves Kind, Status, and Issue.
	m = updateModel(t, m, keyRune('e'))
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	saved, _ := st.Get("pln02")
	if !saved.IsPlan() || saved.Status != model.StatusActive || saved.Issue != "https://github.com/poltio/issues/issues/42" {
		t.Fatalf("expected editor save to preserve plan fields, got %+v", saved)
	}

	// Select Bad URL Plan and Plain Task: pressing 'o' must NOT invoke opener, and task footer omits "o issue".
	m = updateModel(t, m, keyRune('j'))
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = updateModel(t, m, keyRune('o'))
	if len(opened) != 1 {
		t.Fatalf("expected non-http(s) issue URL not to invoke opener, got %v", opened)
	}
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m = updateModel(t, m, keyRune('j'))
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if strings.Contains(stripANSI(m.View()), "o issue") {
		t.Fatalf("did not expect 'o issue' footer hint on item without issue")
	}
	m = updateModel(t, m, keyRune('o'))
	if len(opened) != 1 {
		t.Fatalf("expected empty issue URL not to invoke opener, got %v", opened)
	}
}

func TestPlanOverdueBadgeAndNarrowViewerConfirmRefresh(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	past := now.Add(-1 * time.Hour)
	plan := model.NewPlan("pln04", "Overdue Plan", "Body", "", "claude", now)
	plan.Due = &past
	st, loc := setupTestStore(t, plan)

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 90, Height: 28})
	if !strings.Contains(stripANSI(m.View()), "OVERDUE") {
		t.Fatalf("expected OVERDUE badge for pending plan in list, got:\n%s", stripANSI(m.View()))
	}

	// Open narrow full-screen viewer (< 110 cols), press Space + 'y' -> viewer refreshes to "active".
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeySpace})
	m = updateModel(t, m, keyRune('y'))
	if !m.InViewer() || !strings.Contains(stripANSI(m.View()), "active") {
		t.Fatalf("expected narrow viewer to refresh to active after confirm, got:\n%s", stripANSI(m.View()))
	}
}

func leftClick(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
}

func findLineY(t *testing.T, view, substr string) int {
	t.Helper()
	lines := strings.Split(stripANSI(view), "\n")
	for y := 1; y < len(lines); y++ {
		if strings.Contains(lines[y], substr) {
			return y
		}
	}
	t.Fatalf("substring %q not found in view:\n%s", substr, stripANSI(view))
	return -1
}

func TestMouseClickSplitPaneSelectsTaskAndPlan(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	task := model.NewPrompt("tsk001", "Open Task Alpha", "Task alpha unique body.", "user", now.Add(-10*time.Minute))
	plan := model.NewPlan("pln001", "Active Plan Beta", "Plan beta unique body.", "", "claude", now.Add(-20*time.Minute))
	plan.Status = model.StatusActive
	done := model.NewPrompt("don001", "Done Task Gamma", "Done gamma unique body.", "user", now.Add(-30*time.Minute))
	done.Status = model.StatusDone

	st, loc := setupTestStore(t, task, plan, done)
	m := updateModel(t, tui.NewModel(st, loc), tea.WindowSizeMsg{Width: 120, Height: 28})
	planY, doneY := findLineY(t, m.View(), "Active Plan Beta"), findLineY(t, m.View(), "Done Task Gamma")

	m = updateModel(t, m, leftClick(10, planY))
	if m.InViewer() || m.IsPreviewFocused() || !strings.Contains(stripANSI(m.View()), "Plan beta unique body.") {
		t.Fatalf("expected split-pane click to select plan in left pane")
	}
	m = updateModel(t, m, leftClick(10, doneY))
	if m.InViewer() || !strings.Contains(stripANSI(m.View()), "Done gamma unique body.") {
		t.Fatalf("expected split-pane click to select completed task")
	}
}

func TestMouseClickSplitPaneRightPaneFocusAndLeftUnfocus(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	st, loc := setupTestStore(t, model.NewPrompt("tsk001", "Task One", "Task one body.", "user", now))
	m := updateModel(t, tui.NewModel(st, loc), tea.WindowSizeMsg{Width: 120, Height: 28})

	m = updateModel(t, m, leftClick(90, 6))
	if !m.IsPreviewFocused() {
		t.Fatalf("expected click in right preview pane to focus preview")
	}
	m = updateModel(t, m, leftClick(10, findLineY(t, m.View(), "Task One")))
	if m.IsPreviewFocused() {
		t.Fatalf("expected click in left pane to return focus to list")
	}

	emptySt, emptyLoc := setupTestStore(t)
	empty := updateModel(t, tui.NewModel(emptySt, emptyLoc), tea.WindowSizeMsg{Width: 120, Height: 28})
	if updateModel(t, empty, leftClick(90, 6)).IsPreviewFocused() {
		t.Fatalf("expected click in right pane with empty list not to focus preview")
	}
}

func TestMouseClickNarrowOpensViewer(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	task := model.NewPrompt("tsk001", "First Narrow Task", "First narrow body.", "user", now.Add(-10*time.Minute))
	plan := model.NewPlan("pln001", "Second Narrow Plan", "Second narrow plan body.", "", "claude", now.Add(-20*time.Minute))

	st, loc := setupTestStore(t, task, plan)
	m := updateModel(t, tui.NewModel(st, loc), tea.WindowSizeMsg{Width: 90, Height: 24})
	m = updateModel(t, m, leftClick(12, findLineY(t, m.View(), "Second Narrow Plan")))
	if !m.InViewer() || !strings.Contains(stripANSI(m.View()), "Second narrow plan body.") {
		t.Fatalf("expected single-click in narrow mode to open detail viewer for clicked plan")
	}
}

func TestMouseClickIgnoresNonRowTargetsAndOtherModes(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	first := model.NewPrompt("tsk001", "First Item", "First unique body.", "user", now.Add(-10*time.Minute))
	second := model.NewPrompt("tsk002", "Second Item", "Second unique body.", "user", now.Add(-20*time.Minute))
	done := model.NewPrompt("don001", "Finished Item", "Finished unique body.", "user", now.Add(-30*time.Minute))
	done.Status = model.StatusDone

	st, loc := setupTestStore(t, first, second, done)
	m := updateModel(t, tui.NewModel(st, loc), tea.WindowSizeMsg{Width: 120, Height: 28})
	view := m.View()
	openHdrY, doneHdrY, secondY := findLineY(t, view, "OPEN (2)"), findLineY(t, view, "COMPLETED (1)"), findLineY(t, view, "Second Item")

	ignored := []tea.MouseMsg{
		leftClick(10, 0), leftClick(10, 1), leftClick(10, 2),
		leftClick(10, openHdrY), leftClick(10, doneHdrY),
		leftClick(0, secondY), leftClick(49, secondY), leftClick(50, secondY),
		leftClick(10, 26), leftClick(10, 27),
		{X: 10, Y: secondY, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft},
		{X: 10, Y: secondY, Action: tea.MouseActionPress, Button: tea.MouseButtonRight},
	}
	for i, msg := range ignored {
		m = updateModel(t, m, msg)
		if m.InViewer() || !strings.Contains(stripANSI(m.View()), "First unique body.") {
			t.Fatalf("case %d (%+v): expected click to be ignored", i, msg)
		}
	}

	m = updateModel(t, updateModel(t, updateModel(t, m, keyRune('?')), leftClick(10, secondY)), tea.KeyMsg{Type: tea.KeyEsc})
	if m.InViewer() || !strings.Contains(stripANSI(m.View()), "First unique body.") {
		t.Fatalf("expected click while in help overlay to be ignored")
	}
	if updateModel(t, updateModel(t, m, tea.WindowSizeMsg{Width: 30, Height: 8}), leftClick(5, 4)).InViewer() {
		t.Fatalf("expected click in undersized terminal to be ignored")
	}
}

func setupScrolledModel(t *testing.T, n, width, height int, clock func() time.Time) tui.Model {
	t.Helper()
	base := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	prompts := make([]model.Prompt, 0, n)
	for i := range n {
		prompts = append(prompts, model.NewPrompt(
			fmt.Sprintf("scr%03d", i),
			fmt.Sprintf("Scroll Item %02d", i),
			fmt.Sprintf("Unique scroll body %02d.", i),
			"user",
			base.Add(-time.Duration(i)*time.Minute),
		))
	}
	st, loc := setupTestStore(t, prompts...)
	m := tui.NewModel(st, loc)
	if clock != nil {
		m = m.WithClock(clock)
	}
	return updateModel(t, m, tea.WindowSizeMsg{Width: width, Height: height})
}

func scrollItemNumAtLine(t *testing.T, view string, y, n int) string {
	t.Helper()
	lines := strings.Split(stripANSI(view), "\n")
	for i := range n {
		if strings.Contains(lines[y], fmt.Sprintf("Scroll Item %02d", i)) {
			return fmt.Sprintf("%02d", i)
		}
	}
	t.Fatalf("could not find a Scroll Item on line %d:\n%s", y, stripANSI(view))
	return ""
}

func TestMouseClickScrolledListSelectsCorrectVisibleRow(t *testing.T) {
	m := setupScrolledModel(t, 15, 120, 12, nil) // paneH=11, listH=7
	for range 8 {
		m = updateModel(t, m, keyRune('j'))
	}
	targetY := 9 // last visible row inside pane (Y=3..9)
	targetNum := scrollItemNumAtLine(t, m.View(), targetY, 15)

	m = updateModel(t, m, leftClick(10, targetY))
	wantBody := fmt.Sprintf("Unique scroll body %s.", targetNum)
	if !strings.Contains(stripANSI(m.View()), wantBody) {
		t.Fatalf("expected clicking scrolled row Y=%d to select item %s (%q), got:\n%s", targetY, targetNum, wantBody, stripANSI(m.View()))
	}
}

func TestMouseDoubleClickOpensViewerInSplitPane(t *testing.T) {
	base := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	now := base
	task := model.NewPrompt("tsk001", "Double Click Task", "Double click task body.", "user", base.Add(-10*time.Minute))
	plan := model.NewPlan("pln001", "Double Click Plan", "Double click plan body.", "", "claude", base.Add(-20*time.Minute))

	st, loc := setupTestStore(t, task, plan)
	m := tui.NewModel(st, loc).WithClock(func() time.Time { return now })
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 28})

	view := m.View()
	taskY := findLineY(t, view, "Double Click Task")
	planY := findLineY(t, view, "Double Click Plan")

	// 1. Two clicks on the same task row 200ms apart -> opens full-screen viewer.
	m = updateModel(t, m, leftClick(10, taskY))
	if m.InViewer() {
		t.Fatalf("expected first click in split-pane not to open viewer")
	}
	now = now.Add(200 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, taskY))
	if !m.InViewer() || !strings.Contains(stripANSI(m.View()), "Double click task body.") {
		t.Fatalf("expected double-click within 400ms to open viewer for task")
	}

	// 2. Exit viewer, click plan row, wait 500ms (> 400ms), click again -> stays in list.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m = updateModel(t, m, leftClick(10, planY))
	now = now.Add(500 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, planY))
	if m.InViewer() {
		t.Fatalf("expected clicks > 400ms apart not to trigger double-click")
	}

	// 3. Click row A then row B within 150ms -> selects row B without opening viewer.
	m = updateModel(t, m, leftClick(10, taskY))
	now = now.Add(150 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, planY))
	if m.InViewer() || !strings.Contains(stripANSI(m.View()), "Double click plan body.") {
		t.Fatalf("expected quick click on different row to select it without opening viewer")
	}

	// 4. Scrolled list: double-click at bottom visible row where click 1 re-centers the list.
	sm := setupScrolledModel(t, 15, 120, 12, func() time.Time { return now })
	targetY := 9
	targetNum := scrollItemNumAtLine(t, sm.View(), targetY, 15)
	sm = updateModel(t, sm, leftClick(10, targetY))
	now = now.Add(150 * time.Millisecond)
	sm = updateModel(t, sm, leftClick(10, targetY))
	wantBody := fmt.Sprintf("Unique scroll body %s.", targetNum)
	if !sm.InViewer() || !strings.Contains(stripANSI(sm.View()), wantBody) {
		t.Fatalf("expected double-click on scrolled row to open first-clicked item (%q), InViewer=%v", wantBody, sm.InViewer())
	}
}

func TestMouseDoubleClickResetOnRightPaneOrKeyPress(t *testing.T) {
	base := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	now := base
	a := model.NewPrompt("tsk001", "Item A", "Body A.", "user", base.Add(-10*time.Minute))
	b := model.NewPrompt("tsk002", "Item B", "Body B.", "user", base.Add(-20*time.Minute))

	st, loc := setupTestStore(t, a, b)
	m := tui.NewModel(st, loc).WithClock(func() time.Time { return now })
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 28})
	rowAY := findLineY(t, m.View(), "Item A")

	// 1. Click row A -> click right pane -> click row A within 200ms => must NOT open viewer.
	m = updateModel(t, m, leftClick(10, rowAY))
	now = now.Add(100 * time.Millisecond)
	m = updateModel(t, m, leftClick(90, 6))
	now = now.Add(100 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, rowAY))
	if m.InViewer() {
		t.Fatalf("expected clicking right pane to reset double-click tracking")
	}

	// 2. Click row A -> press j then k -> click row A within 200ms => must NOT open viewer.
	now = now.Add(500 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, rowAY))
	now = now.Add(100 * time.Millisecond)
	m = updateModel(t, m, keyRune('j'))
	m = updateModel(t, m, keyRune('k'))
	now = now.Add(100 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, rowAY))
	if m.InViewer() {
		t.Fatalf("expected keyboard navigation to reset double-click tracking")
	}

	// 3. Click row A -> mouse wheel scroll -> click row A within 200ms => must NOT open viewer.
	now = now.Add(500 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, rowAY))
	now = now.Add(100 * time.Millisecond)
	m = updateModel(t, m, tea.MouseMsg{X: 10, Y: rowAY, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	now = now.Add(100 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, rowAY))
	if m.InViewer() {
		t.Fatalf("expected mouse wheel scroll to reset double-click tracking")
	}

	// 4. Click row A -> window resize -> click row A within 200ms => must NOT open viewer.
	now = now.Add(500 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, rowAY))
	now = now.Add(100 * time.Millisecond)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})
	now = now.Add(100 * time.Millisecond)
	m = updateModel(t, m, leftClick(10, rowAY))
	if m.InViewer() {
		t.Fatalf("expected window resize to reset double-click tracking")
	}
}

func TestHelpOverlayDocumentsMouseClick(t *testing.T) {
	st, loc := setupTestStore(t)
	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 28})
	m = updateModel(t, m, keyRune('?'))

	view := stripANSI(m.View())
	for _, want := range []string{"click", "double-click", "i / Y", "toggle mouse capture"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected help overlay to mention %q, got:\n%s", want, view)
		}
	}
}

func TestCopySelectedIDShortcut(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	task := model.NewPrompt("wqezc4", "Copy ID task", "Task body", "user", now)
	plan := model.NewPlan("pln777", "Copy ID plan", "Plan body", "", "claude", now.Add(-time.Hour))

	cases := []struct {
		name     string
		item     model.Prompt
		key      rune
		toViewer bool
		focusPre bool
	}{
		{"list_i_task", task, 'i', false, false},
		{"list_Y_plan", plan, 'Y', false, false},
		{"preview_i_task", task, 'i', false, true},
		{"viewer_i_task", task, 'i', true, false},
		{"viewer_Y_plan", plan, 'Y', true, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, loc := setupTestStore(t, tc.item)
			var buf bytes.Buffer
			m := tui.NewModel(st, loc).WithClipboardWriter(&buf)
			m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})
			if tc.focusPre {
				m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
			}
			if tc.toViewer {
				m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			}

			next, cmd := m.Update(keyRune(tc.key))
			m = next.(tui.Model)
			if cmd == nil {
				t.Fatalf("expected clipboard tea.Cmd on %q", tc.key)
			}
			cmd()

			wantB64 := base64.StdEncoding.EncodeToString([]byte(tc.item.ID))
			if !strings.Contains(buf.String(), wantB64) {
				t.Fatalf("expected OSC 52 payload containing %q, got %q", wantB64, buf.String())
			}
			wantToast := "Copied ID: " + tc.item.ID
			if !strings.Contains(stripANSI(m.View()), wantToast) {
				t.Fatalf("expected toast %q in footer, got:\n%s", wantToast, stripANSI(m.View()))
			}
		})
	}

	// Empty list should safely no-op.
	emptySt, emptyLoc := setupTestStore(t)
	m := updateModel(t, tui.NewModel(emptySt, emptyLoc), tea.WindowSizeMsg{Width: 120, Height: 24})
	if _, cmd := m.Update(keyRune('i')); cmd != nil {
		t.Fatalf("expected nil cmd when copying ID on empty list")
	}
}

func findTopBorderIDCol(t *testing.T, view, id string) int {
	t.Helper()
	top := strings.Split(stripANSI(view), "\n")[0]
	idx := strings.Index(top, id)
	if idx < 0 {
		t.Fatalf("ID %q not found in top border: %q", id, top)
	}
	return lipgloss.Width(top[:idx])
}

func TestMouseClickTopRightIDCopiesID(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	p := model.NewPrompt("wqezc4", "Clickable ID Task", "Body text", "user", now)

	// 1. Split-pane preview top-right ID click.
	st, loc := setupTestStore(t, p)
	var buf bytes.Buffer
	m := tui.NewModel(st, loc).WithClipboardWriter(&buf)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})

	idCol := findTopBorderIDCol(t, m.View(), p.ID)
	// Clicking title area on Y=0 in right pane should focus preview without copying.
	next, cmd := m.Update(leftClick(idCol-15, 0))
	m = next.(tui.Model)
	if cmd != nil {
		t.Fatalf("expected clicking non-ID header area not to copy")
	}
	if !m.IsPreviewFocused() {
		t.Fatalf("expected clicking right pane header to focus preview")
	}

	// Clicking directly on the ID copies it.
	next, cmd = m.Update(leftClick(idCol+1, 0))
	m = next.(tui.Model)
	if cmd == nil {
		t.Fatalf("expected clicking top-right ID in split-pane to return clipboard cmd")
	}
	cmd()
	wantB64 := base64.StdEncoding.EncodeToString([]byte(p.ID))
	if !strings.Contains(buf.String(), wantB64) {
		t.Fatalf("expected OSC 52 payload for ID %q, got %q", p.ID, buf.String())
	}
	if !strings.Contains(stripANSI(m.View()), "Copied ID: "+p.ID) {
		t.Fatalf("expected toast for copied ID in split-pane")
	}

	// 2. Full-screen viewer top-right ID click.
	buf.Reset()
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.InViewer() {
		t.Fatalf("expected viewer mode")
	}
	viewerIDCol := findTopBorderIDCol(t, m.View(), p.ID)
	if _, missCmd := m.Update(leftClick(5, 0)); missCmd != nil {
		t.Fatalf("expected clicking viewer title area not to copy")
	}
	next, cmd = m.Update(leftClick(viewerIDCol+2, 0))
	m = next.(tui.Model)
	if cmd == nil {
		t.Fatalf("expected clicking top-right ID in viewer to return clipboard cmd")
	}
	cmd()
	if !strings.Contains(buf.String(), wantB64) {
		t.Fatalf("expected OSC 52 payload for ID %q in viewer, got %q", p.ID, buf.String())
	}
}

func TestToggleMouseCapture(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	st, loc := setupTestStore(t, model.NewPrompt("ms0001", "Mouse Toggle", "Body", "user", now))
	m := updateModel(t, tui.NewModel(st, loc), tea.WindowSizeMsg{Width: 120, Height: 24})

	next, cmd := m.Update(keyRune('m'))
	m = next.(tui.Model)
	if cmd == nil {
		t.Fatalf("expected tea.DisableMouse cmd on first 'm'")
	}
	if !strings.Contains(stripANSI(m.View()), "Mouse text selection enabled") {
		t.Fatalf("expected mouse selection toast, got:\n%s", stripANSI(m.View()))
	}

	next, cmd = m.Update(keyRune('m'))
	m = next.(tui.Model)
	if cmd == nil {
		t.Fatalf("expected tea.EnableMouseCellMotion cmd on second 'm'")
	}
	if !strings.Contains(stripANSI(m.View()), "Mouse clicks & scroll enabled") {
		t.Fatalf("expected mouse clicks toast, got:\n%s", stripANSI(m.View()))
	}
}
