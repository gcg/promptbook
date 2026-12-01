---
name: promptbook
description: Manage local workspace prompts and todos stored in .promptbook/ using the promptbook CLI (often aliased as pb). Use when asked to check, read, add, or complete promptbook or pb tasks.
---

# Promptbook

Use `promptbook` to inspect, execute, complete, and record workspace-scoped prompts and follow-up todos stored in `.promptbook/`.

## Quick Workflow

Replace `<self>` with your agent name (for example `claude`, `agy`, `codex`, `gemini`, `cursor`, or `opencode`):

1. **Check assigned and shared open prompts:**
   ```sh
   promptbook --agent=<self>
   ```
   Returns open prompts assigned to `<self>` or unassigned, sorted by urgency/priority. Exits `0` quietly if the workspace has no `.promptbook/` directory.

2. **Read a prompt in full:**
   ```sh
   promptbook show <id>
   ```

3. **Mark a prompt done after completing it:**
   ```sh
   promptbook done <id> --actor=<self> --note "Summary of what was done"
   ```

4. **Add a new prompt or follow-up task:**
   ```sh
   promptbook add --title "Short title" --body "Markdown details" --actor=<self>
   ```
   Optional flags: `--agent=<target>`, `--priority=high|normal|low`, `--due="tomorrow 07:00"`.

## Other Useful Commands

- `promptbook list --status=all` — list open and completed prompts (supports `--priority`, `--due-only`, `--due-now`)
- `promptbook reopen <id> --actor=<self>` — reopen a completed prompt
- `promptbook log <id>` — inspect a prompt's audit history
- Add `--json` to any command for structured machine-readable output, or `-C <dir>` to target another workspace.
