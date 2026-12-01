package store

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/gcg/promptbook/internal/model"
)

func TestStoreCRUDAndAtomicWrite(t *testing.T) {
	workspace := t.TempDir()
	rootGitignore := filepath.Join(workspace, ".gitignore")
	if err := os.WriteFile(rootGitignore, []byte("bin/\n"), 0o644); err != nil {
		t.Fatalf("write root .gitignore: %v", err)
	}

	storeDir := filepath.Join(workspace, ".promptbook")
	s, err := Init(storeDir, true)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	// Verify .promptbook/.gitignore has "*\n" and root .gitignore is untouched.
	giBytes, err := os.ReadFile(filepath.Join(storeDir, ".gitignore"))
	if err != nil {
		t.Fatalf("read .promptbook/.gitignore: %v", err)
	}
	if string(giBytes) != "*\n" {
		t.Errorf(".promptbook/.gitignore = %q, want %q", string(giBytes), "*\n")
	}
	rootGI, err := os.ReadFile(rootGitignore)
	if err != nil {
		t.Fatalf("read root .gitignore: %v", err)
	}
	if string(rootGI) != "bin/\n" {
		t.Errorf("root .gitignore modified: got %q, want %q", string(rootGI), "bin/\n")
	}

	// Save a new prompt without ID -> assigns 6-char base36 ID and writes <YYYYMMDD>-<id>-<slug>.md.
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	p := model.NewPrompt("", "Refactor Auth Middleware!", "Switch to JWT.", "user", now)
	if err := s.Save(&p); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if !regexp.MustCompile(`^[0-9a-z]{6}$`).MatchString(p.ID) {
		t.Fatalf("generated ID = %q, want 6-char lowercase base36", p.ID)
	}

	entries, err := os.ReadDir(s.PromptsDir())
	if err != nil {
		t.Fatalf("ReadDir(prompts): %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d, want 1", len(entries))
	}
	wantName := "20261130-" + p.ID + "-refactor-auth-middleware.md"
	if entries[0].Name() != wantName {
		t.Errorf("filename = %q, want %q", entries[0].Name(), wantName)
	}

	// Get and List return the saved prompt.
	got, err := s.Get(p.ID)
	if err != nil {
		t.Fatalf("Get(%q) error = %v", p.ID, err)
	}
	if got.Title != p.Title || got.Body != p.Body {
		t.Errorf("Get() = %+v, want title=%q body=%q", got, p.Title, p.Body)
	}

	// Updating reuses the existing file path rather than creating a duplicate.
	p.Title = "Updated Auth Title"
	if err := s.Save(&p); err != nil {
		t.Fatalf("Save(update) error = %v", err)
	}
	list, warns := s.List()
	if len(warns) != 0 {
		t.Fatalf("List() warnings = %v, want none", warns)
	}
	if len(list) != 1 || list[0].Title != "Updated Auth Title" {
		t.Errorf("List() = %+v, want 1 updated prompt", list)
	}

	// Delete removes the prompt.
	if err := s.Delete(p.ID); err != nil {
		t.Fatalf("Delete(%q) error = %v", p.ID, err)
	}
	if _, err := s.Get(p.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(deleted) err = %v, want ErrNotFound", err)
	}
}

func TestStoreListToleratesMalformedFile(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), ".promptbook")
	s, err := Init(storeDir, false)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	valid := model.NewPrompt("abc123", "Valid prompt", "Body text", "user", now)
	if err := s.Save(&valid); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	corruptPath := filepath.Join(s.PromptsDir(), "20261130-bad999-corrupt.md")
	if err := os.WriteFile(corruptPath, []byte("not valid frontmatter"), 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}

	prompts, warns := s.List()
	if len(prompts) != 1 || prompts[0].ID != "abc123" {
		t.Errorf("List() prompts = %+v, want 1 valid prompt abc123", prompts)
	}
	if len(warns) != 1 {
		t.Errorf("List() len(warns) = %d (%v), want 1", len(warns), warns)
	}
}

func TestSetGitIgnoredToggle(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), ".promptbook")
	s, err := Init(storeDir, true)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if !s.IsGitIgnored() {
		t.Fatalf("IsGitIgnored() = false after Init(..., true), want true")
	}

	if err := s.SetGitIgnored(false); err != nil {
		t.Fatalf("SetGitIgnored(false) error = %v", err)
	}
	if s.IsGitIgnored() {
		t.Fatalf("IsGitIgnored() = true after SetGitIgnored(false), want false")
	}
	// Idempotent second call when file is already absent.
	if err := s.SetGitIgnored(false); err != nil {
		t.Fatalf("second SetGitIgnored(false) error = %v", err)
	}

	if err := s.SetGitIgnored(true); err != nil {
		t.Fatalf("SetGitIgnored(true) error = %v", err)
	}
	if !s.IsGitIgnored() {
		t.Fatalf("IsGitIgnored() = false after SetGitIgnored(true), want true")
	}
}

func TestConfigLoadSaveDefaults(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), ".promptbook")
	s := Open(storeDir)

	cfg, err := s.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig(missing) error = %v", err)
	}
	if cfg.SplitBreakpoint != 110 || cfg.DefaultSort != model.SortDefault {
		t.Errorf("defaults = %+v, want SplitBreakpoint=110 DefaultSort=default", cfg)
	}

	want := Config{SplitBreakpoint: 130, DefaultSort: model.SortPriority}
	if err := s.SaveConfig(want); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	got, err := s.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if got != want {
		t.Errorf("LoadConfig() = %+v, want %+v", got, want)
	}
}

func TestStoreFindByIDFastPathAndHandRenamedFallback(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), ".promptbook")
	s, err := Init(storeDir, false)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	std := model.NewPrompt("fast01", "Standard prompt", "Body", "user", now)
	if err := s.Save(&std); err != nil {
		t.Fatalf("Save(std) error = %v", err)
	}

	// Write a hand-renamed file whose filename does not include its ID.
	renamed := model.NewPrompt("ren999", "Renamed prompt", "Manual file", "user", now)
	raw, err := model.MarshalPrompt(renamed)
	if err != nil {
		t.Fatalf("MarshalPrompt() error = %v", err)
	}
	renamedPath := filepath.Join(s.PromptsDir(), "custom-notes.md")
	if err := os.WriteFile(renamedPath, raw, 0o644); err != nil {
		t.Fatalf("WriteFile(custom-notes.md): %v", err)
	}

	// Fast path (case-insensitive ID match on standard filename).
	gotStd, err := s.Get("FAST01")
	if err != nil || gotStd.Title != "Standard prompt" {
		t.Fatalf("Get(FAST01) = (%+v, %v), want Standard prompt", gotStd, err)
	}
	// Fallback path (hand-renamed file).
	gotRen, err := s.Get("ren999")
	if err != nil || gotRen.Title != "Renamed prompt" {
		t.Fatalf("Get(ren999) = (%+v, %v), want Renamed prompt", gotRen, err)
	}
}
