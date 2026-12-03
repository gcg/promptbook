package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gcg/promptbook/internal/model"
	"gopkg.in/yaml.v3"
)

const DefaultSplitBreakpoint = 110

type Config struct {
	SplitBreakpoint int            `yaml:"split_breakpoint"`
	DefaultSort     model.SortMode `yaml:"default_sort"`
	IssueRepo       string         `yaml:"issue_repo,omitempty"`
}

func DefaultConfig() Config {
	return Config{SplitBreakpoint: DefaultSplitBreakpoint, DefaultSort: model.SortDefault}
}

func (c *Config) applyDefaults() {
	if c.SplitBreakpoint <= 0 {
		c.SplitBreakpoint = DefaultSplitBreakpoint
	}
	if c.DefaultSort == "" {
		c.DefaultSort = model.SortDefault
	}
	c.IssueRepo = strings.TrimSpace(c.IssueRepo)
}

func (s *Store) configPath() string    { return filepath.Join(s.dir, "config.yaml") }
func (s *Store) gitIgnorePath() string { return filepath.Join(s.dir, ".gitignore") }

func (s *Store) LoadConfig() (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(s.configPath())
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	cfg.applyDefaults()
	return cfg, nil
}

func (s *Store) SaveConfig(c Config) error {
	c.applyDefaults()
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}
	return writeAtomic(s.configPath(), data)
}

func (s *Store) IsGitIgnored() bool {
	data, err := os.ReadFile(s.gitIgnorePath())
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "*" {
			return true
		}
	}
	return false
}

func (s *Store) SetGitIgnored(ignore bool) error {
	path := s.gitIgnorePath()
	if !ignore {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove store .gitignore: %w", err)
		}
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}
	return writeAtomic(path, []byte("*\n"))
}
