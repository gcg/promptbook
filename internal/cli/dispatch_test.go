package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gcg/promptbook/internal/dispatch"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
)

func runWithDispatch(t *testing.T, dir string, d *dispatch.Dispatcher, now time.Time, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd(RootOptions{
		Stdout:     &stdout,
		Stderr:     &stderr,
		Stdin:      strings.NewReader(""),
		Dispatcher: d,
		Now:        func() time.Time { return now },
	})
	cmd.SetArgs(append([]string{"-C", dir}, args...))
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func fakeRexDispatcher(run dispatch.RunFunc) *dispatch.Dispatcher {
	return dispatch.New(run, func(k string) string {
		if k == "REX_SESSION" {
			return "s1"
		}
		return ""
	})
}

func TestAddDispatchFlagsAndBackwardsCompat(t *testing.T) {
	ws := t.TempDir()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	d := fakeRexDispatcher(func(_ context.Context, _, _, _ string, _ ...string) (string, error) { return "", nil })

	// Default add omits dispatch keys in saved file.
	out, _, err := runWithDispatch(t, ws, d, now, "add", "--title", "Plain task", "--body", "hi", "--json")
	if err != nil {
		t.Fatalf("add plain: %v", err)
	}
	var plain model.Prompt
	if err := json.Unmarshal([]byte(out), &plain); err != nil {
		t.Fatalf("unmarshal plain: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(ws, ".promptbook", "prompts"))
	raw, _ := os.ReadFile(filepath.Join(ws, ".promptbook", "prompts", entries[0].Name()))
	if strings.Contains(string(raw), "auto_fire") || strings.Contains(string(raw), "dispatch_mode") {
		t.Fatalf("plain add should omit dispatch keys, got:\n%s", string(raw))
	}

	// Add with --auto-fire and --dispatch-mode=reuse persists both.
	out, _, err = runWithDispatch(t, ws, d, now, "add", "--title", "Auto task", "--body", "go", "--agent", "claude", "--due", "+1h", "--auto-fire", "--dispatch-mode", "reuse", "--json")
	if err != nil {
		t.Fatalf("add auto: %v", err)
	}
	var auto model.Prompt
	if err := json.Unmarshal([]byte(out), &auto); err != nil {
		t.Fatalf("unmarshal auto: %v", err)
	}
	if !auto.AutoFire || auto.DispatchMode != model.DispatchReuse {
		t.Fatalf("unexpected auto prompt: %+v", auto)
	}
}

func TestDispatchSingleDueIdempotencyAndRollback(t *testing.T) {
	ws := t.TempDir()
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	past := base.Add(-10 * time.Minute)
	future := base.Add(2 * time.Hour)

	s, err := store.Init(filepath.Join(ws, ".promptbook"), true)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	pDue := model.NewPrompt("due001", "Due auto", "body", "user", base)
	pDue.Agent, pDue.Due, pDue.AutoFire = "claude", &past, true
	pNoAuto := model.NewPrompt("noa001", "Due manual", "body", "user", base)
	pNoAuto.Agent, pNoAuto.Due, pNoAuto.AutoFire = "claude", &past, false
	pFuture := model.NewPrompt("fut001", "Future auto", "body", "user", base)
	pFuture.Agent, pFuture.Due, pFuture.AutoFire = "agy", &future, true
	for _, p := range []*model.Prompt{&pDue, &pNoAuto, &pFuture} {
		if err := s.Save(p); err != nil {
			t.Fatalf("Save(%s): %v", p.ID, err)
		}
	}

	var calls int
	failNext := false
	d := fakeRexDispatcher(func(_ context.Context, _, _, _ string, _ ...string) (string, error) {
		calls++
		if failNext {
			return "", errors.New("rex offline")
		}
		return "[]", nil
	})

	// Dry-run does not call runner or set dispatched_at.
	out, _, err := runWithDispatch(t, ws, d, base, "dispatch", "due001", "--dry-run", "--json")
	if err != nil || calls != 0 || !strings.Contains(out, `"dry_run": true`) {
		t.Fatalf("dry-run failed: err=%v calls=%d out=%s", err, calls, out)
	}

	// Failed dispatch rolls back dispatched_at so retry is possible.
	failNext = true
	if _, _, err := runWithDispatch(t, ws, d, base, "dispatch", "due001"); err == nil {
		t.Fatalf("expected error when rex fails")
	}
	got, _ := s.Get("due001")
	if got.DispatchedAt != nil {
		t.Fatalf("expected DispatchedAt rollback on error, got %v", got.DispatchedAt)
	}

	// dispatch --due fires only due001; second call is idempotent (0 fired).
	failNext, calls = false, 0
	out, _, err = runWithDispatch(t, ws, d, base, "dispatch", "--due", "--json")
	if err != nil {
		t.Fatalf("dispatch --due: %v", err)
	}
	var items []dispatchOutput
	if err := json.Unmarshal([]byte(out), &items); err != nil || len(items) != 1 || items[0].ID != "due001" {
		t.Fatalf("unexpected --due output: %s (err=%v)", out, err)
	}
	got, _ = s.Get("due001")
	if got.DispatchedAt == nil || got.History[len(got.History)-1].Action != "dispatched" {
		t.Fatalf("expected dispatched_at and history recorded: %+v", got)
	}

	out, _, err = runWithDispatch(t, ws, d, base.Add(time.Minute), "dispatch", "--due", "--json")
	if err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("second dispatch --due should be no-op, got %q (err=%v)", out, err)
	}

	// Reopening clears dispatched_at so it can dispatch again.
	if _, _, err := runWithDispatch(t, ws, d, base.Add(2*time.Minute), "reopen", "due001"); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, _ = s.Get("due001")
	if got.DispatchedAt != nil {
		t.Fatalf("reopen should clear DispatchedAt, got %v", got.DispatchedAt)
	}

	// Done prompt cannot be dispatched until reopened.
	if _, _, err := runWithDispatch(t, ws, d, base.Add(3*time.Minute), "done", "due001"); err != nil {
		t.Fatalf("done: %v", err)
	}
	if _, _, err := runWithDispatch(t, ws, d, base.Add(4*time.Minute), "dispatch", "due001"); err == nil {
		t.Fatalf("expected error dispatching done prompt")
	}

	// Arg validation & --due --agent targeting unassigned due prompt.
	if _, _, err := runWithDispatch(t, ws, d, base, "dispatch"); err == nil {
		t.Fatalf("expected error when neither <id> nor --due provided")
	}
	if _, _, err := runWithDispatch(t, ws, d, base, "dispatch", "due001", "--due"); err == nil {
		t.Fatalf("expected error combining <id> and --due")
	}
	pUnassigned := model.NewPrompt("una001", "Unassigned due", "body", "user", base)
	pUnassigned.Due, pUnassigned.AutoFire = &past, true
	if err := s.Save(&pUnassigned); err != nil {
		t.Fatalf("Save(una001): %v", err)
	}
	out, _, err = runWithDispatch(t, ws, d, base, "dispatch", "--due", "--agent", "claude", "--json")
	if err != nil || !strings.Contains(out, `"agent": "claude"`) {
		t.Fatalf("expected --due --agent claude to dispatch unassigned prompt to claude, got out=%s err=%v", out, err)
	}
}
