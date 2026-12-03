package tui

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// refPattern matches GitHub issue/PR references in (possibly ANSI-styled) text:
// full github.com issue/pull URLs, owner/repo#N, and bare #N. The first group
// is the preceding boundary (start, non-word char, or the tail of an SGR escape).
var refPattern = regexp.MustCompile(
	`(^|[^\w/#&\-.]|\x1b\[[0-9;]*m)` +
		`(https://github\.com/([\w.-]+/[\w.-]+)/(?:issues|pull)/(\d+)|(?:([\w.-]+/[\w.-]+))?#(\d+))\b`)

// linkifyRefs wraps GitHub issue/PR references in OSC 8 hyperlinks. Bare #N
// references resolve against repo ("owner/name"); they stay plain if repo is empty.
func linkifyRefs(s, repo string) string {
	if !strings.Contains(s, "#") && !strings.Contains(s, "github.com/") {
		return s
	}
	return refPattern.ReplaceAllStringFunc(s, func(m string) string {
		sub := refPattern.FindStringSubmatch(m)
		prefix, text := sub[1], sub[2]
		var target string
		switch {
		case sub[3] != "":
			target = text
		case sub[5] != "":
			target = "https://github.com/" + sub[5] + "/issues/" + sub[6]
		case repo != "":
			target = "https://github.com/" + repo + "/issues/" + sub[6]
		default:
			return m
		}
		return prefix + hyperlink(target, text)
	})
}

func hyperlink(target, text string) string {
	return ansi.SetHyperlink(target) + text + ansi.ResetHyperlink()
}

var remoteURLPattern = regexp.MustCompile(`github\.com[:/]([\w.-]+)/([\w.-]+?)(?:\.git)?/?$`)

// resolveDefaultRepo returns "owner/name" from issueRepo if set, otherwise from
// the origin remote in gitRoot/.git/config (read directly; git is never invoked).
func resolveDefaultRepo(issueRepo, gitRoot string) string {
	if r := strings.TrimSpace(issueRepo); r != "" {
		return r
	}
	if gitRoot == "" {
		return ""
	}
	f, err := os.Open(filepath.Join(gitRoot, ".git", "config"))
	if err != nil {
		return ""
	}
	defer f.Close()
	inOrigin := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inOrigin = line == `[remote "origin"]`
			continue
		}
		if !inOrigin {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != "url" {
			continue
		}
		if m := remoteURLPattern.FindStringSubmatch(strings.TrimSpace(v)); m != nil {
			return m[1] + "/" + m[2]
		}
		return ""
	}
	return ""
}
