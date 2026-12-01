# Promptbook Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `promptbook`, a local CWD-aware Markdown prompt-notebook and todo CLI/TUI in Go (Charm) for both humans and AI agents, delivered as a sequence of small, reviewable, independently testable PRs.

**Architecture:** Prompts live as individual YAML-frontmatter Markdown files inside `.promptbook/prompts/`, discovered by walking up from CWD (bounded by git root or `$HOME`) with git tracking toggled via `.promptbook/.gitignore`. A shared Go domain/store core powers both a Cobra CLI (with agent filtering, Markdown/JSON output, embedded `SKILL.md` installer, and shell alias helper) and a responsive Charm Bubble Tea TUI (Glamour viewer, in-app Markdown editor, onboarding, settings, and `fsnotify` live reload).

**Tech Stack:** Go 1.27 (`github.com/gcg/promptbook`), Charm (`bubbletea`, `bubbles`, `lipgloss`, `glamour`), `spf13/cobra`, `gopkg.in/yaml.v3`, `github.com/fsnotify/fsnotify`.

**Spec:** [2026-11-30-promptbook-design.md](file:///Users/gcg/Work/src/github.com/gcg/promptbook/docs/superpowers/specs/2026-11-30-promptbook-design.md)

## Global Constraints

- Module path is `github.com/gcg/promptbook`; compiled binary is `promptbook`.
- `CLAUDE.md` and `GEMINI.md` each contain `@AGENTS.md` (no symlinks).
- **PR Size Policy:** One logical change per PR; target < 300 changed production lines, hard limit 500 (lockfiles, generated code, snapshots, migrations excluded; tests count and may push past target). Every PR builds and passes `go test ./...` on its own.
- Never touch the user's root `.gitignore`; git-ignore toggling writes/removes `.promptbook/.gitignore` only, without invoking `git`.
- `--agent=<name>` returns prompts where `agent == <name>` (case-insensitive) OR `agent == null`/empty, NEVER prompts assigned to another agent.
- Built-in Glamour Markdown viewer and in-app Markdown editor only (no external `$EDITOR` launch).
- No OS desktop notifications or background daemon.
- Responsive TUI must work cleanly in narrow tmux panes (`< 110` cols) and expand to split pane at `>= 110` cols.

## Review Focus

1. **Markdown bodies containing `---` horizontal rules:** `UnmarshalPrompt` must only treat the leading `--- ... ---` block as frontmatter and preserve any `---` inside the Markdown body verbatim. *(Pinned in Task 2)*
2. **Malformed `.md` file in `.promptbook/prompts/`:** One invalid file must not crash `Store.List`; valid prompts still load while malformed files are surfaced as warnings. *(Pinned in Task 3)*
3. **Agent matching edge cases (`Claude` vs `claude`, empty string vs `null`, other agent exclusion):** Case-insensitive match, empty string equals `null`, other agents strictly excluded. *(Pinned in Tasks 2 & 4)*
4. **Shell alias collision & idempotency:** `promptbook alias` must refuse to shadow an existing binary on `PATH` or existing RC alias unless `--force` is passed, and re-running must not duplicate lines. *(Pinned in Task 5)*
5. **Live-reload during active TUI edit:** External disk updates to the prompt currently open in the editor must preserve the user's unsaved buffer and show a non-destructive notice banner. *(Pinned in Task 8)*

---

## File Structure Overview

```text
AGENTS.md                      # Architecture, conventions, test commands, PR size policy
CLAUDE.md                      # "@AGENTS.md"
GEMINI.md                      # "@AGENTS.md"
.gitignore                     # Ignores bin/, promptbook, .superpowers/
go.mod / go.sum
Makefile                       # build, test, vet targets
cmd/promptbook/main.go         # Entrypoint
skills/promptbook/SKILL.md     # Installable agent skill (embedded in binary)
internal/model/                # Prompt struct, YAML+MD codec, due parser, sort/filter
internal/store/                # CWD resolution, config + .gitignore toggle, atomic MD store
internal/cli/                  # Cobra commands, agent shorthand, Markdown & JSON formatters
internal/skill/                # Embedded SKILL.md print & install for claude/agy
internal/alias/                # Auto-detected shell alias installer with collision checks
internal/tui/                  # Responsive Bubble Tea app, Glamour viewer, editor, onboarding, settings, fsnotify watcher
README.md                      # Polished GitHub documentation
```

---

### Task 1 (PR 1): Repo Governance & Go Scaffold

**Files:**
- Create: `AGENTS.md`
- Create: `CLAUDE.md`
- Create: `GEMINI.md`
- Create: `.gitignore`
- Create: `go.mod`
- Create: `Makefile`
- Create: `cmd/promptbook/main.go`
- Test: `cmd/promptbook/main_test.go`

**Interfaces:**
- Consumes: none
- Produces: runnable `promptbook` binary (`cmd/promptbook/main.go` calling `run(args []string, stdout, stderr io.Writer) int`), `AGENTS.md` governance doc.

- [ ] **Step 1: Write repo governance files (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.gitignore`)**
  - `AGENTS.md`: concise CTO guide covering repo layout, Go/Charm conventions, `go test ./...` verification, and the full PR Size policy from the spec.
  - `CLAUDE.md` and `GEMINI.md`: single line `@AGENTS.md\n`.
  - `.gitignore`: ignore `bin/`, `/promptbook`, `.superpowers/`, `*.out`.
- [ ] **Step 2: Initialize Go module and `Makefile`**
  - Run `go mod init github.com/gcg/promptbook`.
  - Create `Makefile` with `build` (`go build -o bin/promptbook ./cmd/promptbook`), `test` (`go test -race ./...`), and `vet` (`go vet ./...`).
- [ ] **Step 3: Write failing test in `cmd/promptbook/main_test.go`**

```go
func TestRunVersion(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"--version"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "promptbook") {
		t.Fatalf("expected version output to mention promptbook, got %q", out.String())
	}
}
```

- [ ] **Step 4: Run test to verify it fails**
  - Run: `go test ./cmd/promptbook/...`
  - Expected: FAIL (`undefined: run`).
- [ ] **Step 5: Implement minimal `cmd/promptbook/main.go`**
  - Define `var version = "dev"` and `func run(args []string, stdout, stderr io.Writer) int` handling `--version` / `-v` and printing usage otherwise; `main()` exits with `run(os.Args[1:], os.Stdout, os.Stderr)`.
- [ ] **Step 6: Run tests and verify build**
  - Run: `go test -race ./... && go build -o bin/promptbook ./cmd/promptbook`
  - Expected: PASS and `bin/promptbook` builds cleanly.
- [ ] **Step 7: Commit PR 1**
  - `git add AGENTS.md CLAUDE.md GEMINI.md .gitignore go.mod Makefile cmd/promptbook docs/`
  - `git commit -m "chore: scaffold promptbook repo, AGENTS.md, and Go entrypoint"`

---

### Task 2 (PR 2): Prompt Model, Frontmatter Codec & Due-Date Parser

**Files:**
- Create: `internal/model/prompt.go`
- Create: `internal/model/codec.go`
- Create: `internal/model/due.go`
- Test: `internal/model/prompt_test.go`
- Test: `internal/model/codec_test.go`
- Test: `internal/model/due_test.go`

**Interfaces:**
- Consumes: `gopkg.in/yaml.v3`
- Produces:
  - Types: `Priority` (`PriorityLow`, `PriorityNormal`, `PriorityHigh`), `Status` (`StatusOpen`, `StatusDone`), `SortMode` (`SortDefault`, `SortPriority`, `SortCreated`, `SortUpdated`), `HistoryEntry{At time.Time, Actor, Action, Detail string}`, `Prompt{ID, Title, Body string, Priority Priority, Agent string, Due *time.Time, Status Status, CreatedAt, UpdatedAt time.Time, History []HistoryEntry}`
  - Functions: `NewPrompt(id, title, body, actor string, now time.Time) Prompt`, `(p *Prompt) AppendHistory(actor, action, detail string, now time.Time)`, `(p Prompt) MatchesAgent(agent string) bool`, `SortPrompts(prompts []Prompt, mode SortMode, now time.Time)`, `MarshalPrompt(p Prompt) ([]byte, error)`, `UnmarshalPrompt(data []byte) (Prompt, error)`, `ParseDue(input string, now time.Time) (time.Time, error)`

- [ ] **Step 1: Add `gopkg.in/yaml.v3` dependency**
  - Run: `go get gopkg.in/yaml.v3`
- [ ] **Step 2: Write failing tests in `internal/model/prompt_test.go`, `codec_test.go`, `due_test.go`**
  - `TestMatchesAgent`: verifies `--agent=claude` matches `Agent: "claude"`, `Agent: "Claude"`, and `Agent: ""` (null), and rejects `Agent: "agy"`.
  - `TestSortPromptsDefault`: verifies open overdue -> open upcoming (soonest first) -> open non-dated (high -> normal -> low -> newest) -> completed (newest updated first).
  - `TestCodecRoundTripWithHorizontalRule`: marshals and unmarshals a `Prompt` whose body contains `\n---\n` and YAML-like lines (`key: value`), asserting exact body preservation and all frontmatter + `history` fields match. *(Review Focus #1)*
  - `TestParseDue`: verifies RFC3339, `2026-12-01 07:00`, `2026-12-01`, `today 18:00`, `tomorrow 07:00`, `+2h`, `+30m`, `+1d`, and invalid input returning error.
- [ ] **Step 3: Run tests to verify they fail**
  - Run: `go test ./internal/model/...`
  - Expected: FAIL (undefined types/functions).
- [ ] **Step 4: Implement `internal/model/prompt.go`, `codec.go`, `due.go`**
  - `codec.go`: emit `---\n<yaml>---\n\n<body>\n`; on unmarshal, require opening `---` on line 1, find the *first* closing `---` line, decode YAML into frontmatter struct (`agent` serialized as `null` when empty), and take everything after the closing delimiter as `Body` (trimmed of single leading newline).
  - `prompt.go`: `MatchesAgent` normalizes with `strings.TrimSpace` + `strings.ToLower`.
  - `due.go`: parse relative (`+Nm`, `+Nh`, `+Nd`), `today [HH:MM]`, `tomorrow [HH:MM]`, `2006-01-02 15:04`, `2006-01-02`, and `time.RFC3339` in `now.Location()`.
- [ ] **Step 5: Run tests to verify they pass**
  - Run: `go test -race -v ./internal/model/...`
  - Expected: PASS.
- [ ] **Step 6: Commit PR 2**
  - `git add go.mod go.sum internal/model/`
  - `git commit -m "feat(model): add prompt schema, frontmatter codec, sorting, and due parser"`

---

### Task 3 (PR 3): CWD-Aware Markdown Store & Git-Ignore Settings

**Files:**
- Create: `internal/store/resolve.go`
- Create: `internal/store/config.go`
- Create: `internal/store/store.go`
- Test: `internal/store/resolve_test.go`
- Test: `internal/store/store_test.go`

**Interfaces:**
- Consumes: `internal/model` (`Prompt`, `MarshalPrompt`, `UnmarshalPrompt`, `SortMode`)
- Produces:
  - `ResolveOptions{CWD, DirFlag, EnvStoreDir, HomeDir string}`
  - `Location{StoreDir, WorkspaceDir, GitRoot string, Exists bool}`
  - `Resolve(opts ResolveOptions) (Location, error)`
  - `Config{SplitBreakpoint int, DefaultSort model.SortMode}` (defaults: `110`, `model.SortDefault`)
  - `Store` with `Open(storeDir string) *Store`, `Init(storeDir string, gitIgnore bool) (*Store, error)`, `List() ([]model.Prompt, []error)`, `Get(id string) (model.Prompt, error)`, `Save(p *model.Prompt) error`, `Delete(id string) error`, `LoadConfig() (Config, error)`, `SaveConfig(c Config) error`, `IsGitIgnored() bool`, `SetGitIgnored(ignore bool) error`, `PromptsDir() string`

- [ ] **Step 1: Write failing tests in `internal/store/resolve_test.go` and `store_test.go`**
  - `TestResolveEnvStoreDir`: `PROMPTBOOK_DIR=/custom/store` points directly to store dir without appending `.promptbook`.
  - `TestResolveWalkUpStopsAtGitRoot`: nested dir `/repo/a/b` finds `/repo/.promptbook`; if none at `/repo`, does NOT walk past `.git` into parent dir's `.promptbook`.
  - `TestResolveMonorepoSubpackage`: `/repo/pkg/web/.promptbook` wins over `/repo/.promptbook` when running from `/repo/pkg/web/src`.
  - `TestStoreCRUDAndAtomicWrite`: `Init(dir, true)` creates `.promptbook/.gitignore` with `*\n` and does not touch parent `.gitignore`; `Save` assigns a 6-char ID if empty, writes `<YYYYMMDD>-<id>-<slug>.md`, `Get(id)` and `List()` return it, `Delete(id)` removes it.
  - `TestStoreListToleratesMalformedFile`: drops a corrupt `.md` file alongside a valid prompt in `prompts/`; `List()` returns 1 valid prompt and 1 warning error without failing. *(Review Focus #2)*
  - `TestSetGitIgnoredToggle`: toggling `true -> false -> true` creates/removes `.promptbook/.gitignore` cleanly.
- [ ] **Step 2: Run tests to verify they fail**
  - Run: `go test ./internal/store/...`
  - Expected: FAIL.
- [ ] **Step 3: Implement `resolve.go`, `config.go`, `store.go`**
  - `Save`: generate 6-char lowercase base36 ID via `crypto/rand` if `p.ID == ""`; reuse existing file path if updating an existing ID; write to temp file in `prompts/` and `os.Rename` atomically.
  - `SetGitIgnored(true)` writes `*\n` to `<storeDir>/.gitignore`; `SetGitIgnored(false)` removes `<storeDir>/.gitignore` (ignoring `os.ErrNotExist`).
- [ ] **Step 4: Run tests to verify they pass**
  - Run: `go test -race -v ./internal/store/...`
  - Expected: PASS.
- [ ] **Step 5: Commit PR 3**
  - `git add internal/store/`
  - `git commit -m "feat(store): add CWD-aware markdown store and .promptbook/.gitignore config"`

---

### Task 4 (PR 4): Agent & Human CLI Commands

**Files:**
- Create: `internal/cli/root.go`
- Create: `internal/cli/commands.go`
- Create: `internal/cli/format.go`
- Modify: `cmd/promptbook/main.go`
- Test: `internal/cli/cli_test.go`

**Interfaces:**
- Consumes: `internal/model`, `internal/store`, `github.com/spf13/cobra`
- Produces:
  - `NewRootCmd(opts RootOptions) *cobra.Command` where `RootOptions{Version string, LaunchTUI func(store.Location) error, Stdout, Stderr io.Writer, Stdin io.Reader}`

- [ ] **Step 1: Add `github.com/spf13/cobra`**
  - Run: `go get github.com/spf13/cobra`
- [ ] **Step 2: Write failing tests in `internal/cli/cli_test.go`**
  - `TestAgentShorthandFiltering`: seed 3 prompts (`agent: claude`, `agent: agy`, `agent: ""`); run `promptbook --agent=agy` and assert output contains `agy` and unassigned prompts, and does NOT contain `claude`'s prompt. *(Review Focus #3)*
  - `TestReadUninitializedDirExitsZero`: running `promptbook --agent=claude` in an empty temp dir exits 0 with clean empty output (does not create `.promptbook/`).
  - `TestAddShowDoneReopenLogFlow`: `add --title ... --body ... --priority high --agent claude --due "tomorrow 07:00" --actor claude` -> `show <id> --json` -> `done <id> --actor claude` -> `log <id>` asserts `created` and `completed` entries attributed to `claude`.
  - `TestAddReadsBodyFromStdin`: piping body via `Stdin` works when `--body` is omitted.
- [ ] **Step 3: Run tests to verify they fail**
  - Run: `go test ./internal/cli/...`
  - Expected: FAIL.
- [ ] **Step 4: Implement `internal/cli/root.go`, `commands.go`, `format.go` and wire `cmd/promptbook/main.go`**
  - Root flags: `-C`/`--dir`, `--agent`, `--json`, `--version`.
  - Root `RunE`: if `--agent` is set, execute list flow with that agent filter; else if `LaunchTUI != nil`, launch TUI; else run default `list`.
  - Subcommands: `list` (`--agent`, `--status` default `open`, `--priority`, `--due-only`, `--due-now`, `--json`), `show <id>`, `add`, `done <id>`, `reopen <id>`, `delete <id>`, `log <id>`, `init` (`--git-track` / `--git-ignore`).
  - Actor defaults to `--actor`, then `--agent`, then `"user"`.
- [ ] **Step 5: Run tests to verify they pass**
  - Run: `go test -race ./...`
  - Expected: PASS.
- [ ] **Step 6: Commit PR 4**
  - `git add go.mod go.sum cmd/promptbook/ internal/cli/`
  - `git commit -m "feat(cli): add cobra subcommands, agent filtering, and markdown/json output"`

---

### Task 5 (PR 5): Installable Agent Skill & Shell Alias Command

**Files:**
- Create: `skills/promptbook/SKILL.md`
- Create: `internal/skill/skill.go`
- Create: `internal/alias/alias.go`
- Modify: `internal/cli/commands.go` (wire `skill` and `alias` subcommands)
- Test: `internal/skill/skill_test.go`
- Test: `internal/alias/alias_test.go`

**Interfaces:**
- Consumes: `internal/cli`
- Produces:
  - `skill.Content() string`, `skill.Install(target, homeDir string) (string, error)` (targets: `"claude"` -> `~/.claude/skills/promptbook/SKILL.md`, `"agy"` -> `~/.gemini/skills/promptbook/SKILL.md`, `"codex"` -> `~/.codex/skills/promptbook/SKILL.md`, `"gemini"` -> `~/.gemini/skills/promptbook/SKILL.md`, `"cursor"` -> `~/.cursor/skills/promptbook/SKILL.md`, `"opencode"` -> `~/.config/opencode/skills/promptbook/SKILL.md`)
  - `alias.Options{Name, Shell, HomeDir string, Force bool, LookPath func(string) (string, error)}`
  - `alias.Install(opts Options) (Result, error)` (`RCFile`, `Line`, `AlreadyPresent bool`)

- [ ] **Step 1: Write failing tests in `internal/skill/skill_test.go` and `internal/alias/alias_test.go`**
  - `TestSkillInstallClaudeAndAgy`: installs to temp `homeDir`, verifies file exists and contains `promptbook --agent=`.
  - `TestAliasCollisionRefusedWithoutForce`: when `LookPath("pb")` succeeds (or RC file already defines `alias pb=something`), `Install` returns a clear collision error; with `Force: true` it succeeds. *(Review Focus #4)*
  - `TestAliasAutoDetectShellAndIdempotent`: auto-detects `zsh` -> `.zshrc` (and supports `bash` -> `.bashrc`, `fish` -> `.config/fish/config.fish`), writes `alias pb='promptbook' # promptbook-alias`, and running a second time returns `AlreadyPresent: true` without duplicating the line. *(Review Focus #4)*
- [ ] **Step 2: Run tests to verify they fail**
  - Run: `go test ./internal/skill/... ./internal/alias/...`
  - Expected: FAIL.
- [ ] **Step 3: Create `skills/promptbook/SKILL.md` and implement `internal/skill/skill.go`, `internal/alias/alias.go`, and CLI wiring**
  - Embed `skills/promptbook/SKILL.md` (place embed file or copy via `go:embed` in `skills/embed.go` so `internal/skill` stays clean).
  - `SKILL.md` instructs agents to run `promptbook --agent=<self>`, `promptbook show <id>`, `promptbook done <id> --actor=<self>`, and `promptbook add ... --actor=<self>`.
- [ ] **Step 4: Run tests to verify they pass**
  - Run: `go test -race ./...`
  - Expected: PASS.
- [ ] **Step 5: Commit PR 5**
  - `git add skills/ internal/skill/ internal/alias/ internal/cli/`
  - `git commit -m "feat: add embedded agent skill installer and shell alias command"`

---

### Task 6 (PR 6): Responsive TUI Core — List View, Glamour Viewer & Activity Log

**Files:**
- Create: `internal/tui/styles.go`
- Create: `internal/tui/viewer.go`
- Create: `internal/tui/app.go`
- Modify: `cmd/promptbook/main.go` (wire `LaunchTUI: tui.Run`)
- Test: `internal/tui/app_test.go`

**Interfaces:**
- Consumes: `internal/model`, `internal/store`, Charm (`bubbletea`, `bubbles`, `lipgloss`, `glamour`)
- Produces:
  - `tui.Run(loc store.Location) error`
  - `tui.NewModel(st *store.Store, loc store.Location) Model` (exported for deterministic tests and Tasks 7–8)

- [ ] **Step 1: Add Charm dependencies**
  - Run: `go get github.com/charmbracelet/bubbletea github.com/charmbracelet/bubbles github.com/charmbracelet/lipgloss github.com/charmbracelet/glamour`
- [ ] **Step 2: Write failing tests in `internal/tui/app_test.go`**
  - `TestResponsiveBreakpoint`: send `tea.WindowSizeMsg{Width: 80, Height: 24}` -> `m.IsSplitPane() == false`; send `tea.WindowSizeMsg{Width: 120, Height: 30}` -> `m.IsSplitPane() == true`.
  - `TestListSectionsAndSpaceToggleDone`: open prompts render above completed; pressing `space` toggles status, persists to store, and records `user` in `History`.
  - `TestFilterAndSortKeys`: cycling filter (`all` / `open` / `agent` / `priority`) and sort (`default` / `priority` / `created` / `updated`) updates visible rows.
  - `TestNarrowDrillInViewer`: at width 80, pressing `enter` switches mode to full-screen Glamour viewer showing body + activity log; pressing `esc` returns to list.
- [ ] **Step 3: Run tests to verify they fail**
  - Run: `go test ./internal/tui/...`
  - Expected: FAIL.
- [ ] **Step 4: Implement `styles.go`, `viewer.go`, `app.go` and wire `cmd/promptbook/main.go`**
  - Priority colors: `high` coral/red, `normal` amber/yellow, `low` blue/cyan.
  - Viewer renders Markdown with `glamour.NewTermRenderer(glamour.WithAutoStyle(), glamour.WithWordWrap(w))` inside a `viewport.Model` with activity log below.
  - Keybindings: `j/k` navigate, `enter` drill-in viewer (narrow) / focus preview (wide), `space` toggle done, `d` delete confirm, `f` filter, `/` search, `s` sort, `?` help, `q` quit.
- [ ] **Step 5: Run tests and verify build**
  - Run: `go test -race ./... && go build -o bin/promptbook ./cmd/promptbook`
  - Expected: PASS.
- [ ] **Step 6: Commit PR 6**
  - `git add go.mod go.sum internal/tui/ cmd/promptbook/main.go`
  - `git commit -m "feat(tui): add responsive list view, glamour markdown viewer, and activity log"`

---

### Task 7 (PR 7): Built-in Markdown Editor, First-Run Onboarding & Settings Views

**Files:**
- Create: `internal/tui/editor.go`
- Create: `internal/tui/onboarding.go`
- Create: `internal/tui/settings.go`
- Modify: `internal/tui/app.go` (wire `n`, `e`, `,`, and uninitialized onboarding state)
- Test: `internal/tui/editor_test.go`
- Test: `internal/tui/settings_test.go`

**Interfaces:**
- Consumes: `internal/tui/styles.go`, `internal/tui/viewer.go`, `internal/store`, `internal/model`
- Produces:
  - `EditorModel` (fields: title, priority cycle, agent popup picker with presets `any`/`claude`/`agy`/`codex`/`gemini`/`cursor`/`copilot`/`opencode`/`aider` + custom input, due input with `model.ParseDue` validation, multi-line `textarea.Model` body, `Ctrl+P` live Glamour preview toggle, `Ctrl+S` save, `Esc` cancel)
  - `OnboardingModel` (choose CWD vs git root when inside git subfolder; choose track in git vs `.promptbook/.gitignore`)
  - `SettingsModel` (toggle git tracking, adjust split breakpoint, default sort; shows `git rm -r --cached .promptbook` hint when switching to ignored)

- [ ] **Step 1: Write failing tests in `internal/tui/editor_test.go` and `settings_test.go`**
  - `TestEditorCreateAndPreviewToggle`: open new editor (`n`), fill title/priority/agent/due/body, toggle `Ctrl+P` preview (renders Glamour), save `Ctrl+S` -> persists prompt with `created` history entry.
  - `TestEditorInvalidDueShowsInlineError`: invalid due string prevents save and displays validation error without losing entered body.
  - `TestOnboardingCreatesStoreWithGitIgnoreChoice`: launching TUI with `loc.Exists == false` enters onboarding mode; selecting local-only initializes `.promptbook/` with `.promptbook/.gitignore` and loads empty list.
  - `TestSettingsToggleGitIgnoreAndHint`: opening settings (`,`) and toggling git ignore writes `.promptbook/.gitignore` and displays the `git rm -r --cached .promptbook` hint.
- [ ] **Step 2: Run tests to verify they fail**
  - Run: `go test ./internal/tui/...`
  - Expected: FAIL.
- [ ] **Step 3: Implement `editor.go`, `onboarding.go`, `settings.go`, and wire into `app.go`**
- [ ] **Step 4: Run tests to verify they pass**
  - Run: `go test -race ./...`
  - Expected: PASS.
- [ ] **Step 5: Commit PR 7**
  - `git add internal/tui/`
  - `git commit -m "feat(tui): add built-in markdown editor, onboarding modal, and settings view"`

---

### Task 8 (PR 8): Live Auto-Reload Watcher in TUI

**Files:**
- Create: `internal/tui/watch.go`
- Modify: `internal/tui/app.go` (subscribe to watcher, reload on `PromptsChangedMsg`, guard active editor buffer)
- Test: `internal/tui/watch_test.go`

**Interfaces:**
- Consumes: `github.com/fsnotify/fsnotify`, `internal/tui/app.go`
- Produces:
  - `PromptsChangedMsg{}`
  - `StartWatcher(promptsDir string, debounce time.Duration) (<-chan PromptsChangedMsg, func() error, error)`

- [ ] **Step 1: Add `github.com/fsnotify/fsnotify`**
  - Run: `go get github.com/fsnotify/fsnotify`
- [ ] **Step 2: Write failing tests in `internal/tui/watch_test.go`**
  - `TestWatcherEmitsOnExternalWrite`: start watcher on temp `prompts/` dir, write a prompt file externally, assert `PromptsChangedMsg` arrives within 500ms.
  - `TestReloadPreservesActiveEditorBuffer`: open prompt `X` in `EditorModel`, modify unsaved body, deliver `PromptsChangedMsg` after updating `X` on disk -> assert editor buffer is untouched and a non-destructive external-change notice banner is set. *(Review Focus #5)*
  - `TestReloadUpdatesListInListView`: deliver `PromptsChangedMsg` while in list view after an external `Save` -> assert new prompt appears in `m.prompts`.
- [ ] **Step 3: Run tests to verify they fail**
  - Run: `go test ./internal/tui/...`
  - Expected: FAIL.
- [ ] **Step 4: Implement `internal/tui/watch.go` and wire into `app.go`**
  - Debounce rapid filesystem events (e.g. 150ms) so atomic temp-file + rename triggers a single clean reload.
  - Close watcher cleanly on TUI exit.
- [ ] **Step 5: Run tests to verify they pass**
  - Run: `go test -race ./...`
  - Expected: PASS.
- [ ] **Step 6: Commit PR 8**
  - `git add go.mod go.sum internal/tui/`
  - `git commit -m "feat(tui): add debounced fsnotify live auto-reload with editor conflict guard"`

---

### Task 9 (PR 9): Polished GitHub `README.md`

**Files:**
- Create: `README.md`

**Interfaces:**
- Consumes: final CLI flags, TUI keybindings, `.promptbook/` format, and skill/alias commands from Tasks 1–8.
- Produces: production-ready GitHub `README.md`.

- [ ] **Step 1: Verify exact CLI help output against built binary**
  - Run: `go build -o bin/promptbook ./cmd/promptbook && ./bin/promptbook --help`
- [ ] **Step 2: Write `README.md`**
  - Include: tagline & badges, why Promptbook exists, key features (responsive tmux-friendly TUI, built-in Glamour Markdown viewer/editor, live auto-reload, CWD-aware Markdown store, per-task activity log, agent CLI + skill), Installation (`go install`, build from source, `promptbook alias`), Quickstart (Human TUI + Agent CLI), Agent Skill setup (`promptbook skill install --target=claude|agy`), `.promptbook/` file format & git-tracking guide, TUI keybindings table, and CLI reference.
- [ ] **Step 3: Run full verification suite**
  - Run: `go vet ./... && go test -race ./... && go build -o bin/promptbook ./cmd/promptbook`
  - Expected: 0 warnings, all tests PASS, clean binary build.
- [ ] **Step 4: Commit PR 9**
  - `git add README.md`
  - `git commit -m "docs: add comprehensive GitHub README for promptbook"`
