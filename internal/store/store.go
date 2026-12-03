package store

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gcg/promptbook/internal/model"
)

var ErrNotFound = errors.New("prompt not found")

const base36Chars = "0123456789abcdefghijklmnopqrstuvwxyz"

type Store struct {
	dir string
}

func Open(storeDir string) *Store {
	return &Store{dir: filepath.Clean(storeDir)}
}

func Init(storeDir string, gitIgnore bool) (*Store, error) {
	s := Open(storeDir)
	if err := os.MkdirAll(s.PromptsDir(), 0o755); err != nil {
		return nil, fmt.Errorf("create prompts dir: %w", err)
	}
	if err := s.SetGitIgnored(gitIgnore); err != nil {
		return nil, err
	}
	if _, err := os.Stat(s.configPath()); errors.Is(err, os.ErrNotExist) {
		if err := s.SaveConfig(DefaultConfig()); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) PromptsDir() string { return filepath.Join(s.dir, "prompts") }
func (s *Store) PlansDir() string   { return filepath.Join(s.dir, "plans") }

func (s *Store) List() ([]model.Prompt, []error) {
	prompts, warns := listDir(s.PromptsDir(), model.KindPrompt)
	plans, planWarns := listDir(s.PlansDir(), model.KindPlan)
	prompts = append(prompts, plans...)
	warns = append(warns, planWarns...)
	return prompts, warns
}

func listDir(dir string, defaultKind model.Kind) ([]model.Prompt, []error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []error{fmt.Errorf("read %s dir: %w", filepath.Base(dir), err)}
	}

	var items []model.Prompt
	var warns []error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		p, err := readPromptFile(filepath.Join(dir, entry.Name()), defaultKind)
		if err != nil {
			warns = append(warns, fmt.Errorf("%s: %w", entry.Name(), err))
			continue
		}
		items = append(items, p)
	}
	return items, warns
}

func (s *Store) Get(id string) (model.Prompt, error) {
	_, p, err := s.findByID(id)
	return p, err
}

func (s *Store) Save(p *model.Prompt) error {
	targetDir := s.PromptsDir()
	if p.IsPlan() {
		targetDir = s.PlansDir()
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return fmt.Errorf("create %s dir: %w", filepath.Base(targetDir), err)
	}
	isNew := p.ID == ""
	if isNew {
		id, err := s.generateUniqueID(6)
		if err != nil {
			return fmt.Errorf("generate prompt id: %w", err)
		}
		p.ID = id
	}

	var targetPath string
	if !isNew {
		var err error
		targetPath, _, err = s.findByID(p.ID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	if targetPath == "" {
		ts := p.CreatedAt
		if ts.IsZero() {
			ts = time.Now()
		}
		dateFmt := "20060102"
		if p.IsPlan() {
			dateFmt = "2006-01-02"
		}
		filename := fmt.Sprintf("%s-%s-%s.md", ts.Format(dateFmt), p.ID, slugify(p.Title))
		targetPath = filepath.Join(targetDir, filename)
	}

	data, err := model.MarshalPrompt(*p)
	if err != nil {
		return err
	}
	return writeAtomic(targetPath, data)
}

func (s *Store) generateUniqueID(n int) (string, error) {
	var names []string
	for _, dir := range []string{s.PromptsDir(), s.PlansDir()} {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if !entry.IsDir() {
				names = append(names, strings.ToLower(entry.Name()))
			}
		}
	}
	for range 8 {
		id, err := generateID(n)
		if err != nil {
			return "", err
		}
		needle := "-" + id + "-"
		collision := false
		for _, name := range names {
			if strings.Contains(name, needle) {
				collision = true
				break
			}
		}
		if !collision {
			return id, nil
		}
	}
	return generateID(n)
}

func (s *Store) Delete(id string) error {
	path, _, err := s.findByID(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("delete prompt %s: %w", id, err)
	}
	return nil
}

func (s *Store) findByID(id string) (string, model.Prompt, error) {
	type dirSpec struct {
		path string
		kind model.Kind
	}
	dirs := []dirSpec{
		{path: s.PromptsDir(), kind: model.KindPrompt},
		{path: s.PlansDir(), kind: model.KindPlan},
	}
	needle := "-" + strings.ToLower(id) + "-"
	type fallbackEntry struct {
		path string
		kind model.Kind
	}
	var fallback []fallbackEntry
	for _, d := range dirs {
		entries, err := os.ReadDir(d.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", model.Prompt{}, fmt.Errorf("read %s dir: %w", filepath.Base(d.path), err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			path := filepath.Join(d.path, entry.Name())
			if strings.Contains(strings.ToLower(entry.Name()), needle) {
				if p, err := readPromptFile(path, d.kind); err == nil && strings.EqualFold(p.ID, id) {
					return path, p, nil
				}
				continue
			}
			fallback = append(fallback, fallbackEntry{path: path, kind: d.kind})
		}
	}
	for _, f := range fallback {
		if p, err := readPromptFile(f.path, f.kind); err == nil && strings.EqualFold(p.ID, id) {
			return f.path, p, nil
		}
	}
	return "", model.Prompt{}, fmt.Errorf("%w: %s", ErrNotFound, id)
}

func readPromptFile(path string, defaultKind model.Kind) (model.Prompt, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Prompt{}, err
	}
	p, err := model.UnmarshalPrompt(data)
	if err != nil {
		return model.Prompt{}, err
	}
	if p.ID == "" {
		return model.Prompt{}, errors.New("missing prompt id")
	}
	if defaultKind == model.KindPlan {
		p.Kind = model.KindPlan
	}
	return p, nil
}

func generateID(n int) (string, error) {
	max := big.NewInt(int64(len(base36Chars)))
	buf := make([]byte, n)
	for i := range buf {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = base36Chars[v.Int64()]
	}
	return string(buf), nil
}

func slugify(title string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 48 {
			break
		}
	}
	if slug := strings.Trim(b.String(), "-"); slug != "" {
		return slug
	}
	return "prompt"
}

func writeAtomic(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanup = false
	return nil
}
