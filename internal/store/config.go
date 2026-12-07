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

type AgentConfig struct {
	Command string   `yaml:"command,omitempty"`
	Args    []string `yaml:"args,omitempty"`
}

type Config struct {
	SplitBreakpoint int                    `yaml:"split_breakpoint"`
	DefaultSort     model.SortMode         `yaml:"default_sort"`
	IssueRepo       string                 `yaml:"issue_repo,omitempty"`
	DefaultAgent    string                 `yaml:"default_agent,omitempty"`
	Agents          map[string]AgentConfig `yaml:"agents,omitempty"`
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
	c.DefaultAgent = strings.ToLower(strings.TrimSpace(c.DefaultAgent))
	if len(c.Agents) > 0 {
		norm := make(map[string]AgentConfig, len(c.Agents))
		for k, v := range c.Agents {
			nk := strings.ToLower(strings.TrimSpace(k))
			if nk == "" {
				continue
			}
			v.Command = strings.TrimSpace(v.Command)
			norm[nk] = v
		}
		if len(norm) == 0 {
			c.Agents = nil
		} else {
			c.Agents = norm
		}
	}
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
