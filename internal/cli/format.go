package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gcg/promptbook/internal/model"
)

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func formatPromptList(w io.Writer, prompts []model.Prompt, asJSON bool) error {
	if asJSON {
		if prompts == nil {
			prompts = []model.Prompt{}
		}
		return writeJSON(w, prompts)
	}
	for i, p := range prompts {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		if err := writePromptMarkdown(w, p); err != nil {
			return err
		}
	}
	return nil
}

func formatPromptDetail(w io.Writer, p model.Prompt, asJSON bool) error {
	if asJSON {
		return writeJSON(w, p)
	}
	return writePromptMarkdown(w, p)
}

func formatHistory(w io.Writer, p model.Prompt, asJSON bool) error {
	if asJSON {
		history := p.History
		if history == nil {
			history = []model.HistoryEntry{}
		}
		return writeJSON(w, history)
	}
	if _, err := fmt.Fprintf(w, "# History for [%s] %s\n", p.ID, p.Title); err != nil {
		return err
	}
	for _, h := range p.History {
		line := fmt.Sprintf("- %s | %s | %s", h.At.Format(time.RFC3339), h.Actor, h.Action)
		if h.Detail != "" {
			line += " (" + h.Detail + ")"
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

func writePromptMarkdown(w io.Writer, p model.Prompt) error {
	agent := p.Agent
	if agent == "" {
		agent = "unassigned"
	}
	meta := make([]string, 0, 6)
	if p.IsPlan() {
		meta = append(meta, "kind: plan")
	}
	meta = append(meta, "status: "+string(p.Status), "priority: "+string(p.Priority), "agent: "+agent)
	if p.Issue != "" {
		meta = append(meta, "issue: "+p.Issue)
	}
	if p.Due != nil {
		dueStr := "due: " + p.Due.Format(time.RFC3339)
		if p.IsOpen() && p.Due.Before(time.Now()) {
			dueStr += " (OVERDUE)"
		}
		meta = append(meta, dueStr)
	}
	if _, err := fmt.Fprintf(w, "## [%s] %s\n- %s\n", p.ID, p.Title, strings.Join(meta, " | ")); err != nil {
		return err
	}
	if strings.TrimSpace(p.Body) != "" {
		_, err := fmt.Fprintf(w, "\n%s\n", p.Body)
		return err
	}
	return nil
}
