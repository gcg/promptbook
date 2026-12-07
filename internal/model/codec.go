package model

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type frontmatter struct {
	ID           string         `yaml:"id"`
	Kind         Kind           `yaml:"kind,omitempty"`
	Title        string         `yaml:"title"`
	Priority     Priority       `yaml:"priority"`
	Agent        *string        `yaml:"agent"`
	Due          *time.Time     `yaml:"due"`
	AutoFire     bool           `yaml:"auto_fire,omitempty"`
	DispatchMode DispatchMode   `yaml:"dispatch_mode,omitempty"`
	DispatchedAt *time.Time     `yaml:"dispatched_at,omitempty"`
	Issue        string         `yaml:"issue,omitempty"`
	Status       Status         `yaml:"status"`
	CreatedAt    time.Time      `yaml:"created_at"`
	UpdatedAt    time.Time      `yaml:"updated_at"`
	History      []HistoryEntry `yaml:"history,omitempty"`
}

func MarshalPrompt(p Prompt) ([]byte, error) {
	fm := frontmatter{
		ID: p.ID, Title: p.Title, Priority: p.Priority, Due: p.Due,
		AutoFire: p.AutoFire, DispatchedAt: p.DispatchedAt,
		Issue: strings.TrimSpace(p.Issue), Status: p.Status,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, History: p.History,
	}
	if p.Kind != "" && p.Kind != KindPrompt {
		fm.Kind = p.Kind
	}
	if dm := normalizeDispatchMode(p.DispatchMode); dm != "" && dm != DispatchNew {
		fm.DispatchMode = dm
	}
	if p.Agent != "" {
		a := p.Agent
		fm.Agent = &a
	}

	yamlBytes, err := yaml.Marshal(fm)
	if err != nil {
		return nil, fmt.Errorf("marshal frontmatter: %w", err)
	}

	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(yamlBytes)
	if len(yamlBytes) > 0 && yamlBytes[len(yamlBytes)-1] != '\n' {
		buf.WriteByte('\n')
	}
	buf.WriteString("---\n")
	if p.Body != "" {
		buf.WriteByte('\n')
		buf.WriteString(p.Body)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

func UnmarshalPrompt(data []byte) (Prompt, error) {
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return Prompt{}, errors.New("prompt missing opening frontmatter delimiter")
	}

	fmRaw, body, ok := splitFrontmatter(s[4:])
	if !ok {
		return Prompt{}, errors.New("prompt missing closing frontmatter delimiter")
	}

	var fm frontmatter
	if err := yaml.Unmarshal([]byte(fmRaw), &fm); err != nil {
		return Prompt{}, fmt.Errorf("unmarshal frontmatter: %w", err)
	}

	p := Prompt{
		ID: fm.ID, Kind: cmpKind(fm.Kind), Title: fm.Title,
		Body:     strings.TrimSuffix(strings.TrimPrefix(body, "\n"), "\n"),
		Priority: cmpPriority(fm.Priority), Due: fm.Due,
		AutoFire:     fm.AutoFire,
		DispatchMode: normalizeDispatchMode(fm.DispatchMode),
		DispatchedAt: fm.DispatchedAt,
		Issue:        strings.TrimSpace(fm.Issue),
		Status:       cmpStatus(fm.Status), CreatedAt: fm.CreatedAt, UpdatedAt: fm.UpdatedAt, History: fm.History,
	}
	if fm.Agent != nil {
		p.Agent = *fm.Agent
	}
	return p, nil
}

func splitFrontmatter(rest string) (fmRaw, body string, ok bool) {
	for pos := 0; pos <= len(rest); {
		nl := strings.IndexByte(rest[pos:], '\n')
		line, nextPos := rest[pos:], len(rest)
		if nl != -1 {
			line, nextPos = rest[pos:pos+nl], pos+nl+1
		}
		if line == "---" {
			return rest[:pos], rest[nextPos:], true
		}
		if nl == -1 {
			break
		}
		pos = nextPos
	}
	return "", "", false
}

func cmpPriority(p Priority) Priority {
	if p == "" {
		return PriorityNormal
	}
	return p
}

func cmpKind(k Kind) Kind {
	if k == "" {
		return KindPrompt
	}
	return k
}

func cmpStatus(s Status) Status {
	if s == "" {
		return StatusOpen
	}
	return s
}

func normalizeDispatchMode(m DispatchMode) DispatchMode {
	switch strings.ToLower(strings.TrimSpace(string(m))) {
	case string(DispatchReuse):
		return DispatchReuse
	case string(DispatchNew):
		return DispatchNew
	default:
		return ""
	}
}
