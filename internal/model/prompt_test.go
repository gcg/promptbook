package model

import (
	"testing"
	"time"
)

func TestNewPromptAndAppendHistory(t *testing.T) {
	t0 := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	p := NewPrompt("p1", "Fix auth", "Check token expiry", "human", t0)

	if p.ID != "p1" || p.Title != "Fix auth" || p.Body != "Check token expiry" {
		t.Fatalf("unexpected basic fields: %+v", p)
	}
	if p.Priority != PriorityNormal {
		t.Fatalf("got priority %q, want %q", p.Priority, PriorityNormal)
	}
	if p.Status != StatusOpen {
		t.Fatalf("got status %q, want %q", p.Status, StatusOpen)
	}
	if !p.CreatedAt.Equal(t0) || !p.UpdatedAt.Equal(t0) {
		t.Fatalf("unexpected timestamps: created=%v updated=%v", p.CreatedAt, p.UpdatedAt)
	}
	if len(p.History) != 1 || p.History[0].Actor != "human" || p.History[0].Action != "created" {
		t.Fatalf("unexpected initial history: %+v", p.History)
	}

	t1 := t0.Add(5 * time.Minute)
	p.AppendHistory("claude", "updated", "added notes", t1)
	if !p.UpdatedAt.Equal(t1) {
		t.Fatalf("UpdatedAt = %v, want %v", p.UpdatedAt, t1)
	}
	if len(p.History) != 2 {
		t.Fatalf("len(History) = %d, want 2", len(p.History))
	}
	got := p.History[1]
	if !got.At.Equal(t1) || got.Actor != "claude" || got.Action != "updated" || got.Detail != "added notes" {
		t.Fatalf("unexpected appended history entry: %+v", got)
	}
}

func TestMatchesAgent(t *testing.T) {
	tests := []struct {
		name        string
		promptAgent string
		filterAgent string
		want        bool
	}{
		{name: "exact match", promptAgent: "claude", filterAgent: "claude", want: true},
		{name: "case insensitive match", promptAgent: "Claude", filterAgent: "claude", want: true},
		{name: "whitespace normalized", promptAgent: "  CLAUDE ", filterAgent: " claude ", want: true},
		{name: "unassigned matches filter", promptAgent: "", filterAgent: "claude", want: true},
		{name: "whitespace-only unassigned matches filter", promptAgent: "   ", filterAgent: "claude", want: true},
		{name: "different agent excluded", promptAgent: "agy", filterAgent: "claude", want: false},
		{name: "empty filter matches any agent", promptAgent: "agy", filterAgent: "", want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Prompt{Agent: tc.promptAgent}
			if got := p.MatchesAgent(tc.filterAgent); got != tc.want {
				t.Fatalf("Prompt{Agent:%q}.MatchesAgent(%q) = %v, want %v", tc.promptAgent, tc.filterAgent, got, tc.want)
			}
		})
	}
}

func TestSortPromptsDefault(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	ptr := func(tm time.Time) *time.Time { return &tm }

	prompts := []Prompt{
		{
			ID:        "done-older",
			Status:    StatusDone,
			Priority:  PriorityHigh,
			CreatedAt: now.Add(-10 * time.Hour),
			UpdatedAt: now.Add(-2 * time.Hour),
		},
		{
			ID:        "done-newer",
			Status:    StatusDone,
			Priority:  PriorityLow,
			CreatedAt: now.Add(-12 * time.Hour),
			UpdatedAt: now.Add(-1 * time.Hour),
		},
		{
			ID:        "open-low",
			Status:    StatusOpen,
			Priority:  PriorityLow,
			CreatedAt: now.Add(-1 * time.Hour),
			UpdatedAt: now.Add(-1 * time.Hour),
		},
		{
			ID:        "open-normal-older",
			Status:    StatusOpen,
			Priority:  PriorityNormal,
			CreatedAt: now.Add(-4 * time.Hour),
			UpdatedAt: now.Add(-4 * time.Hour),
		},
		{
			ID:        "open-normal-newer",
			Status:    StatusOpen,
			Priority:  PriorityNormal,
			CreatedAt: now.Add(-2 * time.Hour),
			UpdatedAt: now.Add(-2 * time.Hour),
		},
		{
			ID:        "open-high",
			Status:    StatusOpen,
			Priority:  PriorityHigh,
			CreatedAt: now.Add(-5 * time.Hour),
			UpdatedAt: now.Add(-5 * time.Hour),
		},
		{
			ID:        "upcoming-later",
			Status:    StatusOpen,
			Priority:  PriorityHigh,
			Due:       ptr(now.Add(5 * time.Hour)),
			CreatedAt: now.Add(-6 * time.Hour),
			UpdatedAt: now.Add(-6 * time.Hour),
		},
		{
			ID:        "upcoming-sooner",
			Status:    StatusOpen,
			Priority:  PriorityLow,
			Due:       ptr(now.Add(1 * time.Hour)),
			CreatedAt: now.Add(-6 * time.Hour),
			UpdatedAt: now.Add(-6 * time.Hour),
		},
		{
			ID:        "overdue-later",
			Status:    StatusOpen,
			Priority:  PriorityLow,
			Due:       ptr(now.Add(-1 * time.Hour)),
			CreatedAt: now.Add(-6 * time.Hour),
			UpdatedAt: now.Add(-6 * time.Hour),
		},
		{
			ID:        "overdue-earlier",
			Status:    StatusOpen,
			Priority:  PriorityNormal,
			Due:       ptr(now.Add(-3 * time.Hour)),
			CreatedAt: now.Add(-6 * time.Hour),
			UpdatedAt: now.Add(-6 * time.Hour),
		},
	}

	SortPrompts(prompts, SortDefault, now)

	want := []string{
		"overdue-earlier",
		"overdue-later",
		"upcoming-sooner",
		"upcoming-later",
		"open-high",
		"open-normal-newer",
		"open-normal-older",
		"open-low",
		"done-newer",
		"done-older",
	}

	if len(prompts) != len(want) {
		t.Fatalf("len = %d, want %d", len(prompts), len(want))
	}
	for i, w := range want {
		if prompts[i].ID != w {
			got := make([]string, len(prompts))
			for j, p := range prompts {
				got[j] = p.ID
			}
			t.Fatalf("position %d: got %q, want %q\nfull order: %v", i, prompts[i].ID, w, got)
		}
	}
}

func TestSortPromptsOtherModes(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	base := []Prompt{
		{ID: "a", Status: StatusOpen, Priority: PriorityLow, CreatedAt: now.Add(-1 * time.Hour), UpdatedAt: now.Add(-3 * time.Hour)},
		{ID: "b", Status: StatusOpen, Priority: PriorityHigh, CreatedAt: now.Add(-3 * time.Hour), UpdatedAt: now.Add(-1 * time.Hour)},
		{ID: "c", Status: StatusOpen, Priority: PriorityNormal, CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour)},
	}

	t.Run("priority", func(t *testing.T) {
		ps := append([]Prompt(nil), base...)
		SortPrompts(ps, SortPriority, now)
		want := []string{"b", "c", "a"}
		for i, w := range want {
			if ps[i].ID != w {
				t.Fatalf("SortPriority[%d] = %q, want %q", i, ps[i].ID, w)
			}
		}
	})

	t.Run("created", func(t *testing.T) {
		ps := append([]Prompt(nil), base...)
		SortPrompts(ps, SortCreated, now)
		want := []string{"a", "c", "b"}
		for i, w := range want {
			if ps[i].ID != w {
				t.Fatalf("SortCreated[%d] = %q, want %q", i, ps[i].ID, w)
			}
		}
	})

	t.Run("updated", func(t *testing.T) {
		ps := append([]Prompt(nil), base...)
		SortPrompts(ps, SortUpdated, now)
		want := []string{"b", "c", "a"}
		for i, w := range want {
			if ps[i].ID != w {
				t.Fatalf("SortUpdated[%d] = %q, want %q", i, ps[i].ID, w)
			}
		}
	})
}

func TestSortPromptsTreatsPendingAndActiveAsUnfinished(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	done := NewPlan("d1", "Done plan", "", "", "claude", now)
	done.Status = StatusDone
	pending := NewPlan("p1", "Pending plan", "", "", "claude", now)
	active := NewPlan("a1", "Active plan", "", "", "claude", now)
	active.Status = StatusActive
	items := []Prompt{done, pending, active}
	SortPrompts(items, SortDefault, now)
	if items[len(items)-1].ID != "d1" {
		t.Fatalf("expected done plan last, got order: %s, %s, %s", items[0].ID, items[1].ID, items[2].ID)
	}
}

func TestDispatchModeHelpers(t *testing.T) {
	cases := []struct {
		in      string
		want    DispatchMode
		wantErr bool
	}{
		{in: "", want: DispatchNew},
		{in: "new", want: DispatchNew},
		{in: " NEW ", want: DispatchNew},
		{in: "reuse", want: DispatchReuse},
		{in: "Reuse", want: DispatchReuse},
		{in: "invalid", wantErr: true},
	}
	for _, tc := range cases {
		got, err := ParseDispatchMode(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseDispatchMode(%q) expected error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("ParseDispatchMode(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	if (Prompt{}).EffectiveDispatchMode() != DispatchNew {
		t.Fatalf("empty DispatchMode should default to new")
	}
	if (Prompt{DispatchMode: DispatchReuse}).EffectiveDispatchMode() != DispatchReuse {
		t.Fatalf("DispatchReuse should stay reuse")
	}
}

func TestIsDueForAutoFireAndClearDispatched(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	past := now.Add(-1 * time.Minute)
	future := now.Add(1 * time.Hour)
	dispatched := now.Add(-30 * time.Second)

	cases := []struct {
		name string
		p    Prompt
		want bool
	}{
		{name: "due and auto_fire enabled", p: Prompt{Status: StatusOpen, AutoFire: true, Due: &past}, want: true},
		{name: "due exactly now", p: Prompt{Status: StatusOpen, AutoFire: true, Due: &now}, want: true},
		{name: "auto_fire disabled", p: Prompt{Status: StatusOpen, AutoFire: false, Due: &past}, want: false},
		{name: "no due date", p: Prompt{Status: StatusOpen, AutoFire: true}, want: false},
		{name: "future due date", p: Prompt{Status: StatusOpen, AutoFire: true, Due: &future}, want: false},
		{name: "already dispatched", p: Prompt{Status: StatusOpen, AutoFire: true, Due: &past, DispatchedAt: &dispatched}, want: false},
		{name: "already done", p: Prompt{Status: StatusDone, AutoFire: true, Due: &past}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.p.IsDueForAutoFire(now); got != tc.want {
				t.Fatalf("IsDueForAutoFire() = %v, want %v", got, tc.want)
			}
		})
	}

	p := Prompt{Status: StatusOpen, AutoFire: true, Due: &past, DispatchedAt: &dispatched}
	p.ClearDispatched()
	if p.DispatchedAt != nil || !p.IsDueForAutoFire(now) {
		t.Fatalf("ClearDispatched() did not reset DispatchedAt: %+v", p)
	}
}
