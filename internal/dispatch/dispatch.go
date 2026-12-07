package dispatch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
)

type RunFunc func(ctx context.Context, dir, stdin, name string, args ...string) (string, error)
type EnvFunc func(string) string

type Target struct {
	ID, Label, CWD, Command string
}

type Backend interface {
	Name() string
	Available() bool
	FindTarget(ctx context.Context, cwd, agent string) (Target, bool, error)
	Send(ctx context.Context, target Target, message string) error
	Spawn(ctx context.Context, cwd, agent string, cmd []string) error
}

type Request struct {
	Prompt        model.Prompt
	WorkDir       string
	Config        store.Config
	AgentOverride string
	ModeOverride  model.DispatchMode
	DryRun        bool
}

type Result struct {
	Backend  string             `json:"backend"`
	Agent    string             `json:"agent"`
	Mode     model.DispatchMode `json:"mode"`
	Fallback bool               `json:"fallback,omitempty"`
	TargetID string             `json:"target_id,omitempty"`
	Message  string             `json:"message"`
	DryRun   bool               `json:"dry_run,omitempty"`
}

type Dispatcher struct {
	Backends []Backend
}

func NewDefault() *Dispatcher { return New(ExecRun, os.Getenv) }

func New(run RunFunc, env EnvFunc) *Dispatcher {
	if run == nil {
		run = ExecRun
	}
	if env == nil {
		env = os.Getenv
	}
	return &Dispatcher{Backends: []Backend{NewRex(run, env), NewTmux(run, env)}}
}

func ExecRun(ctx context.Context, dir, stdin, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return stdout.String(), fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return stdout.String(), fmt.Errorf("%s: %w", name, err)
	}
	return stdout.String(), nil
}

func BuildMessage(p model.Prompt, agent string) string {
	return fmt.Sprintf(
		"Run `promptbook show %s` to read your assigned prompt %q, complete it, and mark it done with `promptbook done %s --actor=%s --note \"<summary>\"`.",
		p.ID, p.Title, p.ID, agent,
	)
}

func ResolveAgent(p model.Prompt, cfg store.Config, override string) string {
	for _, cand := range []string{override, p.Agent, cfg.DefaultAgent} {
		if a := strings.ToLower(strings.TrimSpace(cand)); a != "" {
			return a
		}
	}
	return ""
}

func ResolveAgentCommand(agent string, cfg store.Config, message string) []string {
	key := strings.ToLower(strings.TrimSpace(agent))
	bin := key
	var extra []string
	if ac, ok := cfg.Agents[key]; ok {
		if ac.Command != "" {
			bin = ac.Command
		}
		extra = append(extra, ac.Args...)
	}
	argv := append([]string{bin}, extra...)
	if key == "agy" {
		return append(argv, "-i", message)
	}
	return append(argv, message)
}

func (d *Dispatcher) Dispatch(ctx context.Context, req Request) (Result, error) {
	agent := ResolveAgent(req.Prompt, req.Config, req.AgentOverride)
	if agent == "" {
		return Result{}, errors.New("no agent assigned (set prompt agent, --agent, or default_agent in config)")
	}
	mode := req.Prompt.EffectiveDispatchMode()
	if strings.TrimSpace(string(req.ModeOverride)) != "" {
		parsed, err := model.ParseDispatchMode(string(req.ModeOverride))
		if err != nil {
			return Result{}, err
		}
		mode = parsed
	}
	msg := BuildMessage(req.Prompt, agent)

	var backend Backend
	for _, b := range d.Backends {
		if b != nil && b.Available() {
			backend = b
			break
		}
	}
	if backend == nil {
		return Result{}, errors.New("no supported terminal multiplexer detected (run inside Rex or tmux)")
	}

	res := Result{Backend: backend.Name(), Agent: agent, Mode: mode, Message: msg, DryRun: req.DryRun}
	if req.DryRun {
		return res, nil
	}

	if mode == model.DispatchReuse {
		target, found, err := backend.FindTarget(ctx, req.WorkDir, agent)
		if err != nil {
			return Result{}, fmt.Errorf("find %s target: %w", backend.Name(), err)
		}
		if found {
			if err := backend.Send(ctx, target, msg); err != nil {
				return Result{}, fmt.Errorf("send via %s: %w", backend.Name(), err)
			}
			res.TargetID = target.ID
			return res, nil
		}
		res.Fallback = true
		res.Mode = model.DispatchNew
	}

	cmd := ResolveAgentCommand(agent, req.Config, msg)
	if err := backend.Spawn(ctx, req.WorkDir, agent, cmd); err != nil {
		return Result{}, fmt.Errorf("spawn via %s: %w", backend.Name(), err)
	}
	return res, nil
}

func cwdMatches(candidate, workDir string) bool {
	if strings.TrimSpace(candidate) == "" || strings.TrimSpace(workDir) == "" {
		return false
	}
	canon := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		c := filepath.Clean(p)
		if r, err := filepath.EvalSymlinks(c); err == nil {
			return r
		}
		return c
	}
	rel, err := filepath.Rel(canon(workDir), canon(candidate))
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

func matchesAgent(cmdOrLabel, agent string) bool {
	want, got := strings.ToLower(strings.TrimSpace(agent)), strings.ToLower(strings.TrimSpace(cmdOrLabel))
	return want != "" && got != "" && (got == want || filepath.Base(got) == want)
}
