package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinkifyRefs(t *testing.T) {
	link := func(u, txt string) string { return hyperlink(u, txt) }
	tests := []struct {
		name, in, repo, want string
	}{
		{"bare", "see #12 now", "o/r", "see " + link("https://github.com/o/r/issues/12", "#12") + " now"},
		{"bare no repo", "see #12", "", "see #12"},
		{"qualified", "fix a/b#3.", "", "fix " + link("https://github.com/a/b/issues/3", "a/b#3") + "."},
		{"url", "https://github.com/a/b/pull/9", "o/r",
			link("https://github.com/a/b/pull/9", "https://github.com/a/b/pull/9")},
		{"after sgr", "\x1b[0m#5\x1b[0m", "o/r", "\x1b[0m" + link("https://github.com/o/r/issues/5", "#5") + "\x1b[0m"},
		{"heading", "# Title", "o/r", "# Title"},
		{"inside word", "abc#12 x#1", "o/r", "abc#12 x#1"},
		{"entity", "&#123;", "o/r", "&#123;"},
		{"trailing letters", "#12ab", "o/r", "#12ab"},
		{"anchor in url", "https://x.dev/p#12", "o/r", "https://x.dev/p#12"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := linkifyRefs(tt.in, tt.repo); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestResolveDefaultRepo(t *testing.T) {
	tests := []struct {
		name, issueRepo, config, want string
	}{
		{"config wins", "x/y", "", "x/y"},
		{"ssh", "", "[remote \"origin\"]\n\turl = git@github.com:gcg/promptbook.git\n", "gcg/promptbook"},
		{"https", "", "[remote \"origin\"]\n\turl = https://github.com/gcg/promptbook\n", "gcg/promptbook"},
		{"other remote only", "", "[remote \"up\"]\n\turl = git@github.com:a/b.git\n", ""},
		{"non github", "", "[remote \"origin\"]\n\turl = git@gitlab.com:a/b.git\n", ""},
		{"no config", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if tt.config != "" {
				os.MkdirAll(filepath.Join(root, ".git"), 0o755)
				os.WriteFile(filepath.Join(root, ".git", "config"), []byte(tt.config), 0o644)
			}
			if got := resolveDefaultRepo(tt.issueRepo, root); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestLinkifyRefsGlamourOutput(t *testing.T) {
	var v promptViewer
	out := linkifyRefs(v.renderMarkdown("Fixes #12 and **a/b#3**, see `#7`.", 60), "o/r")
	for _, want := range []string{
		hyperlink("https://github.com/o/r/issues/12", "#12"),
		"https://github.com/a/b/issues/3",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
}
