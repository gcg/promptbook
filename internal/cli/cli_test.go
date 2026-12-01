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
