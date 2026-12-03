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

- `promptbook list --status=all` — list open and completed prompts and plans (supports `--kind=all|prompt|plan`, `--priority`, `--due-only`, `--due-now`)
- `promptbook reopen <id> --actor=<self>` — reopen a completed prompt (`open`) or plan (`active`)
- `promptbook log <id>` — inspect an item's audit history
- Add `--json` to any command for structured machine-readable output, or `-C <dir>` to target another workspace.

## Implementation Plans & GitHub Issues

When creating or executing an implementation plan (manually or via `superpowers:writing-plans`), store it in `.promptbook/plans/` via `promptbook plan` instead of `docs/superpowers/plans/` or `tasks/`, and mirror all updates to a linked GitHub issue:

1. **Resolve the target GitHub repo:**
   ```sh
   promptbook plan config --json
   ```
   If `issue_repo` is non-empty (e.g. `poltio/issues`), pass `--repo <issue_repo>` to `gh`; otherwise omit `--repo` so `gh` targets the current git repository.
2. **Create the GitHub issue and local plan:**
   - Create the issue with label `agent-plan` (creating the label if missing, or using the GitHub REST API if `gh` is unavailable) containing the full plan Markdown body.
   - Save the local plan with the full issue URL:
     ```sh
     promptbook plan add --title "Plan title" --issue "https://github.com/owner/repo/issues/42" --actor=<self> --body "Full plan Markdown"
     ```
3. **Keep local plan and GitHub issue in sync:**
   - **Start work:** `promptbook plan start <id> --actor=<self> --note "Starting implementation"` and post the matching note as a comment on the GitHub issue.
   - **Update plan:** `promptbook plan update <id> --body "..." --actor=<self> --note "Summary"` and update the issue body (`gh issue edit`) plus post a comment with the activity note.
   - **Finish work:** `promptbook done <id> --actor=<self> --note "Summary"` and post the closing summary comment + `gh issue close`.
   - **Reopen:** `promptbook reopen <id> --actor=<self> --note "Reason"` and reopen the issue (`gh issue reopen`) with a comment.
