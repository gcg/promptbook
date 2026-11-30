# Promptbook TUI Redesign — Design Spec

**Date:** 2026-11-30
**Status:** Draft (pending review)

## Intent & Why

Promptbook's current TUI is functional but feels cramped and visually rigid:
- Priority badges (`[high]`, `[normal]`, `[low]`) and ASCII checkboxes (`[ ]`, `[x]`) consume up to 13 columns per row, truncating prompt titles aggressively even in split-pane mode.
- The color palette hardcodes hex colors (notably a loud solid indigo top bar and fixed slate borders/backgrounds) instead of inheriting the user's terminal or tmux colorscheme.
- Nested ANSI resets inside selected rows break row highlight backgrounds mid-line.
- The interface is purely passive for common quick actions (changing priority, copying a prompt, or switching pane focus requires extra steps).

The goal of this redesign is to make Promptbook feel like a calm, cohesive, terminal-native product: generous breathing room for titles, automatic harmony with whatever terminal/tmux theme the user runs, rock-solid border alignment at every terminal size, and a few high-leverage keyboard interactions that make daily use feel effortless.

## Goals, Non-Goals, and Anti-Goals

### Goals
- **Reclaim horizontal and vertical space:** Replace verbose text priority badges with 1-cell colored circles (`●`) + a footer legend, replace `[ ]`/`[x]` with `○`/`✓`, and embed pane titles/status into the top border instead of spending a dedicated header bar.
- **Inherit terminal/tmux themes automatically:** Use terminal-native ANSI 0–15 colors and terminal default foreground/background everywhere in the TUI chrome, while keeping Glamour Markdown rendering adaptive to dark/light backgrounds.
- **Zero broken borders:** Compute every pane border, title bar, and row programmatically using display width (`lipgloss.Width` / `x/ansi`), verified by automated width-alignment tests across narrow, wide, and Unicode inputs.
- **Add lightweight power-user actions:** Inline priority cycling (`p`), OSC 52 clipboard copy (`y`), and `Tab` pane-focus toggling in split-pane mode.
- **Unify all TUI screens:** Apply the same ANSI-native palette, titled rounded panes, and circle focus markers to Editor, Settings, Onboarding, and Help screens.

### Non-Goals
- Adding new external Go dependencies (all needed packages — `lipgloss`, `x/ansi`, `go-osc52/v2` — are already in `go.mod`).
- Changing the `.promptbook/` file format, CLI commands, or agent filtering contract.
- Adding mouse-only features, animations/spinners, or background daemons.
- Launching `$EDITOR` (must remain built-in Glamour viewer + in-app Markdown editor).

### Anti-Goals (What Would Make This a Failure)
- **Triangles anywhere in the UI** — the user explicitly rejected triangle glyphs (`▲`, `▽`, `▸`). Use circles (`●`/`○`) and bars (`▎`) instead.
- **Misaligned or broken right borders** at any terminal width or with ANSI-styled / Unicode content.
- **Hardcoded hex background blocks** that clash with tmux, Catppuccin, Gruvbox, Solarized, or light terminal themes.
- **Breaking narrow tmux panes (`< 110` cols)** or regressing existing keybindings (`j`/`k`, `enter`, `esc`, `space`, `n`, `e`, `d`, `f`, `/`, `s`, `,`, `?`, `q`).

## Constraints

- **Go & Charm stack:** Go 1.27, Bubble Tea v1.3, Bubbles v1.0, Lip Gloss v1.1, Glamour v1.0.
- **Responsive breakpoint:** Narrow single-pane layout for `width < splitBreakpoint` (default `110` cols); split-pane layout for `width >= splitBreakpoint`.
- **Dark/light adaptation:** Glamour Markdown continues to use `lipgloss.HasDarkBackground()` (`"dark"` vs `"light"`).
- **Documentation & screenshots:** Per `AGENTS.md`, `README.md` and `docs/screenshots/tui-dark.png` / `docs/screenshots/tui-light.png` must be updated to reflect the redesigned UI.
- **PR size policy:** Target under 300 changed lines (hard limit 500) per PR; split into sequential, independently buildable/testable PRs if needed.

---

## Visual & Interaction Design

### 1. Terminal-Native ANSI Palette (User-requested, exact mapping is our call)

Replace all hardcoded hex `AdaptiveColor` values in `internal/tui/styles.go` with ANSI 0–15 palette indices and terminal defaults:

| Role | Style | Rationale |
|---|---|---|
| Default text / canvas | Terminal default (`NoColor`) | Respects user's terminal background & transparency |
| Focused border & primary accent | ANSI `4` (Blue) or `6` (Cyan) — **our call:** ANSI `4` (Blue) for active border & brand accent, ANSI `6` (Cyan) for `@agent` & filter/sort values | Distinct, universally legible in both dark and light 16-color themes |
| Unfocused border & rules | ANSI `8` (Bright Black / muted gray) | Subtle framing without visual heaviness |
| Muted / secondary text | `Faint(true)` or ANSI `8` | Clean hierarchy on both dark and light backgrounds |
| Priority High (`●`) & Danger/Overdue | ANSI `1` (Red) | Universal urgency cue |
| Priority Normal (`●`) & Due today | ANSI `3` (Yellow) | Warm, distinct from high and low |
| Priority Low (`●`) | ANSI `4` (Blue) | Calm, low urgency |
| Completed check (`✓`), Progress fill (`█`), Toast success | ANSI `2` (Green) | Clear completion/confirmation cue |
| Selected row | Left accent bar `▎` (ANSI `4`, Bold) + Bold title text (no fragile full-line hex background that breaks on nested resets) | Crisp focus indicator that works on 16-color, light, dark, and transparent terminals without ANSI-reset bleed |
| Markdown editor syntax highlighting | ANSI 0–15 equivalents (headings ANSI `4` bold, code ANSI `3`, bullets/links ANSI `6`, quotes/syntax ANSI `8`) | Matches the rest of the terminal-native palette |

### 2. Titled Rounded Pane Chrome & Border Alignment Guarantee (User-decided)

Remove the full-width top header bar. Every primary view renders inside rounded bordered panes (`╭`, `─`, `╮`, `│`, `╰`, `╯`) with titles embedded in the top border:

- **Shared `renderTitledPane(leftTitle, rightMeta, body string, width, height int, focused bool) string` helper:**
  - Top border: `╭─ <leftTitle> ──...── <rightMeta> ─╮` (if `rightMeta` is empty: `╭─ <leftTitle> ──...──╮`).
  - Both `leftTitle` and `rightMeta` are measured with `lipgloss.Width(...)` and truncated with `ansi.Truncate` if the available horizontal span is tighter than their combined width.
  - Interior rows: `body` is split into lines; each line is truncated with `ansi.Truncate(line, innerWidth, "")` if wider than `innerWidth = width - 4` (accounting for `│ ` and ` │`), then right-padded with spaces to exact display width `innerWidth`.
  - Vertical height: padded with empty interior lines or clipped to exact `innerHeight = height - 2` lines so left and right panes in split-pane mode always have identical height and aligned bottom borders.
  - Bottom border: `╰` + `strings.Repeat("─", width-2)` + `╯`.
  - **Invariant:** Every rendered line of a pane has `lipgloss.Width(line) == width`.

- **Pane titles:**
  - **Prompts pane (wide left pane & narrow list mode):**
    - Left title: `promptbook · <repo>` (bold accent `promptbook` + muted `· <repo>`).
    - Right meta: completion progress bar `█░░░ done/total` (4-cell bar using `█` in ANSI green and `░` in ANSI 8, computed from `m.all` so it reflects overall notebook progress even while filtered; when `total == 0`, show `0/0`).
  - **Preview pane (wide right pane & narrow `modeViewer`):**
    - Left title: selected prompt's title (or `Preview` when none selected).
    - Right meta: `<id> · <pct>%` when the viewport is scrollable (`TotalLineCount() > Height`), or `<id>` when everything fits on screen.
  - **Secondary screens (`modeEditor`, `modeSettings`, `modeOnboarding`, `modeHelp`):**
    - Use `renderTitledPane` with appropriate titles (`New Prompt` / `Edit Prompt · <id>`, `Settings`, `Initialize Promptbook`, `Keybindings`) and full terminal width/height (`m.width`, `m.height - 1` for footer).
  - **Minimum terminal size guard (our call):** If `m.width < 40 || m.height < 10`, render a polite centered message (`Terminal too small (min 40×10)`) rather than producing garbled borders.

### 3. List Pane Layout (User-decided)

Inside the Prompts pane:
- **Sub-header line (1 line + 1 blank line):** `filter:<filter>  sort:<sort>` (and `/<query>` in accent when search is active).
- **Section headers:** `OPEN (n)` and `COMPLETED (n)` in bold muted style, separated by a blank line when both sections are present.
- **Row anatomy (1 line per prompt):**
  ```text
  ▎○ ● Fix auth race condition   @claude  20:42
   ○ ● Add pagination to list    @agy     tmrw
   ○ ● Polish CLI error messages
   ✓ ● Setup CI workflow         @claude
  ```
  - Column 1 (1 cell): `▎` (ANSI accent) on the selected row, `" "` on unselected rows.
  - Column 2 (1 cell): `○` (open, muted) or `✓` (completed, ANSI green).
  - Space (1 cell).
  - Column 3 (1 cell): `●` colored by priority (red / yellow / blue). **No triangles.**
  - Space (1 cell).
  - Column 4 (flex): Prompt title (bold on selected row, dimmed on completed rows), truncated on grapheme/display-width boundaries with `…` if needed.
  - Right-aligned metadata: `@agent` (ANSI cyan) + compact due badge (`OVERDUE` in red, `HH:MM` / `today HH:MM` in yellow, `tmrw` / `MM-DD` in muted). In narrow widths where metadata would squeeze the title below 12 cells, drop due first, then `@agent`, so the title always stays legible.
- **Scrolling:** Window the rendered lines around the cursor line so the selected row stays visible inside `innerHeight`.
- **Empty state:** Designed muted message inside the pane (`No prompts yet — press n to create one` when `len(m.all) == 0`, or `No prompts match the current filter` when filtered/searched).

### 4. Preview / Viewer Pane (User-decided)

Inside the Preview pane (both split-pane right side and narrow `modeViewer`):
- **Metadata strip (line 1):** `● <priority>` · `@<agent>` (if present) · `◷ <YYYY-MM-DD HH:MM>` (if due set, red if overdue) · `○ open` / `✓ done`, followed by a blank line.
- **Body:** Glamour-rendered Markdown wrapped to `innerWidth`. Empty body shows muted `(no description)`.
- **Activity section:** `ACTIVITY (n)` header with a horizontal `─` rule extending to `innerWidth`, followed by compact timestamped entries (`MM-DD HH:MM  actor  action — detail`, or `2006-01-02 15:04` if from a different year — **our call**).

### 5. Footer Bar & Priority Legend (User-decided)

Single line at the bottom of the screen (`width` cols):
- **Left side:**
  - When a transient status/toast message is active (e.g. `✓ Copied to clipboard`, `✓ Priority: high`, `saved <id>`): render toast (green for `✓` confirmations, red for errors, muted otherwise) + ` │ ` + key hints, truncated cleanly if needed.
  - Contextual key hints with bold key + muted label (e.g. `n new  e edit  ␣ done  p prio  y copy  tab pane  f filter  / search  ? help`). In narrow widths, prioritize the core hints and drop lower-frequency ones cleanly rather than wrapping onto a second line.
- **Right side (in list and viewer modes):**
  - Priority circle legend:
    - `width >= 90`: `● high  ● normal  ● low`
    - `60 <= width < 90`: `● hi  ● mid  ● lo`
    - `width < 60`: omitted so key hints fit on one line.
  - Separated from left hints by computed padding spaces so the footer never wraps.

### 6. New Power-User Interactions (Our call — confirmed in composite mockup)

- **`p` (Cycle priority inline):** Available in list mode (when list has focus) and `modeViewer`. Cycles `normal → high → low → normal` (or `high → normal → low → high`), saves atomically via `m.store.Save(&updated)`, appends history entry `("user", "updated", "priority -> <new>")`, reloads, preserves selection, and sets toast `✓ Priority: <new>`.
- **`y` (Copy prompt to clipboard via OSC 52):** Available in list mode and `modeViewer`. Formats selected prompt as `# <title>\n\n<body>` (or just `<title>` if body is empty). Writes OSC 52 sequence to stdout (wrapping in tmux DCS passthrough when `$TMUX` is set) via `go-osc52/v2` through a `tea.Cmd` / injectable writer so tests run headless without polluting test output. Sets toast `✓ Copied to clipboard`.
- **`Tab` (Toggle pane focus):** In split-pane mode (`m.IsSplitPane()`), `Tab` toggles `m.focusPreview` between `false` (Prompts list) and `true` (Preview viewport). Existing `Enter` (focus preview / open viewer) and `Esc` (return to list / clear search) continue to work identically. Also in split-pane mode when preview is focused, `space`, `p`, `y`, `e` remain responsive or return clearly — **our call:** allow `space`, `p`, `y`, `e`, `tab`, `esc`, `q` while preview is focused, and pass `j`/`k`/scroll keys to the viewport.

### 7. Focus Marker & Secondary Screens (Our call)

- Replace `▸` in `focusMark(active bool)` with `●` (ANSI accent) so there are zero triangles anywhere in Editor, Settings, or Onboarding.
- Update `EditorModel.View()`, `SettingsModel.View()`, `OnboardingModel.View()`, and `modeHelp` to render inside `renderTitledPane` using the ANSI palette, and update `EditorModel`'s priority display to `● <priority>` instead of `[normal]`.

---

## What's Left to the Builder

- Exact split ratio in split-pane mode (currently ~42% left / ~58% right with 1-cell gap between panes — fine to keep or tune slightly so borders + gap sum cleanly to `m.width`).
- Exact helper file organization (e.g., placing `renderTitledPane` / progress bar / OSC 52 helper in a small `internal/tui/chrome.go` or `internal/tui/layout.go` file to keep `app.go` concise).
- Exact test cases and screenshot generation script/steps to update `docs/screenshots/tui-dark.png` and `docs/screenshots/tui-light.png`.
- PR split boundaries if total diff approaches the 500-line hard limit in `AGENTS.md`.
