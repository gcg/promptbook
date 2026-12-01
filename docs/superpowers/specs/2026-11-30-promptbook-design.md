# Promptbook — Design Document

**Date:** 2026-11-30
**Status:** Approved
**Repo:** `github.com/gcg/promptbook` | **Binary:** `promptbook`

---

## 1. Intent & Why

Developers working with AI coding agents (Claude, Antigravity/AGY, etc.) frequently think of prompts they want to run later—e.g. *"run this auth refactor prompt on Claude tomorrow at 7am"*—or want to leave structured, long-context prompts scoped to a specific project for themselves, teammates, or agents to pick up.

Scheduling prompts directly inside an agent tool is brittle and locks them to one tool. Generic todo apps don't handle long Markdown prompts, aren't scoped to the current working directory, and aren't designed for AI agents to query and close out.

**Promptbook** is a local, CWD-aware, Markdown-first prompt notebook and todo CLI built in Go with Charm (`charm.land`). It serves two first-class users from the same human-readable store:
1. **Humans** via a responsive terminal UI (works cleanly in narrow tmux panes and expands on wide terminals).
2. **AI Agents** via a clean CLI and an installable agent skill (`SKILL.md`).

---

## 2. Goals, Non-Goals & Anti-Goals

### Goals
- **Human-first TUI:** Fast, keyboard-driven Charm TUI that lists time-sensitive and open prompts first, completed prompts below, with sorting, filtering, built-in Glamour Markdown viewing, and built-in Markdown editing (no external `$EDITOR` dependency).
- **Agent-first CLI + Skill:** Agents can query prompts targeted at them or unassigned (`agent == <name> || agent == null`), view full Markdown bodies, create prompts, and mark prompts done—via both CLI flags and an installable skill.
- **Per-task audit trail:** Every action (created, edited, completed, reopened, metadata changed) is recorded in the prompt's activity log with timestamp and actor (`user`, `claude`, `agy`, etc.).
- **CWD-aware, git-friendly human-readable store:** One Markdown file with YAML frontmatter per prompt inside `.promptbook/`. Users choose per workspace whether to commit `.promptbook/` (sharing prompts with teammates and agents) or keep it local via `.promptbook/.gitignore`.
- **Small, reviewable PR discipline:** All development follows strict small-PR rules documented in `AGENTS.md` (referenced via `@AGENTS.md` inside `CLAUDE.md` and `GEMINI.md`).

### Non-Goals (for now)
- **No OS desktop notifications or background daemon.** Time-sensitivity is surfaced visually in the TUI (sorting/highlighting overdue and upcoming items) and in CLI output.
- **No cloud sync server or proprietary database.** Sync happens via git if the user opts into tracking `.promptbook/`.
- **No external `$EDITOR` launch flow.** Editing and viewing stay inside the TUI.

### Anti-Goals
- **Never touch the user's root `.gitignore`.** Git-ignore toggling lives strictly inside `.promptbook/.gitignore`.
- **Never leak another agent's prompts.** `promptbook --agent=agy` must NEVER return prompts explicitly assigned to `claude`.
- **Never break narrow tmux panes.** A split-pane-only layout that clips or garbles at 70–90 columns is a failure.

---

## 3. Storage & CWD Resolution

### Directory Layout
```text
.promptbook/
├── .gitignore                 # Contains "*\n" when local-only; absent/empty when git-tracked
├── config.yaml                # Workspace settings (CTO call: e.g. split_breakpoint, default_sort)
└── prompts/
    ├── 20261130-a1b2-refactor-auth.md
    └── 20261130-c3d4-audit-sql.md
```

### Prompt File Format (YAML Frontmatter + Markdown Body)
Each prompt is a standalone `.md` file, written atomically (write temp file in `.promptbook/prompts/` then rename) so concurrent TUI/CLI writes cannot corrupt data.

```markdown
---
id: a1b2c3
title: Refactor auth middleware
priority: high          # low | normal | high (optional; defaults to normal)
agent: claude           # string or null (null = any agent)
due: 2026-12-01T07:00:00+02:00   # RFC3339 or null
status: open            # open | done
created_at: 2026-11-30T13:15:00+02:00
updated_at: 2026-11-30T13:16:00+02:00
history:
  - at: 2026-11-30T13:15:00+02:00
    actor: user
    action: created
  - at: 2026-11-30T13:16:00+02:00
    actor: user
    action: updated
    detail: "due -> 2026-12-01T07:00:00+02:00"
---

Replace the legacy session cookie check in `internal/auth` with stateless JWT verification.

- Keep backward compatibility for `/v1/legacy`
- Add table-driven unit tests
```

*(CTO call: short 6-character lowercase alphanumeric IDs like `a1b2c3` keep CLI commands like `promptbook done a1b2c3` ergonomic while filenames include a slug for human browsing on disk or GitHub. Renaming a title does not need to rename the file; lookup matches by `id` frontmatter.)*

### CWD Resolution Rules
1. **Overrides *(CTO call on exact semantics)*:**
   - `-C <path>` / `--dir <path>` acts like `git -C`: treats `<path>` as the workspace working directory (resolving `<path>/.promptbook/` or walking up from `<path>`).
   - `PROMPTBOOK_DIR=<path>` acts like `GIT_DIR`: points directly to the `.promptbook/` store directory itself (reading `<path>/prompts/` directly).
2. **Discovery (walk-up):** Starting from `os.Getwd()` (or `-C`), walk upward looking for an existing `.promptbook/` directory. Stop at the nearest git repository root (`.git` entry) if inside a git repo, or at `$HOME` / filesystem root otherwise.
   - Running from `/repo/internal/cli` finds `/repo/.promptbook/`.
   - Monorepo sub-packages can create `/repo/packages/web/.promptbook/` and walk-up stops there.
3. **First-run initialization:**
   - **TUI:** If no `.promptbook/` is found, show a first-run onboarding modal asking:
     1. Where to initialize (CWD by default; if inside a git subfolder, also offer the git root).
     2. Whether to **track in git** or **ignore locally** (writes `*` to `.promptbook/.gitignore`).
   - **CLI (non-interactive):** Read commands (`list`, `--agent=...`) return an empty result cleanly (exit 0) when no `.promptbook/` exists. Write commands (`add`, `init`) initialize `.promptbook/` in CWD (defaulting to gitignored unless `--git-track` is passed, or `promptbook init` sets it explicitly). *(CTO call)*

---

## 4. Human TUI Design

### Responsive Layout
- **Wide terminal (`width >= 110` cols, configurable):** Split Pane — task list on the left, live Glamour-rendered Markdown body + activity log on the right.
- **Narrow terminal (`width < 110` cols, e.g. tmux pane):** Single-column full-width task list. Pressing `Enter` opens the full-screen Glamour Markdown viewer + activity log; `Esc`/`q` returns to the list.

### Default List Ordering & Visual Hierarchy
- **Section 1 — Open prompts:** Time-sensitive prompts (overdue first, then soonest `due` ascending), followed by non-dated open prompts sorted by priority (`high` → `normal` → `low`) and then newest first.
- **Section 2 — Completed prompts:** Dimmed/strikethrough below open prompts, sorted by completion time (newest first).
- **Priority colors:** `high` (red/coral), `normal` (amber/yellow), `low` (blue/cyan).
- **Badges:** `@claude`, `@agy`, or `@any` (muted) for `agent`; highlighted relative/clock due label for time-sensitive items.

### TUI Views & Controls
- **List View:** Navigate (`j/k` or arrows), toggle done (`space`), view (`enter`), new (`n`), edit (`e`), delete (`d` with confirmation), filter (`f`: by agent, priority, status, search text), sort (`s`: default/due, priority, created, updated), settings (`,`), help (`?`).
- **Markdown Viewer (Glamour):** Scrollable `viewport` rendering the prompt body with Glamour, metadata header (priority, agent, due, ID), and collapsible/bottom Activity Log.
- **Built-in Markdown Editor:** Full-screen in-app form/editor for title, priority selector, agent selector popup (preset list: `any` (`null`), `claude`, `agy`, `codex`, `gemini`, `cursor`, `copilot`, `opencode`, `aider`, plus custom entry), due time input (supports friendly formats like `tomorrow 07:00`, `2026-12-01 07:00`, `+2h` *(CTO call)*), and multi-line Markdown `textarea` with a keybinding (e.g. `Ctrl+P`) to toggle live Glamour preview before saving (`Ctrl+S`).
- **Settings Screen (`,`):** Toggle git tracking (creates/removes `.promptbook/.gitignore`), adjust split-pane width breakpoint, default sort order. *(CTO call: the toggle is strictly filesystem-only—it never runs `git` to mutate the index; when switching to local-only, it displays a one-line hint to run `git rm -r --cached .promptbook` if files were already committed.)*
- **Live Auto-Reload:** The TUI watches `.promptbook/prompts/` (e.g., via `fsnotify` with debounce) and automatically reloads the task list and active preview whenever an agent or external process adds, updates, or completes a prompt on disk. *(CTO call: if the user is actively editing a prompt that changes externally on disk, keep their unsaved buffer intact and show a non-destructive notice banner rather than clobbering their edits.)*

---

## 5. Agent CLI & Installable Skill

### Agent Filtering Contract
When `--agent=<name>` is passed (e.g. `--agent=claude` or `--agent=agy`):
- **Include:** prompts where `agent == <name>` (case-insensitive match) **OR** `agent == null` (unassigned).
- **Exclude:** prompts where `agent` is set to any other non-empty value.

### CLI Surface *(CTO call on exact subcommands & flags)*
```text
promptbook                           # Launch responsive TUI (or shorthand list if --agent is passed)
promptbook --agent=claude            # Shorthand for: promptbook list --agent=claude
promptbook list [flags]              # --agent, --status (open|done|all, default open), --priority, --due-only, --json
promptbook show <id>                 # Print full prompt (metadata + raw Markdown + activity log), --json
promptbook add [flags]               # --title, --body (or stdin), --priority, --agent, --due, --actor
promptbook done <id> [--actor=name]  # Mark prompt complete and append to activity log
promptbook reopen <id> [--actor=name]# Reopen completed prompt and append to activity log
promptbook delete <id>               # Delete prompt file
promptbook log <id>                  # Show activity log for a prompt
promptbook init [--git-track|--git-ignore]
promptbook skill [install|print]     # Install or print the bundled SKILL.md
promptbook alias [--alias=pb] [--shell=zsh|bash|fish] [--force] # Add shell alias if name is unused
```
- **Actor attribution:** When `--actor` is omitted, CLI commands infer actor from `--agent` if provided, otherwise `user`. Every mutating command appends an entry to `history`.
- **Output format:** Non-TTY CLI commands default to clean, agent-readable Markdown (concise summary with IDs, due times, priority, agent, and body); `--json` outputs structured JSON for programmatic parsing.
- **Due times for agents:** `list --agent=<name>` includes all matching open prompts with explicit `due` timestamps and overdue/upcoming markers so agents have full visibility (with `--due-now` available to filter to currently due/overdue items).

### Installable Agent Skill
- Repo includes `skills/promptbook/SKILL.md` (and embeds it into the Go binary via `//go:embed`).
- Instructs agents (Claude Code, Antigravity/AGY, etc.) how to:
  1. Check pending prompts for themselves (`promptbook --agent=<self>`).
  2. Inspect full context (`promptbook show <id>`).
  3. Create follow-up prompts (`promptbook add ... --actor=<self>`).
  4. Mark prompts completed after finishing (`promptbook done <id> --actor=<self>`).
- `promptbook skill install --target=claude|agy` copies `SKILL.md` to the standard user skill directory (`~/.claude/skills/promptbook/SKILL.md` or `~/.gemini/skills/promptbook/SKILL.md`); `promptbook skill print` prints it to stdout. *(CTO call)*

---

## 6. Repo Governance & PR Rules

### Agent Instructions
- Create `AGENTS.md` at the repo root documenting architecture, coding conventions, test commands, and the PR size policy.
- Create `CLAUDE.md` and `GEMINI.md` at the repo root, each containing `@AGENTS.md` (no symlinks).

### PR Size Policy (enforced in `AGENTS.md` and our implementation plan)
- One logical change per PR (one feature slice, one refactor, one bug fix). Never mix refactoring with behavior changes.
- Target under **300 changed lines**; hard limit **500** (lockfiles, generated code, snapshots, and migrations don't count; tests count and may push past the target).
- If a task exceeds the limit, split it into a sequence of PRs, each building and passing tests on its own. Propose the split plan before starting.
- Pure mechanical changes (renames, formatting, dependency bumps) can be larger in their own PR and must say so in the title.
- Exceptions require explicit user approval before writing code, the `large-pr-approved` label, no unapproved behavior changes, and a review guide in the PR description.

### Quality & Documentation
- **Strong automated test coverage:** Every PR includes unit/integration tests covering storage parsing/atomic writes, CWD discovery, agent filtering (`--agent=X` includes `X` and `null`, excludes `Y`), activity logging, CLI subcommands, TUI model state/responsive layout, and live reload.
- **Polished GitHub `README.md`:** Final PR ships a comprehensive, ready-to-share `README.md` (install instructions, quickstart, TUI keybindings, agent CLI + skill setup, `.promptbook/` format, and git tracking guide) so others can adopt `promptbook` immediately.

---

## 7. Left to the Builder / Implementation Plan

- Exact Charm dependency versions (v1 vs v2 compatibility across `bubbletea`, `bubbles`, `lipgloss`, `glamour`) verified against Go module resolution at scaffold time.
- Exact Go package layout (`cmd/promptbook`, `internal/store`, `internal/model`, `internal/cli`, `internal/tui`, `internal/skill`).
- Friendly due-date parser grammar (e.g. `tomorrow 07:00`, `today 18:00`, `2026-12-01 07:00`, `+2h`).
- Exact PR split sequence (proposed and approved in the implementation plan before writing code).
