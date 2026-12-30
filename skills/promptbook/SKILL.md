---
name: promptbook
description: Manage local workspace prompts and todos stored in .promptbook/ using the promptbook CLI (often aliased as pb). Use when asked to check, read, add, update/edit, or complete promptbook or pb tasks.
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

5. **Update an existing prompt in place** (`edit` is an alias for `update`):
   ```sh
   promptbook update <id> --title "Updated title" --body "Updated Markdown" --actor=<self> --note "What changed"
   ```
   Optional flags: `--agent=<target>` (empty to clear), `--priority=high|normal|low`, `--due="..."` (empty to clear), `--auto-fire`, `--dispatch-mode=new|reuse`.

## Other Useful Commands

- `promptbook list --status=all` — list open and completed prompts and plans (supports `--kind=all|prompt|plan`, `--priority`, `--due-only`, `--due-now`)
- `promptbook reopen <id> --actor=<self>` — reopen a completed prompt (`open`) or plan (`active`)
- `promptbook log <id>` — inspect an item's audit history
- Add `--json` to any command for structured machine-readable output, or `-C <dir>` to target another workspace.

## Rules & Pitfalls

- **Always use the `promptbook` CLI — never write or edit `.md` files directly inside `.promptbook/prompts/` or `.promptbook/plans/`.** Promptbook requires valid YAML frontmatter with an `id` in every `.md` file under those directories; raw Markdown files written directly are skipped and trigger `prompt file warning(s)` in the TUI and `warning:` lines on `stderr`.
- **Use stdin for long Markdown bodies:** `promptbook add`, `promptbook update`, `promptbook plan add`, and `promptbook plan update` read the Markdown body from `stdin` when `--body` is omitted (e.g., `promptbook plan add --title "..." --actor=<self> <<'EOF' ... EOF`).
- **Keep design docs and specs out of `prompts/` and `plans/`:** Do not save raw Markdown specs (such as `*-design.md` from `superpowers:brainstorming`) into `.promptbook/plans/` or `.promptbook/prompts/`. Store them in `.promptbook/specs/` (or another directory outside `prompts/` and `plans/`), or track them via `promptbook plan add`.
- **Handle file warnings:** If `promptbook list` prints `warning: <file>: ...` on `stderr` (or the user reports `prompt file warning(s)` in the TUI), those files are being skipped. Inspect them and either move non-prompt docs out of `prompts/`/`plans/`, re-import them via the CLI, or fix their YAML frontmatter.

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
