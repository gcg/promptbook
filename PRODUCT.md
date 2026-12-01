# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Plain static HTML/CSS/JS in `site/` — zero build step, deployed to GitHub Pages via a GitHub Actions workflow in `.github/workflows/`.

## Users

- **Primary users:** Solo and team software developers working in the terminal (often in `tmux` or over SSH) alongside AI coding agents such as Claude Code, Antigravity (`agy`), Codex, Gemini CLI, Cursor, Copilot, OpenCode, and Aider.
- **Situation and job:** While pairing with one or more coding agents inside a repository, developers need to capture rich Markdown prompts, follow-up tasks, and agent-specific instructions without losing them across scattered scratchpads, sticky notes, or chat threads—and let agents pick up, read, and complete only the tasks relevant to them.

## Product Purpose

Promptbook is a local, CWD-aware, Markdown-first prompt notebook and todo CLI/TUI (`github.com/gcg/promptbook`). It keeps prompts and tasks scoped to the active repository so humans (via a responsive Charm Bubble Tea TUI) and AI coding agents (via a structured CLI and installable `SKILL.md`) share live access to the exact same `.promptbook/` folder. Success means zero-friction capture for humans, clean queue isolation and auditability for agents, and no external database or background service to manage.

## Positioning

Unlike general-purpose note apps, cloud issue trackers, or ephemeral chat history, Promptbook stores every task as an atomically written YAML-frontmatter + Markdown file inside a repo-local `.promptbook/` directory that both a terminal-native TUI (with `fsnotify` live reload) and an agent-facing CLI read and update in real time—with strict `--agent=<name>` queue isolation, per-task activity logs, bundled agent `SKILL.md` installation, and zero-touch root `.gitignore` handling.

## Operating Context

- **Terminal & tmux workflows:** Designed to live in a narrow vertical tmux split (`< 110` cols) beside a coding agent and expand to a split-pane list/preview layout at `>= 110` cols, over local terminals or SSH.
- **Workspace discovery:** Automatically discovers `.promptbook/` by walking up from CWD to the Git root (or `$HOME` outside Git), with `-C`/`--dir` and `PROMPTBOOK_DIR` overrides.
- **Git hygiene:** Local-only by default via `.promptbook/.gitignore` (`*`), or toggleable to git-tracked team sharing by removing `.promptbook/.gitignore`—never modifying the repository's root `.gitignore`.
- **Web surfaces:** Planned web surface(s) (such as a landing page, documentation site, or web companion) will present or complement this CLI/TUI product.

## Capabilities and Constraints

- **Confirmed CLI/TUI capabilities:**
  - Atomic YAML-frontmatter + Markdown storage under `.promptbook/prompts/` and workspace config in `.promptbook/config.yaml`.
  - Responsive Charm Bubble Tea TUI with built-in Glamour Markdown viewer, in-app Markdown editor with inline styling and `Ctrl+P` preview (never spawns `$EDITOR`), inline agent autocomplete, live `fsnotify` reload with unsaved-edit protection, search/filter/sort, and OS + OSC 52 clipboard copy.
  - CLI subcommands (`init`, `add`, `list`, `show`, `done`, `reopen`, `delete`, `log`, `skill print/install`, `alias`) with `--json`, `-C`/`--dir`, and `--agent=<name>` flags.
  - Strict `--agent=<name>` contract: includes prompts where `agent` matches `<name>` (case-insensitive) or is unassigned/empty, and strictly excludes prompts assigned to any other agent.
  - Per-task activity history (`created`, `updated`, `completed`, `reopened`) recording timestamp, actor, and optional detail/note.
  - Embedded `SKILL.md` installer for `claude`, `agy`, `gemini`, `codex`, `cursor`, and `opencode`, plus a collision-checking shell alias installer (`pb` default) for `zsh`, `bash`, and `fish`.
- **Technical constraints:**
  - Go 1.27 binary (`go install github.com/gcg/promptbook/cmd/promptbook@latest` or `make build`).
  - No database, no background daemon, no OS desktop notifications.
  - Adapts TUI chrome and Glamour Markdown to the terminal's native ANSI 0–15 dark or light palette.
- **Undecided product facts:**
  - Exact web surface scope (landing page, docs site, or web companion), web tech stack, and hosting/deploy target.
  - Open-source license (no `LICENSE` file in repository yet).
  - Visual identity assets (logo/wordmark) beyond terminal screenshots.

## Brand Commitments

- **Naming & terminology:** Product name is `Promptbook`; binary/command is `promptbook`; default optional shell alias is `pb`; store directory is `.promptbook/`.
- **Visual direction & craft bar:** Standing preference for the category standard executed at full craft — dark, crisp, open-source CLI/TUI project site sitting alongside **Zellij, Neovim, and Starship** (quickstart-first, zero SaaS hype, copyable commands, compact reference docs).
- **Binding assets or voice rules:** Strictly factual to `README.md`; no logo or wordmark established yet.

## Evidence on Hand

- `README.md` — verified feature overview, installation commands, quickstart workflows, TUI keybindings, CLI reference, and storage format.
- `AGENTS.md` — verified architecture layout and engineering invariants.
- `docs/screenshots/tui-dark.png` — real dark-mode TUI screenshot.
- `docs/screenshots/tui-light.png` — real light-mode TUI screenshot.
- `skills/promptbook/SKILL.md` — bundled agent skill definition.
- **Absences (do not fabricate):** No customer testimonials, user counts, GitHub star/download metrics, benchmarks, case studies, press mentions, or logo/brand-mark files exist yet.

## Product Principles

- **Plain-file durability:** Keep all prompts as human-readable YAML+Markdown files written atomically in `.promptbook/prompts/`, with no database or daemon.
- **Shared live truth for humans and agents:** Both the interactive TUI and agent CLI operate on the same repo-local store with live `fsnotify` reload and per-task audit history.
- **Strict agent isolation:** Filtering by `--agent=<name>` always returns work assigned to that agent or unassigned, and never leaks tasks assigned to another agent.
- **Zero-invasion workspace hygiene:** Never modify the user's root `.gitignore`, check for alias collisions before writing shell RC files, and default to local-only storage until the user opts into git tracking.
- **Terminal-native ergonomics:** Work seamlessly in narrow tmux panes and wide splits, over SSH, and across dark and light terminal themes without leaving the app.
