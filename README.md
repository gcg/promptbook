# Promptbook

**A local, CWD-aware, Markdown-first prompt notebook and todo CLI/TUI for humans and AI coding agents.**

[![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Charm](https://img.shields.io/badge/TUI-Charm%20%2F%20Bubble%20Tea-FF6AC1)](https://charm.sh/)
[![Storage](https://img.shields.io/badge/Storage-Markdown%20%2B%20YAML-2EA043)](#storage--git-tracking)

Promptbook lets you jot down rich Markdown prompts, follow-up tasks, and agent instructions right inside your repository—while giving both **you** (a responsive Charm TUI) and **your AI agents** (a clean CLI + installable `SKILL.md`) live access to the exact same `.promptbook/` folder.

### Dark Mode — Split-Pane Overview

![Promptbook TUI — Dark Mode](docs/screenshots/tui-dark.png)

### Light Mode — Task & Markdown Preview

![Promptbook TUI — Light Mode](docs/screenshots/tui-light.png)

> Promptbook uses your terminal or tmux ANSI 0–15 palette for both chrome and Glamour Markdown, so it adapts automatically to dark and light themes—including inside tmux and over SSH.

### Implementation Plans & Live GitHub Issue Badges

![Promptbook TUI — Implementation Plans](docs/screenshots/tui-plans-dark.png)

In the viewer, GitHub references (`#123`, `owner/repo#123`, and full issue/PR URLs) are clickable [OSC 8 hyperlinks](https://gist.github.com/egmontkob/eb114294efbcd5adb1944c9f3cb5feda) in supporting terminals (Ghostty, iTerm2, WezTerm, kitty). Bare `#123` resolves against `issue_repo` or, if unset, the `origin` GitHub remote. Because the TUI captures the mouse, use **Shift+click** (Ghostty) or your terminal's link modifier to open them.

### In-App Markdown Editor

![Promptbook TUI — In-App Markdown Editor](docs/screenshots/tui-editor-dark.png)

### Narrow tmux Split (`< 110` cols)

<img src="docs/screenshots/tui-narrow-dark.png" alt="Promptbook TUI — Narrow tmux Split" width="600" />

## Why Promptbook?

When working alongside coding agents like Claude Code, Antigravity (`agy`), Codex, Gemini CLI, Cursor, or OpenCode, half your context lives in scattered scratchpads, sticky notes, or half-forgotten chat threads.

Promptbook keeps prompts and todos **scoped to the repo you are in**, stored as plain human-readable Markdown files with YAML frontmatter:

- **Humans** browse, search, filter, and edit prompts in a fast, tmux-friendly TUI with rendered Markdown.
- **AI agents** query only the work relevant to them (`promptbook --agent=claude`), read full instructions, and mark tasks done with an audit note—updating your open TUI in real time.

## Highlights

- **Responsive, Terminal-Native Charm TUI** — Single-pane list/viewer for narrow tmux splits (`< 110` cols) that expands to titled rounded split-panes at `>= 110` cols (configurable in `,` settings). Uses your terminal's native ANSI palette for both chrome and Glamour Markdown, 1-cell priority circles (`●` with footer legend), and a live completion progress bar.
- **Built-in Glamour Markdown Viewer & Editor** — Write prompts in-app without spawning `$EDITOR`, get live iA Writer-style inline Markdown styling as you type (headings, bold, italic, inline code, lists, blockquotes, links), toggle full Glamour preview with `Ctrl+P`, and assign agents with inline autocomplete (`claude`, `agy`, `codex`, `gemini`, `cursor`, `copilot`, `opencode`, `aider`, or any custom name).
- **Live Auto-Reload (`fsnotify`)** — Keep the TUI open next to an agent; changes written via the CLI or git branch switches/merges appear automatically while protecting any unsaved in-app edits with a non-destructive notice (plus `r` for manual refresh).
- **CWD-Aware Markdown Store** — Automatically discovers `.promptbook/` by walking up to your Git root (or `$HOME` outside Git). No database, no daemon, atomic file writes.
- **Zero-Touch Root `.gitignore`** — Toggle local-only vs. git-tracked mode inside `.promptbook/.gitignore` during onboarding, via `promptbook init`, or anytime in TUI settings (`,`).
- **Strict `--agent=<name>` Isolation** — `promptbook --agent=claude` returns open prompts assigned to `claude` (case-insensitive) **or** unassigned, strictly excluding prompts assigned to other agents.
- **Agent Dispatch & Auto-Fire on Due (Rex & tmux)** — Press `x` in the TUI (or run `promptbook dispatch <id>` / `--due`) to send prompts straight to your coding agent in **Rex** or **tmux**. Configure each prompt to **auto-fire** on due (checked every 30s while the TUI is open) and either launch a **new** visible split or **reuse** an existing live agent running in the same workspace CWD, closing the loop end-to-end via `promptbook show` and `promptbook done`.
- **Per-Task Activity Log** — Every `created`, `updated`, `dispatched`, `completed`, and `reopened` event is recorded with timestamp, actor, and optional note.
- **One-Command Agent Skill & Shell Alias** — Install the bundled `SKILL.md` for your coding agent and optionally bind `pb` in `zsh`, `bash`, or `fish`.

## Installation

### With Homebrew (macOS & Linux)

```sh
brew install gcg/tap/promptbook
```

Upgrade later with:

```sh
brew upgrade promptbook
```

### With `go install` (Go 1.27+)

```sh
go install github.com/gcg/promptbook/cmd/promptbook@latest
```

### Build from Source

```sh
git clone https://github.com/gcg/promptbook.git
cd promptbook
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

# Dispatch a prompt directly to a live agent in Rex or tmux (or auto-fire due items)
promptbook add --title "Run nightly checks" --agent claude --due "+2h" --auto-fire --dispatch-mode=new
promptbook dispatch <id>                   # send now (respects prompt's new/reuse mode)
promptbook dispatch <id> --mode=reuse      # find running agent in this CWD, or fall back to new split
promptbook dispatch --due                  # fire all open due prompts with auto_fire enabled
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
| `agy` | `~/.gemini/config/skills/promptbook/SKILL.md` |
| `gemini` | `~/.gemini/skills/promptbook/SKILL.md` |
| `codex` | `~/.codex/skills/promptbook/SKILL.md` |
| `cursor` | `~/.cursor/skills/promptbook/SKILL.md` |
| `opencode` | `~/.config/opencode/skills/promptbook/SKILL.md` |

## Storage & Git Tracking

### Workspace Layout

```text
.promptbook/
├── .gitignore                          # Contains "*" when local-only; removed when git-tracked
├── config.yaml                         # split_breakpoint (default: 110), default_sort, issue_repo, default_agent, agents
├── prompts/
│   └── 20261130-a1b2c3-fix-auth-race.md
└── plans/
    └── 2026-12-03-x9y8z7-add-oauth-pkce.md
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
| `j` / `k`, `↓` / `↑`, Mouse wheel | Navigate list or scroll Markdown viewer & activity log |
| Click / Double-click | Select item (or focus preview pane); click top-right ID to copy it; opens detail viewer in narrow mode or on double-click |
| `g` / `G` | Jump to top / bottom of viewer |
| `Tab` | Switch active pane between list and preview (split-pane) |
| `Enter` | Open full-screen scrollable viewer |
| `Esc` | Back to list / unfocus preview / clear active search |
| `n` / `e` | Create new prompt / edit selected prompt |
| `Space` | Toggle task `open` / `done`, or step plan `pending` → `active` → `done` (with confirmation) |
| `p` | Cycle priority (`normal` → `high` → `low`) inline |
| `y` | Copy selected prompt body to clipboard (OS clipboard + OSC 52 for tmux/SSH) |
| `i` / `Y` | Copy selected prompt/plan ID to clipboard (also clickable in the top-right header) |
| `x` | Dispatch selected prompt to its agent in Rex or tmux (`new` split or `reuse` live session) |
| `o` | Open linked GitHub issue in browser (detail viewer / focused preview) |
| `d` | Delete selected prompt (`y`/`n` confirmation) |
| `f` | Cycle filter (`all` → `tasks` → `plans` → `open` → `due` → `completed`) |
| `s` | Cycle sort (`default` → `priority` → `created` → `updated`) |
| `/` | Live search across title, body, agent, and ID (`Enter` apply, `Esc` clear) |
| `r` | Refresh prompts and plans from disk |
| `m` | Toggle mouse capture (disables click/scroll capture for native terminal drag-select) |
| `,` | Open settings (git tracking, split breakpoint, default sort, issue repo) |
| `a` | Open about popup (version, latest GitHub release, website link `gcg.me/promptbook`) |
| `?` | Toggle keybindings help |
| `q` / `Ctrl+C` | Quit |

### In-App Editor (`n` / `e`)

| Key | Action |
| --- | --- |
| `Enter` / `Tab` / `Shift+Tab` | Move between Title, Priority, Agent, Due, Body, Auto-fire, and Dispatch (`Enter` inserts newlines in Body) |
| `←` / `→` / `h` / `l` / `Space` | Cycle Priority (`low` / `normal` / `high`), toggle Auto-fire (`off` / `on`), or cycle Dispatch (`new` / `reuse`) |
| `↓` / `↑` / `→` (on Agent) | Cycle or accept inline agent autocomplete presets (`claude`, `agy`, `codex`, `gemini`, `cursor`, `copilot`, `opencode`, `aider`, or type any custom name; leave blank for `any`) |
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
| `--agent <name>` | Filter open prompts on root/`list`; assign agent on `add`/`update`; target agent on `dispatch` |
| `--json` | Emit structured JSON output |
| `-v, --version` | Print version |

### Commands

| Command | Description & Key Flags |
| --- | --- |
| `promptbook` | Launch interactive TUI (or list open prompts when `--agent=<name>` is passed) |
| `promptbook init` | Initialize `.promptbook/` (`--git-ignore` default, `--git-track`) |
| `promptbook add` | Add a prompt (`--title` required, `--body` or stdin, `--priority=high\|normal\|low`, `--due`, `--agent`, `--auto-fire`, `--dispatch-mode=new\|reuse`, `--actor`, `--git-track`) |
| `promptbook update <id>` | Update a prompt in place (`edit` alias; `--title`, `--body` or stdin, `--priority`, `--due`, `--agent`, `--auto-fire`, `--dispatch-mode`, `--actor`, `--note`) |
| `promptbook dispatch` | Send a prompt (`<id>`) or all due auto-fire prompts (`--due`) to Rex/tmux (`--mode=new\|reuse`, `--agent`, `--dry-run`, `--actor`) |
| `promptbook list` | List prompts and plans (`--status=open\|pending\|active\|done\|all`, `--kind=all\|prompt\|plan`, `--priority`, `--due-only`, `--due-now`, `--agent`) |
| `promptbook plan enable` | Configure `issue_repo` (`--issue-repo=owner/repo`) and print the `AGENTS.md` override snippet |
| `promptbook plan config` | Print effective workspace planning settings (`issue_repo`) |
| `promptbook plan add` | Add an implementation plan in `.promptbook/plans/` (`--title` required, `--body` or stdin, `--issue <url>`, `--priority`, `--due`, `--agent`, `--actor`) |
| `promptbook plan start <id>` | Mark a plan `active` (`--actor`, `--note`) |
| `promptbook plan update <id>` | Update a plan's title, body (flag or stdin), issue URL, priority, due, or agent (`--actor`, `--note`) |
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
