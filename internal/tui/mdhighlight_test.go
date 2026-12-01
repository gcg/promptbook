package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func TestHighlightMarkdownTextareaPreservesTextAndCursor(t *testing.T) {
	orig := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(orig) })

	rendered := strings.Join([]string{
		"┃ ## Release **no\x1b[7mt\x1b[0mes**",
		"┃ - [x] run `go test` and check foo_bar_baz",
		"┃ > *italic* and [docs](https://example.com)",
		"┃ ```",
		"┃ func main() {}",
		"┃ ```",
	}, "\n")
	raw := "## Release **notes**\n- [x] run `go test` and check foo_bar_baz\n> *italic* and [docs](https://example.com)\n```\nfunc main() {}\n```"

	got := highlightMarkdownTextarea(rendered, raw)

	// Zero characters added or removed: stripped text must match exactly.
	if ansiRe.ReplaceAllString(got, "") != ansiRe.ReplaceAllString(rendered, "") {
		t.Fatalf("highlighted text altered plain content:\ngot:  %q\nwant: %q",
			ansiRe.ReplaceAllString(got, ""), ansiRe.ReplaceAllString(rendered, ""))
	}

	// Cursor reverse-video escape sequence must survive intact.
	if !strings.Contains(got, "\x1b[7mt\x1b[0m") {
		t.Fatalf("expected cursor sequence \\x1b[7mt\\x1b[0m to be preserved, got:\n%q", got)
	}

	// ANSI styling must actually be applied to markdown tokens.
	if got == rendered {
		t.Fatalf("expected markdown ANSI styling to be applied, got unchanged output")
	}
}

func TestHighlightMarkdownTextareaSkipsEmptyPlaceholder(t *testing.T) {
	placeholder := "┃ \x1b[7mM\x1b[0markdown body..."
	if got := highlightMarkdownTextarea(placeholder, ""); got != placeholder {
		t.Fatalf("expected empty value to preserve placeholder unchanged, got %q", got)
	}
}

func TestClassifyMarkdownLineSnakeCaseNotItalic(t *testing.T) {
	inFence := false
	kinds := classifyMarkdownLine([]rune("check foo_bar_baz now"), &inFence)
	for i, k := range kinds {
		if k != mdPlain {
			t.Fatalf("expected snake_case to stay mdPlain, got kind %d at rune %d", k, i)
		}
	}
}

func TestClassifyMarkdownLineConstructs(t *testing.T) {
	inFence := false

	h := classifyMarkdownLine([]rune("# Title"), &inFence)
	if h[0] != mdSyntax || h[1] != mdSyntax || h[2] != mdHeading {
		t.Fatalf("unexpected heading kinds: %v", h)
	}

	b := classifyMarkdownLine([]rune("a **hi** b"), &inFence)
	if b[2] != mdSyntax || b[4] != mdBold || b[6] != mdSyntax {
		t.Fatalf("unexpected bold kinds: %v", b)
	}

	c := classifyMarkdownLine([]rune("run `cmd`"), &inFence)
	if c[4] != mdSyntax || c[5] != mdCode || c[8] != mdSyntax {
		t.Fatalf("unexpected inline code kinds: %v", c)
	}

	// Fence toggles inFence state and highlights interior as mdCode.
	f1 := classifyMarkdownLine([]rune("```go"), &inFence)
	if !inFence || f1[0] != mdSyntax {
		t.Fatalf("expected fence open (inFence=%v, kinds=%v)", inFence, f1)
	}
	fBody := classifyMarkdownLine([]rune("x := 1"), &inFence)
	if fBody[0] != mdCode {
		t.Fatalf("expected fenced body to be mdCode, got %v", fBody)
	}
	f2 := classifyMarkdownLine([]rune("```"), &inFence)
	if inFence || f2[0] != mdSyntax {
		t.Fatalf("expected fence close (inFence=%v, kinds=%v)", inFence, f2)
	}
}

func TestHighlightMarkdownTextareaScrolledInsideFence(t *testing.T) {
	orig := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(orig) })

	raw := strings.Join([]string{
		"# Intro",
		"```go",
		"x := 1",
		"y := 2",
		"```",
		"# After",
	}, "\n")
	// Simulate viewport scrolled past the opening fence ("```go").
	rendered := strings.Join([]string{
		"┃ x := 1",
		"┃ y := 2",
		"┃ ```",
		"┃ # After",
	}, "\n")

	got := highlightMarkdownTextarea(rendered, raw)
	gotLines := strings.Split(got, "\n")
	if len(gotLines) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(gotLines))
	}
	wantCode := "┃ " + styleMDCode.Render("x := 1")
	if gotLines[0] != wantCode {
		t.Fatalf("scrolled fenced line should be styled as mdCode:\ngot:  %q\nwant: %q", gotLines[0], wantCode)
	}
	wantHeading := "┃ " + styleMDSyntax.Render("# ") + styleMDHeading.Render("After")
	if gotLines[3] != wantHeading {
		t.Fatalf("line after closing fence should be styled as heading, not code:\ngot:  %q\nwant: %q", gotLines[3], wantHeading)
	}
}
