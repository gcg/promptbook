package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/tui"
)

func TestWatcherEmitsOnExternalWrite(t *testing.T) {
	st, _ := setupTestStore(t)

	ch, stop, err := tui.StartWatcher(st.PromptsDir(), 40*time.Millisecond)
	if err != nil {
		t.Fatalf("StartWatcher: %v", err)
	}
	defer func() {
		if err := stop(); err != nil {
			t.Errorf("stop watcher: %v", err)
		}
	}()

	// External atomic write via store.Save (temp file + rename) should debounce into a change event.
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	p := model.NewPrompt("ext001", "External prompt", "Created by agent", "claude", now)
	if err := st.Save(&p); err != nil {
		t.Fatalf("st.Save: %v", err)
	}

	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatalf("watcher channel closed unexpectedly")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for PromptsChangedMsg after external write")
	}

	// Verify direct file write also triggers, and stop closes channel cleanly.
	rawPath := filepath.Join(st.PromptsDir(), "manual.md")
	if err := os.WriteFile(rawPath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatalf("watcher channel closed unexpectedly on second write")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for PromptsChangedMsg after direct write")
	}

	if err := stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	// Channel must be closed after stop.
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatalf("expected watcher channel to be closed after stop")
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("watcher channel did not close after stop")
	}
}

func TestReloadPreservesActiveEditorBuffer(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	orig := model.NewPrompt("ed0001", "Original title", "Original body", "user", now)
	st, loc := setupTestStore(t, orig)

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})

	// Open prompt in editor ('e') and navigate to body (4 tabs: title->priority->agent->due->body).
	m = updateModel(t, m, keyRune('e'))
	if !m.InEditor() {
		t.Fatalf("expected InEditor() == true after pressing 'e'")
	}
	for range 4 {
		m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyTab})
	}
	// Type unsaved edits into the body.
	for _, r := range " UNSAVED-LOCAL-EDIT" {
		m = updateModel(t, m, keyRune(r))
	}

	// Externally modify the same prompt on disk.
	disk := orig
	disk.Body = "Updated externally on disk by claude"
	disk.AppendHistory("claude", "updated", "external edit", now.Add(5*time.Minute))
	if err := st.Save(&disk); err != nil {
		t.Fatalf("external st.Save: %v", err)
	}

	// Deliver PromptsChangedMsg while editor is active.
	m = updateModel(t, m, tui.PromptsChangedMsg{})

	if !m.InEditor() {
		t.Fatalf("expected editor to remain open on external change")
	}
	view := stripANSI(m.View())
	if !strings.Contains(view, "UNSAVED-LOCAL-EDIT") {
		t.Fatalf("expected unsaved editor buffer to be preserved, got:\n%s", view)
	}
	if !strings.Contains(strings.ToLower(view), "changed on disk") {
		t.Fatalf("expected non-destructive external-change notice banner in editor view, got:\n%s", view)
	}

	// Saving from the editor must write the preserved local buffer, not the overwritten disk body.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.InEditor() {
		t.Fatalf("expected editor to close after ctrl+s")
	}
	saved, err := st.Get("ed0001")
	if err != nil {
		t.Fatalf("st.Get(ed0001): %v", err)
	}
	if !strings.Contains(saved.Body, "UNSAVED-LOCAL-EDIT") {
		t.Fatalf("expected saved body to retain local edits, got %q", saved.Body)
	}
}

func TestReloadUpdatesListInListView(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	first := model.NewPrompt("lst001", "Initial prompt", "Body 1", "user", now)
	st, loc := setupTestStore(t, first)

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})
	if got := len(m.VisiblePrompts()); got != 1 {
		t.Fatalf("expected 1 initial prompt, got %d", got)
	}

	// Externally save a second prompt to disk.
	second := model.NewPrompt("lst002", "Externally added prompt", "Body 2", "claude", now.Add(time.Minute))
	if err := st.Save(&second); err != nil {
		t.Fatalf("external st.Save: %v", err)
	}

	// Deliver PromptsChangedMsg in list view.
	m = updateModel(t, m, tui.PromptsChangedMsg{})

	vis := m.VisiblePrompts()
	if len(vis) != 2 {
		t.Fatalf("expected 2 prompts after reload, got %d", len(vis))
	}
	found := false
	for _, p := range vis {
		if p.ID == "lst002" && p.Title == "Externally added prompt" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected externally added prompt lst002 in visible prompts, got %+v", vis)
	}
}

func TestStartWatcherCreatesMissingPromptsDir(t *testing.T) {
	promptsDir := filepath.Join(t.TempDir(), ".promptbook", "prompts")
	ch, stop, err := tui.StartWatcher(promptsDir, 30*time.Millisecond)
	if err != nil {
		t.Fatalf("StartWatcher on missing dir: %v", err)
	}
	defer func() {
		if err := stop(); err != nil {
			t.Errorf("stop watcher: %v", err)
		}
	}()

	if err := os.WriteFile(filepath.Join(promptsDir, "new.md"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatalf("watcher channel closed unexpectedly")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for PromptsChangedMsg after write to created dir")
	}
}

func TestWatcherIgnoresTempFiles(t *testing.T) {
	st, _ := setupTestStore(t)
	ch, stop, err := tui.StartWatcher(st.PromptsDir(), 30*time.Millisecond)
	if err != nil {
		t.Fatalf("StartWatcher: %v", err)
	}
	defer func() { _ = stop() }()

	tmpPath := filepath.Join(st.PromptsDir(), ".tmp-12345")
	if err := os.WriteFile(tmpPath, []byte("temp"), 0o644); err != nil {
		t.Fatalf("WriteFile(.tmp-12345): %v", err)
	}
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatalf("expected watcher to ignore .tmp-* files, but got PromptsChangedMsg")
		}
	case <-time.After(120 * time.Millisecond):
		// expected: no event emitted
	}
}

func TestStartWatcherDirsWatchesPlansDir(t *testing.T) {
	st, _ := setupTestStore(t)
	ch, stop, err := tui.StartWatcherDirs([]string{st.PromptsDir(), st.PlansDir()}, 30*time.Millisecond)
	if err != nil {
		t.Fatalf("StartWatcherDirs: %v", err)
	}
	defer func() { _ = stop() }()

	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	plan := model.NewPlan("pln001", "Watched plan", "body", "", "claude", now)
	if err := st.Save(&plan); err != nil {
		t.Fatalf("st.Save(plan): %v", err)
	}
	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatalf("watcher channel closed unexpectedly")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for PromptsChangedMsg after plan write")
	}
}

func TestWatcherRecoversAfterDirRemovedAndRecreated(t *testing.T) {
	st, _ := setupTestStore(t)
	ch, stop, err := tui.StartWatcherDirsWithPoll([]string{st.PromptsDir(), st.PlansDir()}, 25*time.Millisecond, 80*time.Millisecond)
	if err != nil {
		t.Fatalf("StartWatcherDirsWithPoll: %v", err)
	}
	defer func() { _ = stop() }()

	// Simulate git merge/checkout removing the prompts directory completely.
	if err := os.RemoveAll(st.PromptsDir()); err != nil {
		t.Fatalf("RemoveAll(prompts): %v", err)
	}
	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatalf("watcher channel closed unexpectedly after dir removal")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for PromptsChangedMsg after dir removal")
	}

	// Recreate prompts directory (new inode) and write a prompt file.
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	p := model.NewPrompt("mrg001", "After merge", "Restored by git merge", "user", now)
	if err := st.Save(&p); err != nil {
		t.Fatalf("st.Save after recreate: %v", err)
	}
	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatalf("watcher channel closed unexpectedly after recreate")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for PromptsChangedMsg after dir recreate")
	}

	// Subsequent writes to the recreated directory must also be detected.
	p2 := model.NewPrompt("mrg002", "Second after merge", "Follow-up", "user", now.Add(time.Minute))
	if err := st.Save(&p2); err != nil {
		t.Fatalf("st.Save second: %v", err)
	}
	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatalf("watcher channel closed unexpectedly on second write")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for PromptsChangedMsg on second write after recreate")
	}
}

func TestManualRefreshKeyReloadsFromDisk(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	first := model.NewPrompt("ref001", "Initial", "Body 1", "user", now)
	st, loc := setupTestStore(t, first)

	m := tui.NewModel(st, loc)
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 28})
	if got := len(m.VisiblePrompts()); got != 1 {
		t.Fatalf("expected 1 initial prompt, got %d", got)
	}

	// Write a second prompt externally without sending PromptsChangedMsg.
	second := model.NewPrompt("ref002", "Added on branch", "Body 2", "agy", now.Add(time.Minute))
	if err := st.Save(&second); err != nil {
		t.Fatalf("st.Save: %v", err)
	}

	// Pressing 'r' in list view reloads immediately and shows confirmation.
	m = updateModel(t, m, keyRune('r'))
	if got := len(m.VisiblePrompts()); got != 2 {
		t.Fatalf("expected 2 prompts after pressing 'r', got %d", got)
	}
	if view := stripANSI(m.View()); !strings.Contains(view, "Refreshed") {
		t.Fatalf("expected Refreshed toast after pressing 'r', got:\n%s", view)
	}

	// Open viewer and update the selected prompt externally, then press 'r' in viewer.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.InViewer() {
		t.Fatalf("expected viewer mode after enter")
	}
	updated := first
	updated.Body = "Updated body after git pull"
	if err := st.Save(&updated); err != nil {
		t.Fatalf("st.Save updated: %v", err)
	}
	m = updateModel(t, m, keyRune('r'))
	if view := stripANSI(m.View()); !strings.Contains(view, "Updated body after git pull") {
		t.Fatalf("expected viewer to reflect refreshed body, got:\n%s", view)
	}
}
