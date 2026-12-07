package model

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityNormal Priority = "normal"
	PriorityHigh   Priority = "high"
)

type Kind string

const (
	KindPrompt Kind = "prompt"
	KindPlan   Kind = "plan"
)

type Status string

const (
	StatusOpen    Status = "open"
	StatusPending Status = "pending"
	StatusActive  Status = "active"
	StatusDone    Status = "done"
)

type SortMode string

const (
	SortDefault  SortMode = "default"
	SortPriority SortMode = "priority"
	SortCreated  SortMode = "created"
	SortUpdated  SortMode = "updated"
)

type DispatchMode string

const (
	DispatchNew   DispatchMode = "new"
	DispatchReuse DispatchMode = "reuse"
)

type HistoryEntry struct {
	At     time.Time `yaml:"at" json:"at"`
	Actor  string    `yaml:"actor" json:"actor"`
	Action string    `yaml:"action" json:"action"`
	Detail string    `yaml:"detail,omitempty" json:"detail,omitempty"`
}

type Prompt struct {
	ID        string         `json:"id"`
	Kind      Kind           `json:"kind,omitempty"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	Priority  Priority       `json:"priority"`
	Agent     string         `json:"agent"`
	Due          *time.Time     `json:"due"`
	AutoFire     bool           `json:"auto_fire,omitempty"`
	DispatchMode DispatchMode   `json:"dispatch_mode,omitempty"`
	DispatchedAt *time.Time     `json:"dispatched_at,omitempty"`
	Issue        string         `json:"issue,omitempty"`
	Status    Status         `json:"status"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	History   []HistoryEntry `json:"history"`
}

func NewPrompt(id, title, body, actor string, now time.Time) Prompt {
	p := Prompt{
		ID:        id,
		Kind:      KindPrompt,
		Title:     title,
		Body:      body,
		Priority:  PriorityNormal,
		Status:    StatusOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}
	p.AppendHistory(actor, "created", "", now)
	return p
}

func NewPlan(id, title, body, issue, actor string, now time.Time) Prompt {
	p := Prompt{
		ID:        id,
		Kind:      KindPlan,
		Title:     title,
		Body:      body,
		Priority:  PriorityNormal,
		Issue:     strings.TrimSpace(issue),
		Status:    StatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	p.AppendHistory(actor, "created", "", now)
	return p
}

func (p Prompt) EffectiveKind() Kind {
	if p.Kind == "" {
		return KindPrompt
	}
	return p.Kind
}

func (p Prompt) IsPlan() bool { return p.EffectiveKind() == KindPlan }
func (p Prompt) IsDone() bool { return p.Status == StatusDone }
func (p Prompt) IsOpen() bool { return !p.IsDone() }

func ParseDispatchMode(raw string) (DispatchMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(DispatchNew):
		return DispatchNew, nil
	case string(DispatchReuse):
		return DispatchReuse, nil
	default:
		return "", &InvalidDispatchModeError{Value: raw}
	}
}

type InvalidDispatchModeError struct {
	Value string
}

func (e *InvalidDispatchModeError) Error() string {
	return "invalid dispatch mode " + e.Value + " (want new or reuse)"
}

func (p Prompt) EffectiveDispatchMode() DispatchMode {
	if strings.EqualFold(strings.TrimSpace(string(p.DispatchMode)), string(DispatchReuse)) {
		return DispatchReuse
	}
	return DispatchNew
}

func (p Prompt) IsDueForAutoFire(now time.Time) bool {
	return p.IsOpen() && p.AutoFire && p.Due != nil && !p.Due.After(now) && p.DispatchedAt == nil
}

func (p *Prompt) ClearDispatched() {
	p.DispatchedAt = nil
}

func (p *Prompt) AppendHistory(actor, action, detail string, now time.Time) {
	p.History = append(p.History, HistoryEntry{
		At:     now,
		Actor:  actor,
		Action: action,
		Detail: detail,
	})
	p.UpdatedAt = now
}

func (p Prompt) MatchesAgent(agent string) bool {
	want := strings.ToLower(strings.TrimSpace(agent))
	if want == "" {
		return true
	}
	assigned := strings.ToLower(strings.TrimSpace(p.Agent))
	return assigned == "" || assigned == want
}

func SortPrompts(prompts []Prompt, mode SortMode, now time.Time) {
	slices.SortStableFunc(prompts, func(a, b Prompt) int {
		switch mode {
		case SortPriority:
			return compareByPriority(a, b)
		case SortCreated:
			return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.ID, b.ID))
		case SortUpdated:
			return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.ID, b.ID))
		default:
			return compareDefault(a, b, now)
		}
	})
}

func compareDefault(a, b Prompt, now time.Time) int {
	ba, bb := defaultBucket(a, now), defaultBucket(b, now)
	if ba != bb {
		return cmp.Compare(ba, bb)
	}
	switch ba {
	case 0, 1:
		return cmp.Or(a.Due.Compare(*b.Due), cmp.Compare(priorityRank(a.Priority), priorityRank(b.Priority)), b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.ID, b.ID))
	case 2:
		return cmp.Or(cmp.Compare(priorityRank(a.Priority), priorityRank(b.Priority)), b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.ID, b.ID))
	default:
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.ID, b.ID))
	}
}

func compareByPriority(a, b Prompt) int {
	da, db := a.IsDone(), b.IsDone()
	if da != db {
		if !da {
			return -1
		}
		return 1
	}
	if da {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.ID, b.ID))
	}
	return cmp.Or(cmp.Compare(priorityRank(a.Priority), priorityRank(b.Priority)), b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.ID, b.ID))
}

func defaultBucket(p Prompt, now time.Time) int {
	switch {
	case p.IsDone():
		return 3
	case p.Due == nil:
		return 2
	case p.Due.Before(now):
		return 0
	default:
		return 1
	}
}

func priorityRank(p Priority) int {
	switch p {
	case PriorityHigh:
		return 0
	case PriorityNormal, "":
		return 1
	case PriorityLow:
		return 2
	default:
		return 3
	}
}
