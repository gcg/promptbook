package alias

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noPathBinary(string) (string, error) {
	return "", errors.New("not found")
}

func TestAliasCollisionRefusedWithoutForce(t *testing.T) {
	t.Run("PATH collision refused unless Force", func(t *testing.T) {
		home := t.TempDir()
		lookPath := func(name string) (string, error) {
			if name == "pb" {
				return "/usr/local/bin/pb", nil
			}
			return "", errors.New("not found")
		}

		_, err := Install(Options{
			Name:     "pb",
			Shell:    "zsh",
			HomeDir:  home,
			Force:    false,
			LookPath: lookPath,
		})
		if err == nil {
			t.Fatalf("expected collision error when binary exists on PATH")
		}
		if !strings.Contains(err.Error(), "/usr/local/bin/pb") {
			t.Fatalf("expected error to mention colliding binary path, got: %v", err)
		}

		res, err := Install(Options{
			Name:     "pb",
			Shell:    "zsh",
			HomeDir:  home,
			Force:    true,
			LookPath: lookPath,
		})
		if err != nil {
			t.Fatalf("expected Force=true to succeed, got: %v", err)
		}
		if res.AlreadyPresent {
			t.Fatalf("expected AlreadyPresent=false on first forced install")
		}
	})

	t.Run("RC file collision refused unless Force", func(t *testing.T) {
		home := t.TempDir()
		rcFile := filepath.Join(home, ".zshrc")
		if err := os.WriteFile(rcFile, []byte("alias pb='pbcopy'\n"), 0o644); err != nil {
			t.Fatalf("seed .zshrc: %v", err)
		}

		_, err := Install(Options{
			Name:     "pb",
			Shell:    "zsh",
			HomeDir:  home,
			Force:    false,
			LookPath: noPathBinary,
		})
		if err == nil {
			t.Fatalf("expected collision error when RC file already defines alias pb")
		}
		if !strings.Contains(err.Error(), ".zshrc") {
			t.Fatalf("expected error to mention RC file, got: %v", err)
		}

		res, err := Install(Options{
			Name:     "pb",
			Shell:    "zsh",
			HomeDir:  home,
			Force:    true,
			LookPath: noPathBinary,
		})
		if err != nil {
			t.Fatalf("expected Force=true to succeed, got: %v", err)
		}
		if res.AlreadyPresent {
			t.Fatalf("expected AlreadyPresent=false on forced install")
		}
	})
}

func TestAliasAutoDetectShellAndIdempotent(t *testing.T) {
	t.Run("auto-detects zsh from SHELL and is idempotent", func(t *testing.T) {
		t.Setenv("SHELL", "/bin/zsh")
		home := t.TempDir()

		res1, err := Install(Options{
			HomeDir:  home,
			LookPath: noPathBinary,
		})
		if err != nil {
			t.Fatalf("first install failed: %v", err)
		}
		wantRC := filepath.Join(home, ".zshrc")
		wantLine := "alias pb='promptbook' # promptbook-alias"
		if res1.RCFile != wantRC {
			t.Fatalf("RCFile = %q, want %q", res1.RCFile, wantRC)
		}
		if res1.Line != wantLine {
			t.Fatalf("Line = %q, want %q", res1.Line, wantLine)
		}
		if res1.AlreadyPresent {
			t.Fatalf("expected AlreadyPresent=false on first install")
		}

		// Second run must be idempotent without duplicating the line.
		res2, err := Install(Options{
			HomeDir:  home,
			LookPath: noPathBinary,
		})
		if err != nil {
			t.Fatalf("second install failed: %v", err)
		}
		if !res2.AlreadyPresent {
			t.Fatalf("expected AlreadyPresent=true on second install")
		}

		data, err := os.ReadFile(wantRC)
		if err != nil {
			t.Fatalf("read %s: %v", wantRC, err)
		}
		if count := strings.Count(string(data), wantLine); count != 1 {
			t.Fatalf("expected exactly 1 alias line, got %d:\n%s", count, string(data))
		}
	})

	t.Run("supports bash and fish", func(t *testing.T) {
		cases := []struct {
			shell   string
			wantRel string
		}{
			{"bash", ".bashrc"},
			{"bashrc", ".bashrc"},
			{"zshrc", ".zshrc"},
			{"fish", filepath.Join(".config", "fish", "config.fish")},
		}
		for _, tc := range cases {
			t.Run(tc.shell, func(t *testing.T) {
				home := t.TempDir()
				res, err := Install(Options{
					Shell:    tc.shell,
					HomeDir:  home,
					LookPath: noPathBinary,
				})
				if err != nil {
					t.Fatalf("Install(%q) failed: %v", tc.shell, err)
				}
				wantRC := filepath.Join(home, tc.wantRel)
				if res.RCFile != wantRC {
					t.Fatalf("RCFile = %q, want %q", res.RCFile, wantRC)
				}
				data, err := os.ReadFile(wantRC)
				if err != nil {
					t.Fatalf("read %s: %v", wantRC, err)
				}
				if !strings.Contains(string(data), "alias pb='promptbook' # promptbook-alias") {
					t.Fatalf("expected alias line in %s, got:\n%s", wantRC, string(data))
				}
			})
		}
	})
}
