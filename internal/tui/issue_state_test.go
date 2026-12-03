package tui_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/tui"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestParseGitHubIssueURL(t *testing.T) {
	owner, repo, num, ok := tui.ParseGitHubIssueURL("https://github.com/poltio/issues/issues/42")
	if !ok || owner != "poltio" || repo != "issues" || num != "42" {
		t.Fatalf("unexpected parse: (%q, %q, %q, %v)", owner, repo, num, ok)
	}
	for _, bad := range []string{"", "https://gitlab.com/a/b/issues/1", "https://github.com/a/b/pull/1", "https://github.com/a/b/issues/abc"} {
		if _, _, _, ok := tui.ParseGitHubIssueURL(bad); ok {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}
}

func TestIssueStateFetcherGHAndRESTFallback(t *testing.T) {
	// 1. gh succeeds -> returns open.
	fGH := tui.NewIssueStateFetcher(
		func(_ context.Context, _ string) ([]byte, error) { return []byte(`{"state":"OPEN"}`), nil },
		nil, "", "",
	)
	if got := fGH(context.Background(), "https://github.com/poltio/issues/issues/42"); got != tui.IssueStateOpen {
		t.Fatalf("gh open: got %q, want open", got)
	}

	// 2. gh fails -> REST API fallback returns closed.
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/repos/poltio/issues/issues/42" {
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"state":"closed"}`)), Header: make(http.Header)}, nil
	})}

	fFallback := tui.NewIssueStateFetcher(
		func(_ context.Context, _ string) ([]byte, error) { return nil, errors.New("gh not found") },
		client, "https://api.github.com", "tok",
	)
	if got := fFallback(context.Background(), "https://github.com/poltio/issues/issues/42"); got != tui.IssueStateClosed {
		t.Fatalf("REST fallback: got %q, want closed", got)
	}

	// 3. Both fail -> IssueStateUnknown (silent degradation).
	fOffline := tui.NewIssueStateFetcher(
		func(_ context.Context, _ string) ([]byte, error) { return nil, errors.New("gh missing") },
		client, "https://api.github.com", "",
	)
	if got := fOffline(context.Background(), "https://github.com/poltio/issues/issues/999"); got != tui.IssueStateUnknown {
		t.Fatalf("offline: got %q, want unknown", got)
	}
}

func TestViewerAsyncIssueStateBadgeAndCaching(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	plan := model.NewPlan("pln10", "Cached Plan", "Body", "https://github.com/poltio/issues/issues/42", "claude", now)
	st, loc := setupTestStore(t, plan)

	var calls atomic.Int32
	m := tui.NewModel(st, loc).WithIssueStateFetcher(func(_ context.Context, u string) tui.IssueState {
		calls.Add(1)
		return tui.IssueStateOpen
	})

	// Resize to split-pane (>= 110) -> returns async fetch Cmd.
	next, cmd := m.Update(tea.WindowSizeMsg{Width: 120, Height: 28})
	m = next.(tui.Model)
	if cmd == nil {
		t.Fatalf("expected async issue state fetch Cmd on split-pane render")
	}
	msg := cmd()
	m = updateModel(t, m, msg)
	if !strings.Contains(stripANSI(m.View()), "poltio/issues#42 (open)") {
		t.Fatalf("expected 'poltio/issues#42 (open)' badge in viewer, got:\n%s", stripANSI(m.View()))
	}

	// Entering full-screen viewer for the same plan must reuse cache (no second fetch).
	next, cmd2 := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(tui.Model)
	if cmd2 != nil {
		_ = cmd2()
	}
	if calls.Load() != 1 {
		t.Fatalf("expected fetcher called once (cached), got %d", calls.Load())
	}
}

func TestIssueStateMsgPreservesViewerScrollAndFilterTriggersFetch(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	task := model.NewPrompt("t01", "Top Task", "Body", "user", now)
	longBody := strings.Repeat("line of plan content\n", 40) + "BOTTOM_MARKER_LINE"
	plan := model.NewPlan("p01", "Long Plan", longBody, "https://github.com/poltio/issues/issues/99", "claude", now.Add(-time.Hour))
	st, loc := setupTestStore(t, task, plan)

	m := tui.NewModel(st, loc).WithIssueStateFetcher(func(_ context.Context, _ string) tui.IssueState {
		return tui.IssueStateClosed
	})
	// Split-pane starts on Top Task (no issue); pressing 'f' twice (tasks -> plans) selects Long Plan and must trigger fetch.
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 20})
	m = updateModel(t, m, keyRune('f')) // tasks
	next, cmd := m.Update(keyRune('f')) // plans -> selects Long Plan
	m = next.(tui.Model)
	if cmd == nil {
		t.Fatalf("expected filter switch to plans to trigger async issue state fetch")
	}

	// Open full-screen viewer, scroll to bottom, then deliver IssueStateMsg -> must stay at bottom.
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = updateModel(t, m, keyRune('G'))
	if !strings.Contains(stripANSI(m.View()), "BOTTOM_MARKER_LINE") {
		t.Fatalf("expected viewer at bottom before IssueStateMsg")
	}
	m = updateModel(t, m, cmd())
	if !strings.Contains(stripANSI(m.View()), "BOTTOM_MARKER_LINE") {
		t.Fatalf("expected IssueStateMsg to preserve viewer scroll position, got:\n%s", stripANSI(m.View()))
	}
}
