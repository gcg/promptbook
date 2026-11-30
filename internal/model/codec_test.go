package model

import (
	"strings"
	"testing"
	"time"
)

func TestCodecRoundTripWithHorizontalRule(t *testing.T) {
	created := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	updated := time.Date(2026, 11, 30, 10, 30, 0, 0, time.UTC)
	due := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)

	body := "# Prompt Details\n\nFirst section.\n\n---\n\nkey: value\nanother_key: [1, 2, 3]\n---\n\nFinal line."
	orig := Prompt{
		ID:        "20261130-090000-fix-auth",
		Title:     "Fix auth flow",
		Body:      body,
		Priority:  PriorityHigh,
		Agent:     "claude",
		Due:       &due,
		Status:    StatusOpen,
		CreatedAt: created,
		UpdatedAt: updated,
		History: []HistoryEntry{
			{At: created, Actor: "human", Action: "created"},
			{At: updated, Actor: "claude", Action: "edited", Detail: "clarified acceptance criteria"},
		},
	}

	raw, err := MarshalPrompt(orig)
	if err != nil {
		t.Fatalf("MarshalPrompt() error = %v", err)
	}

	got, err := UnmarshalPrompt(raw)
	if err != nil {
		t.Fatalf("UnmarshalPrompt() error = %v", err)
	}

	if got.ID != orig.ID {
		t.Fatalf("ID = %q, want %q", got.ID, orig.ID)
	}
	if got.Title != orig.Title {
		t.Fatalf("Title = %q, want %q", got.Title, orig.Title)
	}
	if got.Body != orig.Body {
		t.Fatalf("Body mismatch:\ngot:  %q\nwant: %q", got.Body, orig.Body)
	}
	if got.Priority != orig.Priority {
		t.Fatalf("Priority = %q, want %q", got.Priority, orig.Priority)
	}
	if got.Agent != orig.Agent {
		t.Fatalf("Agent = %q, want %q", got.Agent, orig.Agent)
	}
	if got.Status != orig.Status {
		t.Fatalf("Status = %q, want %q", got.Status, orig.Status)
	}
	if got.Due == nil || !got.Due.Equal(*orig.Due) {
		t.Fatalf("Due = %v, want %v", got.Due, orig.Due)
	}
	if !got.CreatedAt.Equal(orig.CreatedAt) {
		t.Fatalf("CreatedAt = %v, want %v", got.CreatedAt, orig.CreatedAt)
	}
	if !got.UpdatedAt.Equal(orig.UpdatedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", got.UpdatedAt, orig.UpdatedAt)
	}
	if len(got.History) != len(orig.History) {
		t.Fatalf("len(History) = %d, want %d", len(got.History), len(orig.History))
	}
	for i := range orig.History {
		if !got.History[i].At.Equal(orig.History[i].At) ||
			got.History[i].Actor != orig.History[i].Actor ||
			got.History[i].Action != orig.History[i].Action ||
			got.History[i].Detail != orig.History[i].Detail {
			t.Fatalf("History[%d] = %+v, want %+v", i, got.History[i], orig.History[i])
		}
	}
}

func TestCodecEmptyAgentSerializesAsNull(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	p := NewPrompt("p-null", "Unassigned task", "", "human", now)

	raw, err := MarshalPrompt(p)
	if err != nil {
		t.Fatalf("MarshalPrompt() error = %v", err)
	}
	if !strings.Contains(string(raw), "agent: null\n") {
		t.Fatalf("expected 'agent: null' in frontmatter, got:\n%s", string(raw))
	}

	got, err := UnmarshalPrompt(raw)
	if err != nil {
		t.Fatalf("UnmarshalPrompt() error = %v", err)
	}
	if got.Agent != "" {
		t.Fatalf("Agent = %q, want empty", got.Agent)
	}
	if got.Body != "" {
		t.Fatalf("Body = %q, want empty", got.Body)
	}
}

func TestCodecUnmarshalErrors(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "missing opening delimiter", data: "id: p1\n---\nbody\n"},
		{name: "missing closing delimiter", data: "---\nid: p1\n"},
		{name: "invalid yaml", data: "---\nid: [unclosed\n---\nbody\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := UnmarshalPrompt([]byte(tc.data)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
