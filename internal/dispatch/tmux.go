package dispatch

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

var tmuxBufSeq atomic.Uint64

// Tmux dispatches prompts using the tmux CLI.
type Tmux struct {
	run RunFunc
	env EnvFunc
}

func NewTmux(run RunFunc, env EnvFunc) *Tmux {
	return &Tmux{run: run, env: env}
}

func (t *Tmux) Name() string { return "tmux" }

func (t *Tmux) Available() bool {
	return strings.TrimSpace(t.env("TMUX")) != ""
}

func (t *Tmux) FindTarget(ctx context.Context, cwd, agent string) (Target, bool, error) {
	out, err := t.run(ctx, "", "", "tmux", "list-panes", "-a", "-F", "#{pane_id}\t#{pane_current_path}\t#{pane_current_command}")
	if err != nil {
		return Target{}, false, err
	}
	selfPane := strings.TrimSpace(t.env("TMUX_PANE"))
	for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		id, paneCWD, paneCmd := parts[0], parts[1], parts[2]
		if id == "" || id == selfPane {
			continue
		}
		if !cwdMatches(paneCWD, cwd) {
			continue
		}
		if matchesAgent(paneCmd, agent) {
			return Target{ID: id, CWD: paneCWD, Command: paneCmd}, true, nil
		}
	}
	return Target{}, false, nil
}

func (t *Tmux) Send(ctx context.Context, target Target, message string) error {
	bufName := fmt.Sprintf("promptbook-%d-%d", os.Getpid(), tmuxBufSeq.Add(1))
	if _, err := t.run(ctx, "", message, "tmux", "load-buffer", "-b", bufName, "-"); err != nil {
		return err
	}
	if _, err := t.run(ctx, "", "", "tmux", "paste-buffer", "-p", "-d", "-b", bufName, "-t", target.ID); err != nil {
		_, _ = t.run(ctx, "", "", "tmux", "delete-buffer", "-b", bufName)
		return err
	}
	_, err := t.run(ctx, "", "", "tmux", "send-keys", "-t", target.ID, "Enter")
	return err
}

func (t *Tmux) Spawn(ctx context.Context, cwd, _ string, cmd []string) error {
	args := []string{"split-window", "-v"}
	if strings.TrimSpace(cwd) != "" {
		args = append(args, "-c", cwd)
	}
	args = append(args, "--")
	args = append(args, cmd...)
	_, err := t.run(ctx, cwd, "", "tmux", args...)
	return err
}
