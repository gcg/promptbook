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

func (s *Store) List() ([]model.Prompt, []error) {
	entries, err := os.ReadDir(s.PromptsDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []error{fmt.Errorf("read prompts dir: %w", err)}
	}

	var prompts []model.Prompt
	var warns []error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		p, err := readPromptFile(filepath.Join(s.PromptsDir(), entry.Name()))
		if err != nil {
			warns = append(warns, fmt.Errorf("%s: %w", entry.Name(), err))
			continue
		}
		prompts = append(prompts, p)
	}
	return prompts, warns
}

func (s *Store) Get(id string) (model.Prompt, error) {
	_, p, err := s.findByID(id)
	return p, err
}

func (s *Store) Save(p *model.Prompt) error {
	if err := os.MkdirAll(s.PromptsDir(), 0o755); err != nil {
		return fmt.Errorf("create prompts dir: %w", err)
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
		filename := fmt.Sprintf("%s-%s-%s.md", ts.Format("20060102"), p.ID, slugify(p.Title))
		targetPath = filepath.Join(s.PromptsDir(), filename)
	}

	data, err := model.MarshalPrompt(*p)
	if err != nil {
		return err
	}
	return writeAtomic(targetPath, data)
}

func (s *Store) generateUniqueID(n int) (string, error) {
	entries, _ := os.ReadDir(s.PromptsDir())
	for range 8 {
		id, err := generateID(n)
		if err != nil {
			return "", err
		}
		needle := "-" + id + "-"
		collision := false
		for _, entry := range entries {
			if !entry.IsDir() && strings.Contains(strings.ToLower(entry.Name()), needle) {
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
	entries, err := os.ReadDir(s.PromptsDir())
	if errors.Is(err, os.ErrNotExist) {
		return "", model.Prompt{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if err != nil {
		return "", model.Prompt{}, fmt.Errorf("read prompts dir: %w", err)
	}
	needle := "-" + strings.ToLower(id) + "-"
	var fallback []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		path := filepath.Join(s.PromptsDir(), entry.Name())
		if strings.Contains(strings.ToLower(entry.Name()), needle) {
			if p, err := readPromptFile(path); err == nil && strings.EqualFold(p.ID, id) {
				return path, p, nil
			}
			continue
		}
		fallback = append(fallback, path)
	}
	for _, path := range fallback {
		if p, err := readPromptFile(path); err == nil && strings.EqualFold(p.ID, id) {
			return path, p, nil
		}
	}
	return "", model.Prompt{}, fmt.Errorf("%w: %s", ErrNotFound, id)
}

func readPromptFile(path string) (model.Prompt, error) {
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
