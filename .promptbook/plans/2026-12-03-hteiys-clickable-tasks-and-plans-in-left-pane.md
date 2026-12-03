---
id: hteiys
kind: plan
title: Clickable tasks and plans in left pane
priority: normal
agent: null
due: null
issue: https://github.com/gcg/promptbook/issues/31
status: done
created_at: 2026-12-03T11:19:26.998589+02:00
updated_at: 2026-12-03T11:37:09.462717+02:00
history:
    - at: 2026-12-03T11:19:26.998589+02:00
      actor: agy
      action: created
    - at: 2026-12-03T11:21:11.203231+02:00
      actor: agy
      action: activated
      detail: Starting implementation
    - at: 2026-12-03T11:37:09.462717+02:00
      actor: agy
      action: completed
      detail: Implemented clickable tasks and plans in left pane with double-click and right-pane focus.
---

# Clickable Tasks & Plans in Left Pane Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make task and plan rows in the left pane clickable with the mouse—selecting in split-pane mode, opening the detail viewer in narrow single-pane mode, supporting double-click to always open the detail viewer, and focusing the right preview pane on click.

**Architecture:** Extract the left-pane list entry builder and viewport slicing from `renderList` in `internal/tui/app.go` into a shared `visibleListEntries(listH int) []listEntry` helper so rendering and Y-coordinate hit-testing (`listRowAtY`) share one source of truth. Extend `updateMouse` to handle `tea.MouseActionPress` + `tea.MouseButtonLeft` for left-pane row clicks, double-click detection (using an injectable clock on `Model`), and split-pane focus switching, then document the interaction in the `?` help overlay and `README.md`.

**Tech Stack:** Go 1.27, Bubble Tea (`github.com/charmbracelet/bubbletea`), Lip Gloss (`github.com/charmbracelet/lipgloss`), standard `testing` package.

## Global Constraints

- Keep changes under the PR policy target (< 300 changed lines; hard limit 500).
- Preserve all TUI invariants from `AGENTS.md`: built-in Glamour viewer only, responsive narrow (`width < 110`) vs split-pane (`width >= 110`) behavior, and dark/light terminal adaptation.
- Update `README.md` (and `?` help overlay) for the UI interaction change; `docs/screenshots/` do not need regeneration because visual layout is unchanged.
- All tests must pass with `go test -race ./...`, `go vet ./...`, and `go build -o bin/promptbook ./cmd/promptbook`.

## Review Focus

- **Scrolled list offset drift & double-click re-centering:** When `len(entries) > listH`, hit-testing must use the exact sliced window rendered by `renderList`, and a second click at the same `(X, Y)` within 400ms after click 1 re-centers the list must open the first-clicked item instead of jumping to a new row.
- **Mouse release / motion / non-left buttons:** Only `tea.MouseActionPress` with `tea.MouseButtonLeft` triggers selection or open; release, motion, and right/middle clicks are ignored so a single click never fires twice.
- **Non-row targets:** Clicking borders, the `filter:/sort:` header, blank lines, `OPEN`/`COMPLETED` section headers, the pane separator column, or the footer must be a no-op (no panic, no selection jump).
- **Non-list modes & undersized terminal:** Clicks in `modeViewer`, `modeHelp`, `modeEditor`, `modeSearch`, `modeSettings`, `modeOnboarding`, `modeConfirmDelete`, `modeConfirmPlanStatus`, or when `width < minTermWidth || height < minTermHeight` must be ignored.
- **Stale double-click state:** Double-click tracking must reset on opening the viewer, clicking the right pane, clicking a non-row area, or pressing keys in `updateList`.

---

### Task 1: Shared List Hit-Testing, Single-Click Select/Open, and Pane Focus

**Files:**
- Modify: `internal/tui/app.go:335-361`, `internal/tui/app.go:800-868`
- Test: `internal/tui/app_test.go`

**Interfaces:**
- Produces (unexported on `Model` in `internal/tui/app.go`):
  - `type listEntry struct { promptIdx int; label string }`
  - `func (m Model) visibleListEntries(listH int) []listEntry`
  - `func (m Model) listRowAtY(y int) (int, bool)`
  - `func (m *Model) openSelectedViewer()`
- Updates `func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd)` to handle left-button press in `modeList` alongside existing wheel scrolling.

- [ ] **Step 1: Write failing tests for single-click select, narrow click-to-open, pane focus, non-row targets, and scrolled list hit-testing**

Add the following tests to `internal/tui/app_test.go`:
- `TestMouseClickSplitPaneSelectsTaskAndPlan`: create a store with an open task (`tsk001`), an active plan (`pln001`), and a completed task (`don001`); size to `120×28` (split-pane). Left-click (`Action: tea.MouseActionPress, Button: tea.MouseButtonLeft`) at `X=10` on the plan row's Y (`Y=4` or `Y=5` matching its rendered line) and verify `InViewer() == false`, `IsPreviewFocused() == false`, and `View()` right pane shows the plan's title/body. Then click the completed task row below the `COMPLETED (1)` header and verify it becomes selected.
- `TestMouseClickSplitPaneRightPaneFocusAndLeftUnfocus`: in split-pane (`120×28`), click inside the right pane (`X=90, Y=6`) -> `IsPreviewFocused() == true`. Click inside the left pane (`X=10, Y=4`) -> `IsPreviewFocused() == false`. Also verify clicking right pane when there are 0 visible prompts keeps `IsPreviewFocused() == false`.
- `TestMouseClickNarrowOpensViewer`: size to `90×24` (single-pane). Click the second visible item's row -> `InViewer() == true` and `View()` contains that item's title/body.
- `TestMouseClickIgnoresNonRowTargetsAndOtherModes`: in split-pane (`120×28`), verify no selection change or viewer open on: top border (`Y=0`), filter line (`Y=1`), blank line (`Y=2`), `OPEN` header (`Y=3`), `COMPLETED` header, left/right borders (`X=0`, `X=leftW-1`), separator column (`X=leftW`), bottom border (`Y=26`), footer (`Y=27`), `MouseActionRelease`, `MouseButtonRight`, undersized terminal (`30×8`), and while in `modeHelp` (press `?` first).
- `TestMouseClickScrolledListSelectsCorrectVisibleRow`: create 15 open prompts in a `120×12` terminal (`paneH=11`, `listH=7`). Move cursor down 8 times (`j`), then click the last visible row (`Y=9`) and verify the selected prompt matches the exact title rendered on line `9` of `stripANSI(m.View())`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -v -run TestMouseClick ./internal/tui`
Expected: FAIL (left-clicks are currently ignored by `updateMouse`).

- [ ] **Step 3: Extract `visibleListEntries`, `listRowAtY`, and `openSelectedViewer` and implement left-click handling in `internal/tui/app.go`**

In `internal/tui/app.go`:
1. Promote `listEntry` from local inside `renderList` to package-level type `type listEntry struct { promptIdx int; label string }`.
2. Add `func (m Model) visibleListEntries(listH int) []listEntry` containing the exact section-header + viewport-slicing logic currently in `renderList` (lines 817-853), returning `nil` when `len(m.visible) == 0`.
3. Update `renderList(width, height int) string` to call `entries := m.visibleListEntries(listH)`.
4. Add `func (m Model) listRowAtY(y int) (int, bool)`:
   - `paneH := max(4, m.height-1)`
   - `const listStartY = 3` (Y=0 top border, Y=1 filter/sort header, Y=2 blank line)
   - If `y < listStartY || y >= paneH-1`: return `-1, false`
   - `listH := max(1, (paneH-2)-2)`
   - `entries := m.visibleListEntries(listH)`
   - `idx := y - listStartY`
   - If `idx < 0 || idx >= len(entries) || entries[idx].promptIdx < 0`: return `-1, false`
   - Return `entries[idx].promptIdx, true`
5. Add `func (m *Model) openSelectedViewer()` that checks `m.selectedPrompt() != nil`, sets `m.mode = modeViewer`, calls `m.resizeViewer()` and `m.syncViewer()`. Reuse it in `updateList` (`enter` key handlers).
6. In `updateMouse(msg tea.MouseMsg)`:
   - Keep wheel scrolling (`MouseButtonWheelUp` / `MouseButtonWheelDown`) unchanged.
   - For `msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft`:
     - Only act when `m.mode == modeList && m.width >= minTermWidth && m.height >= minTermHeight`.
     - Compute `paneH := max(4, m.height-1)`. Ignore if `msg.Y < 0 || msg.Y >= paneH`.
     - If `m.IsSplitPane()`:
       - `leftW, _ := m.splitWidths()`
       - If `msg.X > leftW && msg.X < m.width`: if `m.selectedPrompt() != nil`, set `m.focusPreview = true`; return `m, nil`.
       - If `msg.X < 0 || msg.X >= leftW`: return `m, nil` (separator column or out-of-bounds).
       - `m.focusPreview = false`
       - If `msg.X <= 0 || msg.X >= leftW-1`: return `m, nil` (left/right border).
       - If `idx, ok := m.listRowAtY(msg.Y); ok`: set `m.statusMsg = ""`, `m.cursor = idx`, call `m.syncViewer()`.
     - Else (single-pane):
       - If `msg.X <= 0 || msg.X >= m.width-1`: return `m, nil`.
       - If `idx, ok := m.listRowAtY(msg.Y); ok`: set `m.statusMsg = ""`, `m.cursor = idx`, call `m.openSelectedViewer()`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -v -run TestMouse ./internal/tui`
Expected: PASS for all new `TestMouseClick*` tests and existing `TestMouseWheelScrollsRightPaneLeftListAndFullViewer`.

- [ ] **Step 5: Commit**

```sh
git add internal/tui/app.go internal/tui/app_test.go
git commit -m "feat(tui): make tasks and plans clickable in left pane"
```

---

### Task 2: Double-Click to Open Full-Screen Viewer

**Files:**
- Modify: `internal/tui/app.go:57-86`, `internal/tui/app.go:141-151`, `internal/tui/app.go:335-446`
- Test: `internal/tui/app_test.go`

**Interfaces:**
- Consumes: `listRowAtY(y int) (int, bool)` and `openSelectedViewer()` from Task 1.
- Produces:
  - `const doubleClickWindow = 400 * time.Millisecond`
  - `func (m Model) WithClock(fn func() time.Time) Model` (exported test helper matching `WithClipboardWriter`/`WithURLOpener`)
  - `func (m Model) nowTime() time.Time`
  - `func (m *Model) resetClickTracking()`

- [ ] **Step 1: Write failing tests for double-click detection and state resets**

Add the following tests to `internal/tui/app_test.go`:
- `TestMouseDoubleClickOpensViewerInSplitPane`: use `m.WithClock(func() time.Time { return now })` in `120×28` split-pane mode:
  1. Two clicks on the same task row 200ms apart -> `InViewer() == true` and viewer shows that task.
  2. Exit viewer (`esc`), click a plan row, advance clock 500ms (> 400ms), click the same plan row again -> `InViewer() == false` (slow second click does not open viewer).
  3. Click row A at `t`, click row B at `t+150ms` -> `InViewer() == false` and row B is selected.
  4. Scrolled list (`120×12`, 15 prompts): click the bottom visible row at `Y=9` at `t` (which selects it and re-centers the list), then click the exact same `(X, Y=9)` at `t+150ms` -> `InViewer() == true` and the opened prompt is the one clicked on click 1 (not whichever prompt scrolled into `Y=9`).
- `TestMouseDoubleClickResetOnRightPaneOrKeyPress`: in split-pane mode with injectable clock:
  1. Click row A at `t`, click right pane at `t+100ms`, click row A at `t+200ms` -> `InViewer() == false`.
  2. Click row A at `t`, press `j` then `k` at `t+100ms`, click row A at `t+200ms` -> `InViewer() == false`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -v -run TestMouseDoubleClick ./internal/tui`
Expected: FAIL (`WithClock` undefined / double-click does not open viewer).

- [ ] **Step 3: Implement double-click tracking with injectable clock in `internal/tui/app.go`**

In `internal/tui/app.go`:
1. Add `const doubleClickWindow = 400 * time.Millisecond`.
2. Add fields to `Model`: `now func() time.Time`, `lastClickPromptID string`, `lastClickX int`, `lastClickY int`, `lastClickAt time.Time`.
3. Add `func (m Model) WithClock(fn func() time.Time) Model { m.now = fn; return m }`, `func (m Model) nowTime() time.Time` (returns `m.now()` if non-nil else `time.Now()`), and `func (m *Model) resetClickTracking()` (zeros `lastClickAt` and `lastClickPromptID`).
4. Call `m.resetClickTracking()` inside `openSelectedViewer()`, inside `updateList(msg tea.KeyMsg)` at the start, and when clicking the right pane or a non-row area in `updateMouse`.
5. In `updateMouse` split-pane left-pane row click:
   - Compute `now := m.nowTime()` and `withinWindow := !m.lastClickAt.IsZero() && now.Sub(m.lastClickAt) <= doubleClickWindow`.
   - Check scrolled-list same-coordinate double-click FIRST: if `withinWindow && msg.X == m.lastClickX && msg.Y == m.lastClickY && m.lastClickPromptID != ""`:
     - If `sel := m.selectedPrompt(); sel != nil && sel.ID == m.lastClickPromptID`: call `m.openSelectedViewer()` and return `m, nil`.
   - Otherwise resolve `idx, ok := m.listRowAtY(msg.Y)`. If `!ok`: call `m.resetClickTracking()` and return `m, nil`.
   - `clickedID := m.visible[idx].ID`
   - If `withinWindow && clickedID == m.lastClickPromptID`:
     - Set `m.statusMsg = ""`, `m.cursor = idx`, call `m.openSelectedViewer()` and return `m, nil`.
   - Otherwise:
     - Set `m.statusMsg = ""`, `m.cursor = idx`, call `m.syncViewer()`.
     - Record `m.lastClickPromptID = clickedID`, `m.lastClickX = msg.X`, `m.lastClickY = msg.Y`, `m.lastClickAt = now`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -v -run TestMouse ./internal/tui`
Expected: PASS for all mouse tests.

- [ ] **Step 5: Commit**

```sh
git add internal/tui/app.go internal/tui/app_test.go
git commit -m "feat(tui): support double-click to open detail viewer"
```

---

### Task 3: Document Click Interactions in Help Overlay & README and Run Full Verification

**Files:**
- Modify: `internal/tui/app.go:752-760`
- Modify: `README.md:190-200`
- Test: `internal/tui/app_test.go`

**Interfaces:**
- Consumes: `modeHelp` rendering in `internal/tui/app.go`.

- [ ] **Step 1: Write a failing test checking the help overlay documents click and double-click**

Add `TestHelpOverlayDocumentsMouseClick` to `internal/tui/app_test.go`:
- Open `modeHelp` by sending `keyRune('?')` on a `120×28` model.
- Assert `stripANSI(m.View())` contains `"click"` and `"double-click"`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -v -run TestHelpOverlayDocumentsMouseClick ./internal/tui`
Expected: FAIL (help overlay currently only mentions mouse wheel).

- [ ] **Step 3: Update `modeHelp` in `internal/tui/app.go` and TUI Keybindings in `README.md`**

1. In `internal/tui/app.go` under `styleSection.Render("NAVIGATION")`, add:
   `"  click      select item (or open in narrow); double-click opens viewer"`
2. In `README.md` under `## TUI Keybindings` -> `### List & Viewer`, add a row for `Click` / `Double-click`:
   `| Click / Double-click | Select item (or focus preview pane); opens detail viewer in narrow mode or on double-click |`

- [ ] **Step 4: Run full verification suite**

Run:
```sh
go test -race ./...
go vet ./...
go build -o bin/promptbook ./cmd/promptbook
```
Expected: All tests pass with `-race`, `go vet` exits 0 with no warnings, and `bin/promptbook` builds cleanly.

- [ ] **Step 5: Commit**

```sh
git add internal/tui/app.go internal/tui/app_test.go README.md
git commit -m "docs(tui): document left-pane click and double-click controls"
```
