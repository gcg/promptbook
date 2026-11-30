# Promptbook

**A local, CWD-aware, Markdown-first prompt notebook and todo CLI/TUI for humans and AI coding agents.**

[![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Charm](https://img.shields.io/badge/TUI-Charm%20%2F%20Bubble%20Tea-FF6AC1)](https://charm.sh/)
[![Storage](https://img.shields.io/badge/Storage-Markdown%20%2B%20YAML-2EA043)](#storage--git-tracking)

Promptbook lets you jot down rich Markdown prompts, follow-up tasks, and agent instructions right inside your repository—while giving both **you** (a responsive Charm TUI) and **your AI agents** (a clean CLI + installable `SKILL.md`) live access to the exact same `.promptbook/` folder.

```text
Wide terminal (>= 110 cols) — split pane                        Narrow tmux pane (< 110 cols)
┌─ promptbook • my-repo  [filter:all  sort:default] ─────────┐  ┌─ promptbook • my-repo  [filter:all  sort:default] ┐
│╭─ OPEN ───────────────────╮╭─ Fix auth race condition ────╮│  │ OPEN                                              │
││ [ ] [high] Fix auth race ││ # Fix auth race condition    ││  │ [ ] [high] Fix auth race condition @claude        │
││     condition @claude    ││                              ││  │ [ ] [normal] Add pagination tests @agy            │
││ [ ] [normal] Add pagina… ││ Reproduce under `go test     ││  │ [ ] [low] Polish error messages                   │
││     @agy                 ││ -race ./internal/auth/...`   ││  │                                                   │
││ [ ] [low] Polish error…  ││ and guard token refresh.     ││  │ COMPLETED                                         │
││                          ││                              ││  │ [x] [normal] Setup CI workflow @claude            │
││ COMPLETED                ││ Activity:                    ││  │                                                   │
││ [x] [normal] Setup CI…   ││ • created by user            ││  │ enter view • n new • e edit • space done • ? help │
│╰──────────────────────────╯╰──────────────────────────────╯│  └───────────────────────────────────────────────────┘
│ n new • e edit • space done • d del • f filter • / search  │
└────────────────────────────────────────────────────────────┘
```

## Why Promptbook?

When working alongside coding agents like Claude Code, Antigravity (`agy`), Codex, Gemini CLI, Cursor, or OpenCode, half your context lives in scattered scratchpads, sticky notes, or half-forgotten chat threads.

Promptbook keeps prompts and todos **scoped to the repo you are in**, stored as plain human-readable Markdown files with YAML frontmatter:

- **Humans** browse, search, filter, and edit prompts in a fast, tmux-friendly TUI with rendered Markdown.
- **AI agents** query only the work relevant to them (`promptbook --agent=claude`), read full instructions, and mark tasks done with an audit note—updating your open TUI in real time.

## Highlights

- **Responsive Charm TUI** — Single-pane list/viewer for narrow tmux splits (`< 110` cols) that automatically expands to a split-pane layout at `>= 110` cols (configurable in `,` settings).
- **Built-in Glamour Markdown Viewer & Editor** — Write prompts in-app without spawning `$EDITOR`, toggle live rendered Markdown preview with `Ctrl+P`, and pick from agent presets (`any`, `claude`, `agy`, `codex`, `gemini`, `cursor`, `copilot`, `opencode`, `aider`, or `custom`).
- **Live Auto-Reload (`fsnotify`)** — Keep the TUI open next to an agent; changes written via the CLI appear immediately while protecting any unsaved in-app edits with a non-destructive notice.
- **CWD-Aware Markdown Store** — Automatically discovers `.promptbook/` by walking up to your Git root (or `$HOME` outside Git). No database, no daemon, atomic file writes.
- **Zero-Touch Root `.gitignore`** — Toggle local-only vs. git-tracked mode inside `.promptbook/.gitignore` during onboarding, via `promptbook init`, or anytime in TUI settings (`,`).
- **Strict `--agent=<name>` Isolation** — `promptbook --agent=claude` returns open prompts assigned to `claude` (case-insensitive) **or** unassigned, strictly excluding prompts assigned to other agents.
- **Per-Task Activity Log** — Every `created`, `updated`, `completed`, and `reopened` event is recorded with timestamp, actor, and optional note.
- **One-Command Agent Skill & Shell Alias** — Install the bundled `SKILL.md` for your coding agent and optionally bind `pb` in `zsh`, `bash`, or `fish`.

## Installation

### With `go install` (Go 1.27+)

```sh
go install github.com/gcg/promtbook/cmd/promptbook@latest
```

### Build from Source

```sh
git clone https://github.com/gcg/promtbook.git
cd promtbook
make build
# Binary is written to ./bin/promptbook
```

### Optional: Install the `pb` Shell Alias

Promptbook includes a safe alias installer that checks `$PATH` and your shell RC file for collisions before writing anything:

```sh
promptbook alias                       # adds `alias pb='promptbook'` for your $SHELL
promptbook alias --alias=pbook         # choose a custom alias name
promptbook alias --shell=fish          # override shell detection (zsh|bash|fish)
promptbook alias --force               # overwrite an existing alias or PATH collision
```

## Quickstart

### 1. Human TUI Workflow

Run `promptbook` (or `pb`) inside any project directory:

```sh
cd your-project
promptbook
```

- On first launch in a workspace without `.promptbook/`, an onboarding screen lets you pick the location (CWD or Git root) and whether to track `.promptbook/` in git or keep it local-only.
- Press `n` to create a prompt, `e` to edit, `Ctrl+P` to preview Markdown, `Ctrl+S` to save, `Space` to toggle done, and `/` to search.

### 2. Agent CLI Workflow

```sh
# Initialize explicitly (local-only by default; pass --git-track to commit prompts)
promptbook init --git-track

# Add a prompt with priority, target agent, and natural-language due date
promptbook add \
  --title "Fix auth race condition" \
  --agent claude \
  --priority high \
  --due "tomorrow 09:00" \
  --body "Reproduce with \`go test -race ./...\` and guard token refresh."

# Agent checks its queue (assigned to 'claude' OR unassigned)
promptbook --agent=claude

# Read full prompt, complete it with an audit note, and inspect history
promptbook show <id>
promptbook done <id> --actor=claude --note "Added mutex around refresh and regression test"
promptbook log <id>
```

> **tmux tip:** Run `promptbook` in a narrow vertical split beside your coding agent. Whenever the agent runs `promptbook add` or `promptbook done`, your TUI refreshes automatically via `fsnotify`.

## Installable Agent Skill

Promptbook embeds a ready-to-use `SKILL.md` so your coding agents know the exact CLI workflow out of the box:

```sh
# Install directly into your agent's skills directory
promptbook skill install --target=claude
promptbook skill install --target=agy
promptbook skill install --target=codex
promptbook skill install --target=gemini
promptbook skill install --target=cursor
promptbook skill install --target=opencode

# Or print the embedded SKILL.md to stdout
promptbook skill print
```

| Target | Installed Path |
| --- | --- |
| `claude` | `~/.claude/skills/promptbook/SKILL.md` |
| `agy`, `gemini` | `~/.gemini/skills/promptbook/SKILL.md` |
| `codex` | `~/.codex/skills/promptbook/SKILL.md` |
| `cursor` | `~/.cursor/skills/promptbook/SKILL.md` |
| `opencode` | `~/.config/opencode/skills/promptbook/SKILL.md` |

## Storage & Git Tracking

### Workspace Layout

```text
.promptbook/
├── .gitignore                          # Contains "*" when local-only; removed when git-tracked
├── config.yaml                         # split_breakpoint (default: 110), default_sort (default)
└── prompts/
    └── 20261130-a1b2c3-fix-auth-race.md
```

### Prompt File Format

Each prompt is an atomically written Markdown file with YAML frontmatter:

```markdown
---
id: a1b2c3
title: Fix auth race condition
priority: high
agent: claude
due: 2026-12-01T09:00:00Z
status: open
created_at: 2026-11-30T12:00:00Z
updated_at: 2026-11-30T12:15:00Z
history:
  - at: 2026-11-30T12:00:00Z
    actor: user
    action: created
  - at: 2026-11-30T12:15:00Z
    actor: claude
    action: updated
    detail: Narrowed repro to token refresh path
---

Reproduce with `go test -race ./...` and guard token refresh.
```

### Workspace Discovery & Overrides

1. **`PROMPTBOOK_DIR`** — Points directly to a `.promptbook` store directory (highest precedence for store path).
2. **`-C, --dir <path>`** — Starts discovery from `<path>` instead of the current working directory.
3. **CWD Walk-Up** — Walks upward from the starting directory looking for `.promptbook/`, stopping at the Git repository root (or `$HOME` if outside a Git repo).

### Git Tracking Without Touching Root `.gitignore`

Promptbook **never modifies your repository's root `.gitignore`**. Instead:

- **Local-only (default in `promptbook init`):** writes `*` to `.promptbook/.gitignore`.
- **Git-tracked (`promptbook init --git-track` or TUI `,` settings):** removes `.promptbook/.gitignore` so prompts can be committed and shared with your team.

## TUI Keybindings

### List & Viewer

| Key | Action |
| --- | --- |
| `j` / `k`, `↓` / `↑` | Navigate list or scroll Markdown viewer |
| `Enter` | Open viewer (narrow) or focus preview pane (split-pane) |
| `Esc` | Back to list / unfocus preview / clear active search |
| `n` / `e` | Create new prompt / edit selected prompt |
| `Space` | Toggle selected prompt between `open` and `done` |
| `d` | Delete selected prompt (`y`/`n` confirmation) |
| `f` | Cycle filter (`all` → `open` → `agent` → `priority`) |
| `s` | Cycle sort (`default` → `priority` → `created` → `updated`) |
| `/` | Live search across title, body, agent, and ID (`Enter` apply, `Esc` clear) |
| `,` | Open settings (git tracking, split breakpoint, default sort) |
| `?` | Toggle keybindings help |
| `q` / `Ctrl+C` | Quit |

### In-App Editor (`n` / `e`)

| Key | Action |
| --- | --- |
| `Tab` / `Shift+Tab` | Move between Title, Priority, Agent, Due, and Body |
| `←` / `→` / `h` / `l` / `Space` | Cycle Priority (`low` / `normal` / `high`) |
| `Enter` / `Space` (on Agent) | Open agent preset picker (`any`, `claude`, `agy`, `codex`, `gemini`, `cursor`, `copilot`, `opencode`, `aider`, `custom`) |
| `Ctrl+P` | Toggle live Glamour Markdown preview |
| `Ctrl+S` | Save prompt |
| `Esc` | Cancel and return to list |

### Settings (`,`) & Onboarding

| Key | Action |
| --- | --- |
| `j` / `k`, `↓` / `↑`, `Tab` | Move between options |
| `Space`, `←` / `→` | Toggle git mode / location or adjust split breakpoint & default sort |
| `Enter` / `Ctrl+S` | Save settings / initialize workspace |
| `Esc` (Settings) / `q` (Onboarding) | Back / quit |

## CLI Reference

### Global Flags

| Flag | Description |
| --- | --- |
| `-C, --dir <path>` | Target workspace directory |
| `--agent <name>` | Filter open prompts on root/`list`; assign agent on `add` |
| `--json` | Emit structured JSON output |
| `-v, --version` | Print version |

### Commands

| Command | Description & Key Flags |
| --- | --- |
| `promptbook` | Launch interactive TUI (or list open prompts when `--agent=<name>` is passed) |
| `promptbook init` | Initialize `.promptbook/` (`--git-ignore` default, `--git-track`) |
| `promptbook add` | Add a prompt (`--title` required, `--body` or stdin, `--priority=high\|normal\|low`, `--due`, `--agent`, `--actor`, `--git-track`) |
| `promptbook list` | List prompts (`--status=open\|done\|all`, `--priority`, `--due-only`, `--due-now`, `--agent`) |
| `promptbook show <id>` | Display full prompt metadata and Markdown body |
| `promptbook done <id>` | Mark prompt completed (`--actor`, `--note`) |
| `promptbook reopen <id>` | Reopen a completed prompt (`--actor`, `--note`) |
| `promptbook delete <id>` | Delete a prompt |
| `promptbook log <id>` | Show per-prompt activity history |
| `promptbook skill print` | Print embedded `SKILL.md` to stdout |
| `promptbook skill install` | Install `SKILL.md` (`--target=agy\|claude\|codex\|cursor\|gemini\|opencode` or positional `[target]`) |
| `promptbook alias` | Install shell alias (`--alias` default `pb`, `--shell=zsh\|bash\|fish`, `--force`) |

## Development

```sh
make test   # go test -race ./...
make vet    # go vet ./...
make build  # go build -o bin/promptbook ./cmd/promptbook
```
