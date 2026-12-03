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
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/tui"
)

func TestNewLatestReleaseFetcher(t *testing.T) {
	t.Run("success with auth and user-agent", func(t *testing.T) {
		var gotPath, gotAuth, gotUA string
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotPath = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			gotUA = r.Header.Get("User-Agent")
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v1.2.3"}`)),
				Header:     make(http.Header),
			}, nil
		})}
		f := tui.NewLatestReleaseFetcher(client, "https://api.github.com", "gcg/promptbook", "secret-tok")
		tag, err := f(context.Background())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tag != "v1.2.3" {
			t.Fatalf("got tag %q, want v1.2.3", tag)
		}
		if gotPath != "/repos/gcg/promptbook/releases/latest" {
			t.Fatalf("unexpected path: %q", gotPath)
		}
		if gotAuth != "Bearer secret-tok" {
			t.Fatalf("unexpected auth header: %q", gotAuth)
		}
		if gotUA != "promptbook" {
			t.Fatalf("unexpected user-agent: %q", gotUA)
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Header:     make(http.Header),
			}, nil
		})}
		f := tui.NewLatestReleaseFetcher(client, "https://api.github.com", "gcg/promptbook", "")
		if _, err := f(context.Background()); err == nil {
			t.Fatalf("expected error on 403 response")
		}
	})

	t.Run("empty tag", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"tag_name":""}`)),
				Header:     make(http.Header),
			}, nil
		})}
		f := tui.NewLatestReleaseFetcher(client, "https://api.github.com", "gcg/promptbook", "")
		if _, err := f(context.Background()); err == nil {
			t.Fatalf("expected error on empty tag_name")
		}
	})
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		name    string
		current string
		latest  string
		wantCmp int
		wantOK  bool
	}{
		{"equal with v", "v1.1.0", "v1.1.0", 0, true},
		{"equal mixed v", "1.1.0", "v1.1.0", 0, true},
		{"outdated patch", "v1.1.0", "v1.1.1", -1, true},
		{"outdated minor", "v1.0.10", "v1.1.0", -1, true},
		{"outdated major", "v1.9.9", "v2.0.0", -1, true},
		{"ahead", "v1.2.0", "v1.1.0", 1, true},
		{"git describe ahead", "v1.1.0-3-gabc1234", "v1.1.0", 1, true},
		{"prerelease behind release", "v1.2.0-rc.1", "v1.2.0", -1, true},
		{"dev non-semver", "dev", "v1.1.0", 0, false},
		{"empty non-semver", "", "v1.1.0", 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmp, ok := tui.CompareVersions(tc.current, tc.latest)
			if ok != tc.wantOK || cmp != tc.wantCmp {
				t.Fatalf("CompareVersions(%q, %q) = (%d, %v), want (%d, %v)", tc.current, tc.latest, cmp, ok, tc.wantCmp, tc.wantOK)
			}
		})
	}
}

func TestAboutPopupFlow(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	st, loc := setupTestStore(t, model.NewPrompt("a01", "Sample Task", "Body", "user", now))

	var calls atomic.Int32
	var openedURL string
	releaseTag := "v1.1.0"
	var releaseErr error

	m := tui.NewModel(st, loc).
		WithVersion("v1.1.0").
		WithReleaseFetcher(func(_ context.Context) (string, error) {
			calls.Add(1)
			return releaseTag, releaseErr
		}).
		WithURLOpener(func(u string) error {
			openedURL = u
			return nil
		})
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 30})

	// Press 'a' -> opens About popup and triggers async release check.
	next, cmd := m.Update(keyRune('a'))
	m = next.(tui.Model)
	if !m.InAbout() {
		t.Fatalf("expected InAbout() == true after pressing 'a'")
	}
	if cmd == nil {
		t.Fatalf("expected async release fetch Cmd when opening About")
	}
	loadingView := stripANSI(m.View())
	for _, want := range []string{"About", "v1.1.0", "checking…", "https://gcg.me/promptbook"} {
		if !strings.Contains(loadingView, want) {
			t.Fatalf("expected loading about view to contain %q, got:\n%s", want, loadingView)
		}
	}

	// Deliver async LatestReleaseMsg -> up to date.
	m = updateModel(t, m, cmd())
	upToDateView := stripANSI(m.View())
	if !strings.Contains(upToDateView, "✓ up to date") {
		t.Fatalf("expected '✓ up to date' in about popup, got:\n%s", upToDateView)
	}

	// Press 'o' -> opens https://gcg.me/promptbook and shows toast.
	m = updateModel(t, m, keyRune('o'))
	if openedURL != "https://gcg.me/promptbook" {
		t.Fatalf("expected URL opener called with https://gcg.me/promptbook, got %q", openedURL)
	}
	if !strings.Contains(stripANSI(m.View()), "✓ Opened website") {
		t.Fatalf("expected '✓ Opened website' toast in footer, got:\n%s", stripANSI(m.View()))
	}

	// Close with 'esc' and reopen with 'a' -> uses cached release (no second fetch).
	m = updateModel(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.InAbout() {
		t.Fatalf("expected Esc to close About popup")
	}
	next, cmd2 := m.Update(keyRune('a'))
	m = next.(tui.Model)
	if cmd2 != nil {
		t.Fatalf("expected cached release on reopen without triggering another fetch")
	}
	if calls.Load() != 1 {
		t.Fatalf("expected fetcher called once, got %d", calls.Load())
	}

	// Press 'r' -> forces re-fetch; newer version shows update available.
	releaseTag = "v1.2.0"
	next, cmd3 := m.Update(keyRune('r'))
	m = next.(tui.Model)
	if cmd3 == nil {
		t.Fatalf("expected 'r' in About to force release refresh")
	}
	m = updateModel(t, m, cmd3())
	updateView := stripANSI(m.View())
	if !strings.Contains(updateView, "v1.2.0") || !strings.Contains(updateView, "↑ update available") {
		t.Fatalf("expected 'v1.2.0' and '↑ update available', got:\n%s", updateView)
	}

	// Press 'r' with error -> shows unavailable gracefully.
	releaseErr = errors.New("offline")
	next, cmd4 := m.Update(keyRune('r'))
	m = next.(tui.Model)
	m = updateModel(t, m, cmd4())
	if !strings.Contains(stripANSI(m.View()), "unavailable") {
		t.Fatalf("expected 'unavailable' on fetch error, got:\n%s", stripANSI(m.View()))
	}

	// Resize to minimum supported terminal (40x10) -> renders without overflow.
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 40, Height: 10})
	minView := m.View()
	lines := strings.Split(minView, "\n")
	if len(lines) > 10 {
		t.Fatalf("expected at most 10 lines at 40x10, got %d", len(lines))
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 40 {
			t.Fatalf("line %d exceeds width 40 (%d cols): %q", i, w, stripANSI(line))
		}
	}

	// Close with 'a' and check '?' help mentions About.
	m = updateModel(t, m, keyRune('a'))
	if m.InAbout() {
		t.Fatalf("expected 'a' to close About popup")
	}
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updateModel(t, m, keyRune('?'))
	if !strings.Contains(stripANSI(m.View()), "about (version, latest release, website)") {
		t.Fatalf("expected help view to document 'a' about keybinding")
	}
}
