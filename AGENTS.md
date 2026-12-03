# AGENTS.md — Promptbook Engineering Guide

## Overview

**Promptbook** (`promptbook`, Go module `github.com/gcg/promptbook`, Go 1.27) is a local, CWD-aware, Markdown-first prompt notebook and todo CLI/TUI built with Charm (`charm.land`). It serves both humans (responsive TUI) and AI agents (clean CLI + installable `SKILL.md`) from the same `.promptbook/` store.

## Repository Layout

```text
cmd/promptbook/          # Binary entrypoint
internal/
  model/                 # Prompt struct, YAML+Markdown codec, due parser, sort/filter
  store/                 # CWD discovery, config + .promptbook/.gitignore toggle, atomic file store
  cli/                   # Cobra subcommands, --agent shorthand, Markdown & JSON formatters
  skill/                 # Embedded SKILL.md printer & installer (claude/agy)
  alias/                 # Shell alias installer with PATH/RC collision checks
  tui/                   # Responsive Bubble Tea TUI, Glamour viewer, in-app editor, fsnotify reload
skills/promptbook/       # Bundled SKILL.md embedded via //go:embed
docs/                    # TUI screenshots
```

## Go & Charm Conventions

- **Testability first:** Keep CLI entrypoints and subcommands injectable (e.g., `run(args []string, stdout, stderr io.Writer) int`) and write table-driven tests using `t.TempDir()`.
- **Storage invariants:**
  - Prompts live as standalone YAML-frontmatter + Markdown files inside `.promptbook/prompts/` and must be written atomically (temp file in `.promptbook/prompts/` + rename).
  - Never modify the user's root `.gitignore`. Git tracking is toggled strictly inside `.promptbook/.gitignore` without invoking `git`.
- **Agent filtering contract:** `--agent=<name>` includes prompts where `agent == <name>` (case-insensitive) **or** `agent == null`/empty, and strictly excludes prompts assigned to any other agent.
- **TUI invariants:**
  - Built-in Glamour Markdown viewer and in-app Markdown editor only (never launch `$EDITOR`).
  - Responsive layout must work cleanly in narrow tmux panes (`width < 110` cols) and expand to split-pane at `width >= 110` cols.
  - Adapt TUI colors and Glamour Markdown styling to the terminal's dark or light background.
  - Every time the UI is updated, the agent responsible for the change must also update `README.md` and update the screenshots in `docs/screenshots/` if required.
  - No OS desktop notifications or background daemons.

## Verification Commands

Every PR must build cleanly and pass all tests and static checks:

```sh
go test -race ./...
go vet ./...
go build -o bin/promptbook ./cmd/promptbook
```

Or via `Makefile`: `make test`, `make vet`, `make build`.

## PR Policy

- **Assignee:** Every PR opened by an agent on the user's behalf must be assigned to the user (`--assignee @me`).
- One logical change per PR (one feature slice, one refactor, one bug fix). Never mix refactoring with behavior changes.
- Target under **300 changed lines**; hard limit **500** (lockfiles, generated code, snapshots, and migrations don't count; tests count and may push past the target).
- If a task exceeds the limit, split it into a sequence of PRs, each building and passing tests on its own. Propose the split plan before starting.
- Pure mechanical changes (renames, formatting, dependency bumps) can be larger in their own PR and must say so in the title.
- Exceptions require explicit user approval before writing code, the `large-pr-approved` label, no unapproved behavior changes, and a review guide in the PR description.

## Plans

- Ignore default plan folders (such as `docs/superpowers/plans/`). Use the `promptbook` skill to store implementation plans in `.promptbook/plans/` and mirror them to GitHub issues.
