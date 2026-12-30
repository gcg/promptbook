package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gcg/promptbook/skills"
)

var targetPaths = map[string][]string{
	"claude":   {".claude", "skills", "promptbook", "SKILL.md"},
	"agy":      {".gemini", "config", "skills", "promptbook", "SKILL.md"},
	"gemini":   {".gemini", "skills", "promptbook", "SKILL.md"},
	"codex":    {".codex", "skills", "promptbook", "SKILL.md"},
	"cursor":   {".cursor", "skills", "promptbook", "SKILL.md"},
	"opencode": {".config", "opencode", "skills", "promptbook", "SKILL.md"},
}

var targetAliases = map[string]string{
	"antigravity": "agy",
}

// Content returns the embedded promptbook SKILL.md content.
func Content() string {
	return skills.PromptbookSkillMD
}

// Targets returns the sorted list of supported install targets.
func Targets() []string {
	out := make([]string, 0, len(targetPaths))
	for k := range targetPaths {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Install writes the embedded SKILL.md to the target agent's skills directory
// under homeDir (defaults to os.UserHomeDir when empty) and returns the file path.
func Install(target, homeDir string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(target))
	if canonical, ok := targetAliases[key]; ok {
		key = canonical
	}
	relParts, ok := targetPaths[key]
	if !ok {
		return "", fmt.Errorf("unknown skill target %q (supported: %s)", target, strings.Join(Targets(), ", "))
	}
	if strings.TrimSpace(homeDir) == "" {
		var err error
		homeDir, err = os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
	}

	dest := filepath.Join(append([]string{homeDir}, relParts...)...)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("create skill directory: %w", err)
	}
	if err := os.WriteFile(dest, []byte(Content()), 0o644); err != nil {
		return "", fmt.Errorf("write skill file: %w", err)
	}
	return dest, nil
}
