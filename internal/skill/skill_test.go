package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillInstallClaudeAndAgy(t *testing.T) {
	home := t.TempDir()

	cases := []struct {
		target   string
		wantRel  string
	}{
		{"claude", filepath.Join(".claude", "skills", "promptbook", "SKILL.md")},
		{"agy", filepath.Join(".gemini", "config", "skills", "promptbook", "SKILL.md")},
		{"antigravity", filepath.Join(".gemini", "config", "skills", "promptbook", "SKILL.md")},
		{"gemini", filepath.Join(".gemini", "skills", "promptbook", "SKILL.md")},
		{"codex", filepath.Join(".codex", "skills", "promptbook", "SKILL.md")},
		{"cursor", filepath.Join(".cursor", "skills", "promptbook", "SKILL.md")},
		{"opencode", filepath.Join(".config", "opencode", "skills", "promptbook", "SKILL.md")},
	}

	for _, tc := range cases {
		t.Run(tc.target, func(t *testing.T) {
			dest, err := Install(tc.target, home)
			if err != nil {
				t.Fatalf("Install(%q) failed: %v", tc.target, err)
			}
			wantPath := filepath.Join(home, tc.wantRel)
			if dest != wantPath {
				t.Fatalf("got path %q, want %q", dest, wantPath)
			}
			data, err := os.ReadFile(dest)
			if err != nil {
				t.Fatalf("read installed skill: %v", err)
			}
			content := string(data)
			for _, want := range []string{
				"promptbook --agent=",
				"promptbook show",
				"promptbook done",
				"promptbook add",
			} {
				if !strings.Contains(content, want) {
					t.Fatalf("installed SKILL.md missing %q", want)
				}
			}
			if content != Content() {
				t.Fatalf("installed content does not match Content()")
			}
		})
	}
}

func TestSkillInstallUnknownTarget(t *testing.T) {
	if _, err := Install("unknown-agent", t.TempDir()); err == nil {
		t.Fatalf("expected error for unknown target")
	}
}

func TestSkillContentIncludesPlanningWorkflow(t *testing.T) {
	content := Content()
	for _, want := range []string{
		"promptbook plan config",
		"promptbook plan add",
		"promptbook plan start",
		"promptbook plan update",
		"agent-plan",
		"never write or edit `.md` files directly",
		".promptbook/specs/",
		"prompt file warning(s)",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("embedded SKILL.md missing %q", want)
		}
	}
}
