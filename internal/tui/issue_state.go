package tui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type IssueState string

const (
	IssueStateUnknown IssueState = ""
	IssueStateOpen    IssueState = "open"
	IssueStateClosed  IssueState = "closed"
)

type IssueStateFetcher func(ctx context.Context, issueURL string) IssueState

type IssueStateMsg struct {
	URL   string
	State IssueState
}

const issueFetchTimeout = 3 * time.Second

// ParseGitHubIssueURL extracts owner, repo, and issue number from a GitHub issue URL.
func ParseGitHubIssueURL(rawURL string) (owner, repo, num string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", "", "", false
	}
	if !strings.EqualFold(u.Hostname(), "github.com") {
		return "", "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "issues" || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	if _, err := strconv.Atoi(parts[3]); err != nil {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[3], true
}

func defaultIssueStateFetcher() IssueStateFetcher {
	return NewIssueStateFetcher(defaultGHRunner, &http.Client{Timeout: issueFetchTimeout}, "https://api.github.com", os.Getenv("GITHUB_TOKEN"))
}

func defaultGHRunner(ctx context.Context, issueURL string) ([]byte, error) {
	return exec.CommandContext(ctx, "gh", "issue", "view", issueURL, "--json", "state").Output()
}

// NewIssueStateFetcher builds a fetcher that tries gh first and falls back to the GitHub REST API.
func NewIssueStateFetcher(ghRunner func(ctx context.Context, issueURL string) ([]byte, error), client *http.Client, apiBase, token string) IssueStateFetcher {
	return func(ctx context.Context, issueURL string) IssueState {
		owner, repo, num, ok := ParseGitHubIssueURL(issueURL)
		if !ok {
			return IssueStateUnknown
		}
		ctx, cancel := context.WithTimeout(ctx, issueFetchTimeout)
		defer cancel()

		if ghRunner != nil {
			if out, err := ghRunner(ctx, issueURL); err == nil {
				if st := parseIssueStateJSON(out); st != IssueStateUnknown {
					return st
				}
			}
		}
		if client == nil || apiBase == "" {
			return IssueStateUnknown
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiBase, "/")+"/repos/"+owner+"/"+repo+"/issues/"+num, nil)
		if err != nil {
			return IssueStateUnknown
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		if strings.TrimSpace(token) != "" {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
		}
		resp, err := client.Do(req)
		if err != nil {
			return IssueStateUnknown
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return IssueStateUnknown
		}
		var payload struct {
			State string `json:"state"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return IssueStateUnknown
		}
		return normalizeIssueState(payload.State)
	}
}

func parseIssueStateJSON(data []byte) IssueState {
	var payload struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return IssueStateUnknown
	}
	return normalizeIssueState(payload.State)
}

func normalizeIssueState(s string) IssueState {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "open":
		return IssueStateOpen
	case "closed":
		return IssueStateClosed
	default:
		return IssueStateUnknown
	}
}
