package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
)

func execCLI(t *testing.T, opts RootOptions, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	opts.Stdout = &stdout
	opts.Stderr = &stderr
	cmd := NewRootCmd(opts)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func TestAgentShorthandFiltering(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(filepath.Join(dir, store.DirName), true)
	if err != nil {
		t.Fatalf("init store: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	pClaude := model.NewPrompt("aaa111", "Claude Only Task", "secret for claude", "user", now)
	pClaude.Agent = "claude"
	pAgy := model.NewPrompt("bbb222", "Agy Task", "work for agy", "user", now.Add(time.Second))
	pAgy.Agent = "AGY" // verify case-insensitive matching
	pUnassigned := model.NewPrompt("ccc333", "Shared Task", "anyone can do this", "user", now.Add(2*time.Second))

	for i := range []*model.Prompt{&pClaude, &pAgy, &pUnassigned} {
		p := []*model.Prompt{&pClaude, &pAgy, &pUnassigned}[i]
		if err := s.Save(p); err != nil {
			t.Fatalf("save prompt %s: %v", p.ID, err)
		}
	}

	stdout, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "--agent=agy")
	if err != nil {
		t.Fatalf("unexpected error: %v (stderr: %s)", err, stderr)
	}
	if !strings.Contains(stdout, "Agy Task") {
		t.Fatalf("expected output to contain agy prompt, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Shared Task") {
		t.Fatalf("expected output to contain unassigned prompt, got:\n%s", stdout)
	}
	if strings.Contains(stdout, "Claude Only Task") || strings.Contains(stdout, "aaa111") {
		t.Fatalf("expected output NOT to contain claude prompt, got:\n%s", stdout)
	}
}

func TestReadUninitializedDirExitsZero(t *testing.T) {
	dir := t.TempDir()

	stdout, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "--agent=claude")
	if err != nil {
		t.Fatalf("expected exit 0 in uninitialized dir, got error: %v (stderr: %s)", err, stderr)
	}
	if strings.TrimSpace(stdout) != "" {
		t.Fatalf("expected clean empty output, got %q", stdout)
	}
	if _, statErr := os.Stat(filepath.Join(dir, store.DirName)); !os.IsNotExist(statErr) {
		t.Fatalf("expected %s not to be created on read", store.DirName)
	}

	// JSON mode should also succeed cleanly with empty array.
	jsonOut, _, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "list", "--json")
	if err != nil {
		t.Fatalf("expected list --json to exit 0, got: %v", err)
	}
	if strings.TrimSpace(jsonOut) != "[]" {
		t.Fatalf("expected empty JSON array, got %q", jsonOut)
	}
}

func TestAddShowDoneReopenLogFlow(t *testing.T) {
	dir := t.TempDir()

	// 1. Add prompt
	addOut, stderr, err := execCLI(t, RootOptions{Version: "test"},
		"-C", dir, "add",
		"--title", "Ship PR 4",
		"--body", "Implement Cobra CLI commands",
		"--priority", "high",
		"--agent", "claude",
		"--due", "tomorrow 07:00",
		"--actor", "claude",
		"--json",
	)
	if err != nil {
		t.Fatalf("add failed: %v (stderr: %s)", err, stderr)
	}
	var created model.Prompt
	if err := json.Unmarshal([]byte(addOut), &created); err != nil {
		t.Fatalf("unmarshal add output: %v\noutput: %s", err, addOut)
	}
	if created.ID == "" {
		t.Fatalf("expected generated ID")
	}
	if created.Priority != model.PriorityHigh || created.Agent != "claude" || created.Due == nil {
		t.Fatalf("unexpected created prompt fields: %+v", created)
	}
	// Default init should be gitignored.
	s := store.Open(filepath.Join(dir, store.DirName))
	if !s.IsGitIgnored() {
		t.Fatalf("expected newly initialized store to be gitignored by default")
	}

	// 2. Show prompt as JSON
	showOut, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "show", created.ID, "--json")
	if err != nil {
		t.Fatalf("show failed: %v (stderr: %s)", err, stderr)
	}
	var shown model.Prompt
	if err := json.Unmarshal([]byte(showOut), &shown); err != nil {
		t.Fatalf("unmarshal show output: %v\noutput: %s", err, showOut)
	}
	if shown.ID != created.ID || shown.Title != "Ship PR 4" || shown.Body != "Implement Cobra CLI commands" {
		t.Fatalf("unexpected shown prompt: %+v", shown)
	}

	// 3. Done
	if _, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "done", created.ID, "--actor", "claude"); err != nil {
		t.Fatalf("done failed: %v (stderr: %s)", err, stderr)
	}

	// 4. Reopen (without --actor, using --agent fallback)
	if _, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "reopen", created.ID, "--agent", "agy"); err != nil {
		t.Fatalf("reopen failed: %v (stderr: %s)", err, stderr)
	}

	// 5. Log
	logOut, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "log", created.ID)
	if err != nil {
		t.Fatalf("log failed: %v (stderr: %s)", err, stderr)
	}
	for _, want := range []string{"created", "completed", "reopened", "claude", "agy"} {
		if !strings.Contains(logOut, want) {
			t.Fatalf("expected log output to contain %q, got:\n%s", want, logOut)
		}
	}

	// Verify structured log via --json
	logJSON, _, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "log", created.ID, "--json")
	if err != nil {
		t.Fatalf("log --json failed: %v", err)
	}
	var history []model.HistoryEntry
	if err := json.Unmarshal([]byte(logJSON), &history); err != nil {
		t.Fatalf("unmarshal log json: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("expected 3 history entries, got %d: %+v", len(history), history)
	}
	if history[0].Action != "created" || history[0].Actor != "claude" {
		t.Fatalf("unexpected entry 0: %+v", history[0])
	}
	if history[1].Action != "completed" || history[1].Actor != "claude" {
		t.Fatalf("unexpected entry 1: %+v", history[1])
	}
	if history[2].Action != "reopened" || history[2].Actor != "agy" {
		t.Fatalf("unexpected entry 2: %+v", history[2])
	}
}

func TestAddReadsBodyFromStdin(t *testing.T) {
	dir := t.TempDir()
	stdinBody := "Line one from stdin\nLine two from stdin\n"

	addOut, stderr, err := execCLI(t, RootOptions{
		Version: "test",
		Stdin:   strings.NewReader(stdinBody),
	}, "-C", dir, "add", "--title", "Piped Prompt", "--json")
	if err != nil {
		t.Fatalf("add from stdin failed: %v (stderr: %s)", err, stderr)
	}

	var created model.Prompt
	if err := json.Unmarshal([]byte(addOut), &created); err != nil {
		t.Fatalf("unmarshal add output: %v", err)
	}
	if created.Body != "Line one from stdin\nLine two from stdin" {
		t.Fatalf("expected stdin body, got %q", created.Body)
	}
	if len(created.History) != 1 || created.History[0].Actor != "user" {
		t.Fatalf("expected default actor 'user', got %+v", created.History)
	}
}

func TestInitDeleteAndListFilters(t *testing.T) {
	dir := t.TempDir()

	if _, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "init", "--git-track"); err != nil {
		t.Fatalf("init --git-track failed: %v (stderr: %s)", err, stderr)
	}
	s := store.Open(filepath.Join(dir, store.DirName))
	if s.IsGitIgnored() {
		t.Fatalf("expected --git-track to leave store tracked (not gitignored)")
	}

	now := time.Now().UTC().Truncate(time.Second)
	past := now.Add(-1 * time.Hour)
	future := now.Add(24 * time.Hour)

	pOverdue := model.NewPrompt("due001", "Overdue High", "", "user", now)
	pOverdue.Priority = model.PriorityHigh
	pOverdue.Due = &past
	pFuture := model.NewPrompt("due002", "Future Low", "", "user", now)
	pFuture.Priority = model.PriorityLow
	pFuture.Due = &future
	pDone := model.NewPrompt("don003", "Already Done", "", "user", now)
	pDone.Status = model.StatusDone

	for _, p := range []*model.Prompt{&pOverdue, &pFuture, &pDone} {
		if err := s.Save(p); err != nil {
			t.Fatalf("save %s: %v", p.ID, err)
		}
	}

	// --due-now returns only overdue
	out, _, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "list", "--due-now")
	if err != nil {
		t.Fatalf("list --due-now failed: %v", err)
	}
	if !strings.Contains(out, "Overdue High") || strings.Contains(out, "Future Low") || strings.Contains(out, "Already Done") {
		t.Fatalf("unexpected --due-now output:\n%s", out)
	}

	// --status done returns only done
	out, _, err = execCLI(t, RootOptions{Version: "test"}, "-C", dir, "list", "--status", "done")
	if err != nil {
		t.Fatalf("list --status done failed: %v", err)
	}
	if !strings.Contains(out, "Already Done") || strings.Contains(out, "Overdue High") {
		t.Fatalf("unexpected --status done output:\n%s", out)
	}

	// delete removes prompt
	if _, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "delete", "due002"); err != nil {
		t.Fatalf("delete failed: %v (stderr: %s)", err, stderr)
	}
	if _, err := s.Get("due002"); err == nil {
		t.Fatalf("expected due002 to be deleted")
	}
}

func TestRootLaunchesTUIWhenNoAgentFlag(t *testing.T) {
	dir := t.TempDir()
	called := false
	var gotLoc store.Location

	_, stderr, err := execCLI(t, RootOptions{
		Version: "test",
		LaunchTUI: func(loc store.Location) error {
			called = true
			gotLoc = loc
			return nil
		},
	}, "-C", dir)
	if err != nil {
		t.Fatalf("unexpected error: %v (stderr: %s)", err, stderr)
	}
	if !called {
		t.Fatalf("expected LaunchTUI to be called when --agent is not set")
	}
	if gotLoc.WorkspaceDir != filepath.Clean(dir) {
		t.Fatalf("expected WorkspaceDir %q, got %q", filepath.Clean(dir), gotLoc.WorkspaceDir)
	}
}

func TestInitPreservesExistingGitTrackingMode(t *testing.T) {
	dir := t.TempDir()

	if _, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "init", "--git-track"); err != nil {
		t.Fatalf("init --git-track failed: %v (stderr: %s)", err, stderr)
	}
	s := store.Open(filepath.Join(dir, store.DirName))
	if s.IsGitIgnored() {
		t.Fatalf("expected store to be git-tracked")
	}

	// Re-running init without flags must preserve git-tracked mode.
	out, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "init")
	if err != nil {
		t.Fatalf("re-running init failed: %v (stderr: %s)", err, stderr)
	}
	if s.IsGitIgnored() {
		t.Fatalf("expected re-running init without flags to preserve git-tracked mode, output: %s", out)
	}

	// Explicitly passing --git-ignore flips it to gitignored.
	if _, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "init", "--git-ignore"); err != nil {
		t.Fatalf("init --git-ignore failed: %v (stderr: %s)", err, stderr)
	}
	if !s.IsGitIgnored() {
		t.Fatalf("expected init --git-ignore to enable gitignore")
	}
}

func TestSkillPrintInstallAndAliasCommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", t.TempDir())

	// skill print
	printOut, stderr, err := execCLI(t, RootOptions{Version: "test"}, "skill", "print")
	if err != nil {
		t.Fatalf("skill print failed: %v (stderr: %s)", err, stderr)
	}
	if !strings.Contains(printOut, "promptbook --agent=") {
		t.Fatalf("expected SKILL.md content from skill print, got:\n%s", printOut)
	}

	// skill install claude
	installOut, stderr, err := execCLI(t, RootOptions{Version: "test"}, "skill", "install", "claude")
	if err != nil {
		t.Fatalf("skill install claude failed: %v (stderr: %s)", err, stderr)
	}
	wantSkillPath := filepath.Join(home, ".claude", "skills", "promptbook", "SKILL.md")
	if !strings.Contains(installOut, wantSkillPath) {
		t.Fatalf("expected output to contain %q, got:\n%s", wantSkillPath, installOut)
	}
	if _, err := os.Stat(wantSkillPath); err != nil {
		t.Fatalf("expected installed skill file at %s: %v", wantSkillPath, err)
	}

	// alias (default pb, auto-detected zsh)
	aliasOut, stderr, err := execCLI(t, RootOptions{Version: "test"}, "alias")
	if err != nil {
		t.Fatalf("alias failed: %v (stderr: %s)", err, stderr)
	}
	wantRC := filepath.Join(home, ".zshrc")
	if !strings.Contains(aliasOut, wantRC) {
		t.Fatalf("expected alias output to mention %q, got:\n%s", wantRC, aliasOut)
	}
	rcData, err := os.ReadFile(wantRC)
	if err != nil {
		t.Fatalf("read %s: %v", wantRC, err)
	}
	if !strings.Contains(string(rcData), "alias pb='promptbook' # promptbook-alias") {
		t.Fatalf("expected alias line in %s, got:\n%s", wantRC, string(rcData))
	}
}

func TestMarkdownFormatOverdueIndicator(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(filepath.Join(dir, store.DirName), true)
	if err != nil {
		t.Fatalf("init store: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	past := now.Add(-1 * time.Hour)
	future := now.Add(24 * time.Hour)

	pOverdue := model.NewPrompt("ov0001", "Overdue Open", "", "user", now)
	pOverdue.Due = &past
	pFuture := model.NewPrompt("fu0001", "Future Open", "", "user", now)
	pFuture.Due = &future
	pDonePast := model.NewPrompt("dp0001", "Done Past", "", "user", now)
	pDonePast.Status = model.StatusDone
	pDonePast.Due = &past

	for _, p := range []*model.Prompt{&pOverdue, &pFuture, &pDonePast} {
		if err := s.Save(p); err != nil {
			t.Fatalf("save %s: %v", p.ID, err)
		}
	}

	out, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "list", "--status", "all")
	if err != nil {
		t.Fatalf("list failed: %v (stderr: %s)", err, stderr)
	}
	wantOverdue := "due: " + past.Format(time.RFC3339) + " (OVERDUE)"
	if !strings.Contains(out, wantOverdue) {
		t.Fatalf("expected overdue indicator %q in output:\n%s", wantOverdue, out)
	}
	if strings.Contains(out, future.Format(time.RFC3339)+" (OVERDUE)") {
		t.Fatalf("did not expect OVERDUE on future prompt:\n%s", out)
	}
	// Done prompt with past due must not show (OVERDUE) on its metadata line.
	doneIdx := strings.Index(out, "## [dp0001] Done Past")
	if doneIdx == -1 {
		t.Fatalf("expected Done Past in output:\n%s", out)
	}
	if strings.Contains(out[doneIdx:], "(OVERDUE)") {
		t.Fatalf("did not expect OVERDUE on completed prompt:\n%s", out[doneIdx:])
	}
}

func TestPlanSubcommandsLifecycle(t *testing.T) {
	dir := t.TempDir()

	// 1. plan config before init returns empty issue_repo cleanly.
	cfgOut, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "plan", "config", "--json")
	if err != nil {
		t.Fatalf("plan config failed: %v (stderr: %s)", err, stderr)
	}
	var cfgResp struct {
		IssueRepo string `json:"issue_repo"`
	}
	if err := json.Unmarshal([]byte(cfgOut), &cfgResp); err != nil || cfgResp.IssueRepo != "" {
		t.Fatalf("expected empty issue_repo, got %q (err=%v)", cfgOut, err)
	}

	// 2. plan enable sets issue_repo and prints AGENTS.md snippet.
	enOut, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "plan", "enable", "--issue-repo", "poltio/issues")
	if err != nil {
		t.Fatalf("plan enable failed: %v (stderr: %s)", err, stderr)
	}
	if !strings.Contains(enOut, "poltio/issues") || !strings.Contains(enOut, ".promptbook/plans/") {
		t.Fatalf("expected issue_repo and AGENTS.md snippet in output:\n%s", enOut)
	}
	cfgOut, _, err = execCLI(t, RootOptions{Version: "test"}, "-C", dir, "plan", "config", "--json")
	if err != nil {
		t.Fatalf("plan config after enable: %v", err)
	}
	if err := json.Unmarshal([]byte(cfgOut), &cfgResp); err != nil || cfgResp.IssueRepo != "poltio/issues" {
		t.Fatalf("expected poltio/issues, got %q (err=%v)", cfgOut, err)
	}

	// 3. plan add creates pending plan in .promptbook/plans/.
	addOut, stderr, err := execCLI(t, RootOptions{Version: "test"},
		"-C", dir, "plan", "add",
		"--title", "Add PKCE",
		"--issue", "https://github.com/poltio/issues/issues/42",
		"--agent", "claude",
		"--body", "Initial steps",
		"--json",
	)
	if err != nil {
		t.Fatalf("plan add failed: %v (stderr: %s)", err, stderr)
	}
	var created model.Prompt
	if err := json.Unmarshal([]byte(addOut), &created); err != nil {
		t.Fatalf("unmarshal plan add: %v", err)
	}
	if created.Kind != model.KindPlan || created.Status != model.StatusPending || created.Issue != "https://github.com/poltio/issues/issues/42" {
		t.Fatalf("unexpected plan: %+v", created)
	}

	// 4. plan start -> active with activated history.
	startOut, stderr, err := execCLI(t, RootOptions{Version: "test"},
		"-C", dir, "plan", "start", created.ID, "--actor", "claude", "--note", "Starting work", "--json",
	)
	if err != nil {
		t.Fatalf("plan start failed: %v (stderr: %s)", err, stderr)
	}
	var started model.Prompt
	_ = json.Unmarshal([]byte(startOut), &started)
	if started.Status != model.StatusActive || started.History[len(started.History)-1].Action != "activated" {
		t.Fatalf("unexpected started plan: %+v", started)
	}

	// 5. plan update updates body & issue in place.
	updOut, stderr, err := execCLI(t, RootOptions{Version: "test"},
		"-C", dir, "plan", "update", created.ID,
		"--body", "Updated steps",
		"--issue", "https://github.com/poltio/issues/issues/43",
		"--actor", "claude",
		"--note", "Linked issue",
		"--json",
	)
	if err != nil {
		t.Fatalf("plan update failed: %v (stderr: %s)", err, stderr)
	}
	var updated model.Prompt
	_ = json.Unmarshal([]byte(updOut), &updated)
	if updated.Body != "Updated steps" || updated.Issue != "https://github.com/poltio/issues/issues/43" || updated.History[len(updated.History)-1].Action != "updated" {
		t.Fatalf("unexpected updated plan: %+v", updated)
	}

	// 6. done -> reopen transitions plan back to active (while prompt reopens to open).
	if _, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "done", created.ID, "--actor", "claude"); err != nil {
		t.Fatalf("done plan: %v (stderr: %s)", err, stderr)
	}
	reopenOut, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "reopen", created.ID, "--actor", "claude", "--json")
	if err != nil {
		t.Fatalf("reopen plan: %v (stderr: %s)", err, stderr)
	}
	var reopened model.Prompt
	_ = json.Unmarshal([]byte(reopenOut), &reopened)
	if reopened.Status != model.StatusActive {
		t.Fatalf("expected reopened plan status active, got %q", reopened.Status)
	}
}

func TestListKindAndAgentIsolationWithPlans(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(filepath.Join(dir, store.DirName), true)
	if err != nil {
		t.Fatalf("init store: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)

	taskClaude := model.NewPrompt("t1", "Claude Task", "", "user", now)
	taskClaude.Agent = "claude"
	planPending := model.NewPlan("p1", "Shared Pending Plan", "", "https://github.com/org/repo/issues/1", "user", now)
	planActive := model.NewPlan("p2", "Claude Active Plan", "", "", "user", now)
	planActive.Agent = "claude"
	planActive.Status = model.StatusActive
	planCodex := model.NewPlan("p3", "Codex Plan", "", "", "user", now)
	planCodex.Agent = "codex"
	planDone := model.NewPlan("p4", "Done Plan", "", "", "user", now)
	planDone.Status = model.StatusDone

	for _, item := range []*model.Prompt{&taskClaude, &planPending, &planActive, &planCodex, &planDone} {
		if err := s.Save(item); err != nil {
			t.Fatalf("save %s: %v", item.ID, err)
		}
	}

	// --agent=claude includes open prompt + pending/active plans for claude or unassigned; excludes codex & done.
	out, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "--agent=claude")
	if err != nil {
		t.Fatalf("--agent=claude failed: %v (stderr: %s)", err, stderr)
	}
	for _, want := range []string{"Claude Task", "Shared Pending Plan", "Claude Active Plan", "kind: plan", "issue: https://github.com/org/repo/issues/1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
	for _, forbid := range []string{"Codex Plan", "Done Plan"} {
		if strings.Contains(out, forbid) {
			t.Fatalf("did not expect %q in output:\n%s", forbid, out)
		}
	}

	// list --kind=plan --status=all returns only plans.
	planOnly, stderr, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "list", "--kind=plan", "--status=all", "--json")
	if err != nil {
		t.Fatalf("list --kind=plan failed: %v (stderr: %s)", err, stderr)
	}
	var plans []model.Prompt
	if err := json.Unmarshal([]byte(planOnly), &plans); err != nil {
		t.Fatalf("unmarshal plans: %v", err)
	}
	if len(plans) != 4 {
		t.Fatalf("expected 4 plans, got %d", len(plans))
	}

	// list --kind=prompt and --status=pending / --status=active.
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"-C", dir, "list", "--kind=prompt", "--status=all", "--json"}, 1},
		{[]string{"-C", dir, "list", "--status=pending", "--json"}, 2},
		{[]string{"-C", dir, "list", "--status=active", "--json"}, 1},
	} {
		out, _, err := execCLI(t, RootOptions{Version: "test"}, tc.args...)
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		var got []model.Prompt
		_ = json.Unmarshal([]byte(out), &got)
		if len(got) != tc.want {
			t.Fatalf("%v: got %d items, want %d", tc.args, len(got), tc.want)
		}
	}
}

func TestPlanEdgeCases(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(filepath.Join(dir, store.DirName), true)
	if err != nil {
		t.Fatalf("init store: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	task := model.NewPrompt("t01", "Not a plan", "body", "user", now)
	plan := model.NewPlan("p01", "A plan", "old body", "", "user", now)
	plan.Agent = "claude"
	_ = s.Save(&task)
	_ = s.Save(&plan)

	// plan start/update reject non-plan IDs without modifying them.
	if _, _, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "plan", "start", "t01"); err == nil {
		t.Fatalf("expected plan start on prompt to fail")
	}
	if _, _, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "plan", "update", "t01", "--title", "x"); err == nil {
		t.Fatalf("expected plan update on prompt to fail")
	}

	// plan update via stdin preserves agent when --agent omitted, updates when passed.
	_, _, err = execCLI(t, RootOptions{Version: "test", Stdin: strings.NewReader("stdin body\n")}, "-C", dir, "plan", "update", "p01", "--note", "from stdin")
	if err != nil {
		t.Fatalf("plan update stdin: %v", err)
	}
	got, _ := s.Get("p01")
	if got.Body != "stdin body" || got.Agent != "claude" {
		t.Fatalf("expected stdin body & preserved agent claude, got %+v", got)
	}
	if _, _, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "--agent", "agy", "plan", "update", "p01"); err != nil {
		t.Fatalf("plan update --agent: %v", err)
	}
	if got, _ = s.Get("p01"); got.Agent != "agy" {
		t.Fatalf("expected updated agent agy, got %q", got.Agent)
	}

	// plan config returns an error on malformed config.yaml rather than silently returning "".
	if err := os.WriteFile(filepath.Join(dir, store.DirName, "config.yaml"), []byte("issue_repo: [unclosed\n"), 0o644); err != nil {
		t.Fatalf("write bad config: %v", err)
	}
	if _, _, err := execCLI(t, RootOptions{Version: "test"}, "-C", dir, "plan", "config", "--json"); err == nil {
		t.Fatalf("expected plan config to fail on malformed config.yaml")
	}
}

func TestUpdatePromptCommand(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(filepath.Join(dir, store.DirName), true)
	if err != nil {
		t.Fatalf("init store: %v", err)
	}
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	past := now.Add(-1 * time.Hour)
	p := model.NewPrompt("u01", "Original title", "Original body", "user", past)
	p.Agent = "claude"
	p.Priority = model.PriorityNormal
	p.DispatchedAt = &past
	if err := s.Save(&p); err != nil {
		t.Fatalf("save prompt: %v", err)
	}

	// Update fields in place, including rescheduling due into the future (clears DispatchedAt).
	out, stderr, err := execCLI(t, RootOptions{Version: "test", Now: func() time.Time { return now }},
		"-C", dir, "update", "u01",
		"--title", "Scaled-down title",
		"--body", "Updated body",
		"--priority", "high",
		"--due", "+2h",
		"--agent", "codex",
		"--auto-fire",
		"--dispatch-mode", "reuse",
		"--actor", "agy",
		"--note", "Scaled down scope",
		"--json",
	)
	if err != nil {
		t.Fatalf("update failed: %v (stderr: %s)", err, stderr)
	}
	var updated model.Prompt
	if err := json.Unmarshal([]byte(out), &updated); err != nil {
		t.Fatalf("unmarshal updated: %v", err)
	}
	if updated.Title != "Scaled-down title" ||
		updated.Body != "Updated body" ||
		updated.Priority != model.PriorityHigh ||
		updated.Agent != "codex" ||
		!updated.AutoFire ||
		updated.DispatchMode != model.DispatchReuse ||
		updated.Due == nil || !updated.Due.Equal(now.Add(2*time.Hour)) ||
		updated.DispatchedAt != nil {
		t.Fatalf("unexpected updated prompt: %+v", updated)
	}
	last := updated.History[len(updated.History)-1]
	if last.Actor != "agy" || last.Action != "updated" || last.Detail != "Scaled down scope" {
		t.Fatalf("unexpected history entry: %+v", last)
	}

	// Update body via stdin using the "edit" alias while preserving unset fields.
	_, stderr, err = execCLI(t, RootOptions{
		Version: "test",
		Now:     func() time.Time { return now.Add(time.Minute) },
		Stdin:   strings.NewReader("Body from stdin\n"),
	}, "-C", dir, "edit", "u01", "--actor", "claude", "--note", "from stdin")
	if err != nil {
		t.Fatalf("edit via stdin failed: %v (stderr: %s)", err, stderr)
	}
	got, err := s.Get("u01")
	if err != nil {
		t.Fatalf("get u01: %v", err)
	}
	if got.Body != "Body from stdin" || got.Agent != "codex" || got.Title != "Scaled-down title" {
		t.Fatalf("expected stdin body & preserved fields, got %+v", got)
	}

	// Clear optional fields explicitly.
	_, stderr, err = execCLI(t, RootOptions{Version: "test", Now: func() time.Time { return now.Add(2 * time.Minute) }},
		"-C", dir, "update", "u01",
		"--due", "",
		"--agent", "",
		"--auto-fire=false",
		"--dispatch-mode", "",
	)
	if err != nil {
		t.Fatalf("clear fields failed: %v (stderr: %s)", err, stderr)
	}
	got, _ = s.Get("u01")
	if got.Due != nil || got.Agent != "" || got.AutoFire || got.DispatchMode != "" {
		t.Fatalf("expected cleared optional fields, got %+v", got)
	}

	// Validation & error cases.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"empty title", []string{"-C", dir, "update", "u01", "--title", "   "}},
		{"invalid priority", []string{"-C", dir, "update", "u01", "--priority", "urgent"}},
		{"invalid due", []string{"-C", dir, "update", "u01", "--due", "not-a-date"}},
		{"invalid dispatch-mode", []string{"-C", dir, "update", "u01", "--dispatch-mode", "bogus"}},
		{"not found", []string{"-C", dir, "update", "missing", "--title", "x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := execCLI(t, RootOptions{Version: "test"}, tc.args...); err == nil {
				t.Fatalf("expected %s to fail", tc.name)
			}
		})
	}
}
