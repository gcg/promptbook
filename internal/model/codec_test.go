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

func TestCodecPlanRoundTripAndLegacyDefaults(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	plan := NewPlan("x9y8z7", "Add OAuth PKCE", "## Steps\n1. Do thing", "https://github.com/poltio/issues/issues/42", "claude", now)
	raw, err := MarshalPrompt(plan)
	if err != nil {
		t.Fatalf("MarshalPrompt: %v", err)
	}
	if !strings.Contains(string(raw), "kind: plan\n") {
		t.Fatalf("expected 'kind: plan' in frontmatter, got:\n%s", string(raw))
	}
	got, err := UnmarshalPrompt(raw)
	if err != nil {
		t.Fatalf("UnmarshalPrompt: %v", err)
	}
	if got.Kind != KindPlan || !got.IsPlan() || got.Status != StatusPending || got.Issue != "https://github.com/poltio/issues/issues/42" {
		t.Fatalf("unexpected plan round-trip: %+v", got)
	}

	legacy := "---\nid: a1b2c3\ntitle: Old task\npriority: normal\nstatus: open\ncreated_at: 2026-11-30T12:00:00Z\nupdated_at: 2026-11-30T12:00:00Z\n---\n\nBody\n"
	gotLegacy, err := UnmarshalPrompt([]byte(legacy))
	if err != nil {
		t.Fatalf("UnmarshalPrompt legacy: %v", err)
	}
	if gotLegacy.EffectiveKind() != KindPrompt || gotLegacy.IsPlan() || gotLegacy.Issue != "" || !gotLegacy.IsOpen() || gotLegacy.IsDone() {
		t.Fatalf("unexpected legacy defaults: %+v", gotLegacy)
	}
	if gotLegacy.AutoFire || gotLegacy.EffectiveDispatchMode() != DispatchNew || gotLegacy.DispatchedAt != nil {
		t.Fatalf("unexpected legacy dispatch defaults: %+v", gotLegacy)
	}

	// Re-marshaling a legacy prompt without dispatch settings must omit all new keys.
	resaved, err := MarshalPrompt(gotLegacy)
	if err != nil {
		t.Fatalf("MarshalPrompt legacy: %v", err)
	}
	for _, key := range []string{"auto_fire", "dispatch_mode", "dispatched_at"} {
		if strings.Contains(string(resaved), key) {
			t.Fatalf("expected legacy round-trip to omit %q, got:\n%s", key, string(resaved))
		}
	}
}

func TestCodecDispatchFieldsRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	due := now.Add(time.Hour)
	dispatched := now.Add(65 * time.Minute)
	p := NewPrompt("disp01", "Auto prompt", "Body", "human", now)
	p.Agent = "claude"
	p.Due = &due
	p.AutoFire = true
	p.DispatchMode = DispatchReuse
	p.DispatchedAt = &dispatched

	raw, err := MarshalPrompt(p)
	if err != nil {
		t.Fatalf("MarshalPrompt: %v", err)
	}
	for _, want := range []string{"auto_fire: true\n", "dispatch_mode: reuse\n", "dispatched_at:"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("expected %q in frontmatter, got:\n%s", want, string(raw))
		}
	}
	got, err := UnmarshalPrompt(raw)
	if err != nil {
		t.Fatalf("UnmarshalPrompt: %v", err)
	}
	if !got.AutoFire || got.DispatchMode != DispatchReuse || got.DispatchedAt == nil || !got.DispatchedAt.Equal(dispatched) {
		t.Fatalf("unexpected dispatch round-trip: %+v", got)
	}

	// Explicit DispatchNew is omitted on marshal.
	p.DispatchMode = DispatchNew
	rawNew, err := MarshalPrompt(p)
	if err != nil {
		t.Fatalf("MarshalPrompt(new): %v", err)
	}
	if strings.Contains(string(rawNew), "dispatch_mode") {
		t.Fatalf("expected default DispatchNew to be omitted, got:\n%s", string(rawNew))
	}

	// Case/whitespace normalization on unmarshal.
	mixed := "---\nid: m1\ntitle: Mixed\npriority: normal\nstatus: open\ndispatch_mode: \" REUSE \"\ncreated_at: 2026-12-07T09:00:00Z\nupdated_at: 2026-12-07T09:00:00Z\n---\n"
	gotMixed, err := UnmarshalPrompt([]byte(mixed))
	if err != nil || gotMixed.DispatchMode != DispatchReuse {
		t.Fatalf("expected normalized DispatchReuse, got %+v (err=%v)", gotMixed, err)
	}
}
