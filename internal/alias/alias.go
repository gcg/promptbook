package alias

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const marker = "# promptbook-alias"

// Options configures shell alias installation.
type Options struct {
	Name     string
	Shell    string
	HomeDir  string
	Force    bool
	LookPath func(string) (string, error)
}

// Result describes the outcome of Install.
type Result struct {
	RCFile         string `json:"rc_file"`
	Line           string `json:"line"`
	AlreadyPresent bool   `json:"already_present"`
}

// Install adds a shell alias for promptbook to the user's shell RC file.
func Install(opts Options) (Result, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "pb"
	}
	if !isValidAliasName(name) {
		return Result{}, fmt.Errorf("invalid alias name %q (use letters, digits, '-' or '_')", name)
	}

	homeDir := strings.TrimSpace(opts.HomeDir)
	if homeDir == "" {
		var err error
		homeDir, err = os.UserHomeDir()
		if err != nil {
			return Result{}, fmt.Errorf("resolve home directory: %w", err)
		}
	}

	rcFile, err := resolveRCFile(opts.Shell, homeDir)
	if err != nil {
		return Result{}, err
	}

	line := fmt.Sprintf("alias %s='promptbook' %s", name, marker)
	existing, err := readExisting(rcFile)
	if err != nil {
		return Result{}, err
	}

	if hasManagedAlias(existing, line) {
		return Result{RCFile: rcFile, Line: line, AlreadyPresent: true}, nil
	}

	if !opts.Force {
		lookPath := opts.LookPath
		if lookPath == nil {
			lookPath = exec.LookPath
		}
		if binPath, err := lookPath(name); err == nil && binPath != "" {
			return Result{}, fmt.Errorf("alias %q collides with existing command %q on PATH (use --force to override)", name, binPath)
		}
		if hasConflictingAlias(existing, name) {
			return Result{}, fmt.Errorf("alias %q is already defined in %s (use --force to override)", name, rcFile)
		}
	}

	if err := os.MkdirAll(filepath.Dir(rcFile), 0o755); err != nil {
		return Result{}, fmt.Errorf("create shell config directory: %w", err)
	}
	var b strings.Builder
	b.WriteString(existing)
	if len(existing) > 0 && !strings.HasSuffix(existing, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString(line)
	b.WriteByte('\n')
	if err := os.WriteFile(rcFile, []byte(b.String()), 0o644); err != nil {
		return Result{}, fmt.Errorf("write %s: %w", rcFile, err)
	}
	return Result{RCFile: rcFile, Line: line, AlreadyPresent: false}, nil
}

func resolveRCFile(shellFlag, homeDir string) (string, error) {
	sh := strings.TrimSpace(shellFlag)
	if sh == "" {
		sh = strings.TrimSpace(os.Getenv("SHELL"))
	}
	if sh != "" {
		sh = strings.ToLower(filepath.Base(sh))
	}
	switch sh {
	case "zsh", "zshrc":
		return filepath.Join(homeDir, ".zshrc"), nil
	case "bash", "bashrc":
		return filepath.Join(homeDir, ".bashrc"), nil
	case "fish":
		return filepath.Join(homeDir, ".config", "fish", "config.fish"), nil
	case "":
		return "", errors.New("could not detect shell from $SHELL (specify --shell=zsh|bash|fish)")
	default:
		return "", fmt.Errorf("unsupported shell %q (supported: zsh, bash, fish)", sh)
	}
}

func readExisting(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return string(data), nil
}

func hasManagedAlias(content, wantLine string) bool {
	for _, raw := range strings.Split(content, "\n") {
		if strings.TrimSpace(raw) == wantLine {
			return true
		}
	}
	return false
}

func hasConflictingAlias(content, name string) bool {
	for _, raw := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.Contains(trimmed, marker) {
			continue
		}
		rest, ok := strings.CutPrefix(trimmed, "alias")
		if !ok || len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		rest = strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(rest, name+"=") || strings.HasPrefix(rest, name+" ") || strings.HasPrefix(rest, name+"\t") {
			return true
		}
	}
	return false
}

func isValidAliasName(name string) bool {
	for _, r := range name {
		isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		isDigit := r >= '0' && r <= '9'
		if !isLetter && !isDigit && r != '_' && r != '-' {
			return false
		}
	}
	return len(name) > 0
}
