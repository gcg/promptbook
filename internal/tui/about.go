package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

const (
	aboutWebsiteURL     = "https://gcg.me/promptbook"
	defaultReleaseRepo  = "gcg/promptbook"
	releaseFetchTimeout = 3 * time.Second
)

// LatestReleaseFetcher retrieves the latest GitHub release tag (e.g. "v1.2.0").
type LatestReleaseFetcher func(ctx context.Context) (string, error)

// LatestReleaseMsg delivers the async result of a GitHub releases check.
type LatestReleaseMsg struct {
	Tag string
	Err error
}

func defaultLatestReleaseFetcher() LatestReleaseFetcher {
	return NewLatestReleaseFetcher(
		&http.Client{Timeout: releaseFetchTimeout},
		"https://api.github.com",
		defaultReleaseRepo,
		os.Getenv("GITHUB_TOKEN"),
	)
}

// NewLatestReleaseFetcher builds a fetcher that queries the GitHub Releases API for the latest tag.
func NewLatestReleaseFetcher(client *http.Client, apiBase, repo, token string) LatestReleaseFetcher {
	return func(ctx context.Context) (string, error) {
		if client == nil || strings.TrimSpace(apiBase) == "" || strings.TrimSpace(repo) == "" {
			return "", errors.New("release fetcher not configured")
		}
		ctx, cancel := context.WithTimeout(ctx, releaseFetchTimeout)
		defer cancel()

		endpoint := strings.TrimRight(apiBase, "/") + "/repos/" + strings.Trim(repo, "/") + "/releases/latest"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "promptbook")
		if tok := strings.TrimSpace(token); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}

		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("github releases: HTTP %d", resp.StatusCode)
		}
		var payload struct {
			TagName string `json:"tag_name"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return "", err
		}
		tag := strings.TrimSpace(payload.TagName)
		if tag == "" {
			return "", errors.New("empty release tag")
		}
		return tag, nil
	}
}

// CompareVersions compares two semver strings (with optional leading "v").
// Returns (-1, true) if current < latest, (0, true) if equal, (1, true) if current > latest,
// or (0, false) if either string is not a valid semver (such as "dev").
func CompareVersions(current, latest string) (int, bool) {
	cMaj, cMin, cPat, cPre, ok1 := parseSemver(current)
	lMaj, lMin, lPat, lPre, ok2 := parseSemver(latest)
	if !ok1 || !ok2 {
		return 0, false
	}
	if cMaj != lMaj {
		return cmpInt(cMaj, lMaj), true
	}
	if cMin != lMin {
		return cmpInt(cMin, lMin), true
	}
	if cPat != lPat {
		return cmpInt(cPat, lPat), true
	}
	if cPre != lPre {
		// A clean release (no suffix) is newer than a pre-release of the same version,
		// whereas git-describe suffixes like "v1.1.0-3-gabc1234" are ahead of "v1.1.0".
		if cPre == "" {
			return 1, true
		}
		if lPre == "" {
			if isGitDescribeAhead(cPre) {
				return 1, true
			}
			return -1, true
		}
	}
	return 0, true
}

func parseSemver(raw string) (major, minor, patch int, suffix string, ok bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return 0, 0, 0, "", false
	}
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		suffix = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, "", false
	}
	maj, err := strconv.Atoi(parts[0])
	if err != nil || maj < 0 {
		return 0, 0, 0, "", false
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil || min < 0 {
		return 0, 0, 0, "", false
	}
	pat := 0
	if len(parts) == 3 {
		pat, err = strconv.Atoi(parts[2])
		if err != nil || pat < 0 {
			return 0, 0, 0, "", false
		}
	}
	return maj, min, pat, suffix, true
}

func isGitDescribeAhead(suffix string) bool {
	if suffix == "dirty" {
		return true
	}
	parts := strings.Split(suffix, "-")
	if len(parts) >= 2 && strings.HasPrefix(parts[1], "g") {
		if n, err := strconv.Atoi(parts[0]); err == nil && n > 0 {
			return true
		}
	}
	return false
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func renderAboutPopup(version, latest string, loading bool, fetchErr string, width, paneH int) string {
	ver := strings.TrimSpace(version)
	if ver == "" {
		ver = "dev"
	}

	var latestVal string
	switch {
	case loading:
		latestVal = styleMuted.Render("checking…")
	case fetchErr != "":
		latestVal = styleMuted.Render("unavailable")
	case latest != "":
		latestVal = styleRow.Render(latest)
		if cmp, ok := CompareVersions(ver, latest); ok {
			switch {
			case cmp == 0:
				latestVal += "  " + styleSuccess.Render("✓ up to date")
			case cmp < 0:
				latestVal += "  " + styleWarn.Render("↑ update available")
			}
		}
	default:
		latestVal = styleMuted.Render("—")
	}

	labelW := 9
	row := func(label, value string) string {
		return " " + styleMuted.Render(fmt.Sprintf("%-*s", labelW, label)) + " " + value
	}

	lines := []string{
		" " + styleAccent.Render("promptbook"),
		" " + styleMuted.Render("Your shared markdown database & TUI"),
		" " + styleMuted.Render("for agentic plans and tasks"),
		"",
		row("Version", styleRowSelected.Render(ver)),
		row("Latest", latestVal),
		row("Website", styleMDLink.Render(aboutWebsiteURL)),
	}
	if paneH >= 11 {
		lines = append([]string{""}, append(lines, "")...)
	}

	boxW := min(54, max(36, width-4))
	boxH := min(paneH, len(lines)+2)
	box := renderTitledPane(
		styleAccent.Render("About"),
		styleMuted.Render("esc to close"),
		strings.Join(lines, "\n"),
		boxW,
		boxH,
		true,
	)
	return lipgloss.Place(max(1, width), max(1, paneH), lipgloss.Center, lipgloss.Center, box)
}
