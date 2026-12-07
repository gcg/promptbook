package dispatch

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
)

type recordedCall struct {
	dir   string
	stdin string
	name  string
	args  []string
}

func mapEnv(kv map[string]string) EnvFunc {
	return func(k string) string { return kv[k] }
}

func TestBuildMessageAndResolveCommand(t *testing.T) {
	p := model.Prompt{ID: "abc123", Title: "Fix login"}
	msg := BuildMessage(p, "claude")
	for _, want := range []string{"promptbook show abc123", `"Fix login"`, "promptbook done abc123 --actor=claude"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("BuildMessage missing %q in %q", want, msg)
		}
	}

	cfg := store.Config{
		DefaultAgent: "agy",
		Agents: map[string]store.AgentConfig{
			"claude": {Command: "claude-custom", Args: []string{"--model", "sonnet"}},
		},
	}
	if got := ResolveAgent(p, cfg, ""); got != "agy" {
		t.Fatalf("ResolveAgent default = %q, want agy", got)
	}
	if got := ResolveAgent(p, cfg, "Claude"); got != "claude" {
		t.Fatalf("ResolveAgent override = %q, want claude", got)
	}

	if got := ResolveAgentCommand("agy", cfg, "hello"); !reflect.DeepEqual(got, []string{"agy", "-i", "hello"}) {
		t.Fatalf("agy cmd = %v", got)
	}
	if got := ResolveAgentCommand("claude", cfg, "hello"); !reflect.DeepEqual(got, []string{"claude-custom", "--model", "sonnet", "hello"}) {
		t.Fatalf("claude cmd = %v", got)
	}
}

func TestRexDispatchReuseAndFallback(t *testing.T) {
	blocksJSON := `[
		{"block_id":"self-1","label":"pb","cwd":"/work/repo","argv0":"promptbook"},
		{"block_id":"other-repo","label":"claude","cwd":"/work/repo2","argv0":"/opt/homebrew/bin/claude"},
		{"block_id":"live-claude","label":"","cwd":"/work/repo/sub","argv0":"/opt/homebrew/bin/claude"}
	]`

	var calls []recordedCall
	run := func(_ context.Context, dir, stdin, name string, args ...string) (string, error) {
		calls = append(calls, recordedCall{dir: dir, stdin: stdin, name: name, args: args})
		if name == "rex" && len(args) > 0 && args[0] == "do" {
			return blocksJSON, nil
		}
		return "", nil
	}
	d := New(run, mapEnv(map[string]string{"REX_SESSION": "s1", "REX_BLOCK": "self-1"}))

	// Reuse hits live-claude in /work/repo/sub (skips self-1 and /work/repo2).
	res, err := d.Dispatch(context.Background(), Request{
		Prompt:  model.Prompt{ID: "p1", Title: "Check CI", Agent: "claude", DispatchMode: model.DispatchReuse},
		WorkDir: "/work/repo",
	})
	if err != nil {
		t.Fatalf("Dispatch(reuse) error = %v", err)
	}
	if res.Backend != "rex" || res.Mode != model.DispatchReuse || res.Fallback || res.TargetID != "live-claude" {
		t.Fatalf("unexpected reuse result: %+v", res)
	}
	if len(calls) != 3 {
		t.Fatalf("expected 3 rex calls (do, send, send-key), got %d: %+v", len(calls), calls)
	}
	if calls[1].args[0] != "send" || calls[1].args[2] != "live-claude" || calls[1].args[3] != "--" {
		t.Fatalf("unexpected send call: %+v", calls[1])
	}
	if !reflect.DeepEqual(calls[2].args, []string{"send-key", "-b", "live-claude", "enter"}) {
		t.Fatalf("unexpected send-key call: %+v", calls[2])
	}

	// Reuse for agy (not running) falls back to spawning a new visible Rex block.
	calls = nil
	res, err = d.Dispatch(context.Background(), Request{
		Prompt:  model.Prompt{ID: "p2", Title: "Refactor", Agent: "agy", DispatchMode: model.DispatchReuse},
		WorkDir: "/work/repo",
	})
	if err != nil {
		t.Fatalf("Dispatch(fallback) error = %v", err)
	}
	if res.Backend != "rex" || res.Mode != model.DispatchNew || !res.Fallback {
		t.Fatalf("unexpected fallback result: %+v", res)
	}
	if len(calls) != 2 || calls[1].args[0] != "run" || calls[1].dir != "/work/repo" {
		t.Fatalf("expected rex do + rex run, got %+v", calls)
	}
}

func TestTmuxDispatchReuseAndSpawn(t *testing.T) {
	panes := "%0\t/work/repo\tpromptbook\n%1\t/work/repo\tclaude\n"
	var calls []recordedCall
	run := func(_ context.Context, dir, stdin, name string, args ...string) (string, error) {
		calls = append(calls, recordedCall{dir: dir, stdin: stdin, name: name, args: args})
		if name == "tmux" && len(args) > 0 && args[0] == "list-panes" {
			return panes, nil
		}
		return "", nil
	}
	d := New(run, mapEnv(map[string]string{"TMUX": "/tmp/tmux-1/default,123,0", "TMUX_PANE": "%0"}))

	res, err := d.Dispatch(context.Background(), Request{
		Prompt:  model.Prompt{ID: "t1", Title: "Run tests", Agent: "claude", DispatchMode: model.DispatchReuse},
		WorkDir: "/work/repo",
	})
	if err != nil {
		t.Fatalf("tmux Dispatch(reuse) error = %v", err)
	}
	if res.Backend != "tmux" || res.TargetID != "%1" || res.Mode != model.DispatchReuse {
		t.Fatalf("unexpected tmux reuse result: %+v", res)
	}
	if len(calls) != 4 || calls[1].args[0] != "load-buffer" || calls[1].stdin == "" || calls[2].args[0] != "paste-buffer" || calls[3].args[0] != "send-keys" {
		t.Fatalf("unexpected tmux send calls: %+v", calls)
	}

	// Explicit new mode with empty WorkDir omits -c flag.
	calls = nil
	res, err = d.Dispatch(context.Background(), Request{
		Prompt: model.Prompt{ID: "t2", Title: "Audit", Agent: "agy"},
	})
	if err != nil {
		t.Fatalf("tmux Dispatch(new) error = %v", err)
	}
	if res.Mode != model.DispatchNew || res.Fallback || len(calls) != 1 || calls[0].args[0] != "split-window" || strings.Contains(strings.Join(calls[0].args, " "), "-c") {
		t.Fatalf("unexpected tmux spawn: res=%+v calls=%+v", res, calls)
	}
}

func TestDispatchEdgeCases(t *testing.T) {
	if !cwdMatches("/work/repo/..foo", "/work/repo") || cwdMatches("/work/repo2", "/work/repo") {
		t.Fatalf("cwdMatches edge case failed")
	}

	// Empty Lua table "{}" from Rex should be treated as no targets (not JSON error).
	d := New(func(_ context.Context, _, _, name string, args ...string) (string, error) {
		if name == "rex" && len(args) > 0 && args[0] == "do" {
			return "{}", nil
		}
		return "", nil
	}, mapEnv(map[string]string{"REX_SESSION": "s1"}))
	res, err := d.Dispatch(context.Background(), Request{
		Prompt:       model.Prompt{ID: "e1", Title: "Empty", Agent: "claude"},
		WorkDir:      "/work/repo",
		ModeOverride: " REUSE ",
	})
	if err != nil || !res.Fallback || res.Mode != model.DispatchNew {
		t.Fatalf("expected empty Rex {} to fall back to new, got res=%+v err=%v", res, err)
	}
	if _, err := d.Dispatch(context.Background(), Request{
		Prompt:       model.Prompt{ID: "e2", Agent: "claude"},
		ModeOverride: "bogus",
	}); err == nil {
		t.Fatalf("expected error for invalid ModeOverride")
	}
}

func TestDispatchErrorsAndDryRun(t *testing.T) {
	called := false
	run := func(_ context.Context, _, _, _ string, _ ...string) (string, error) {
		called = true
		return "", nil
	}

	// No agent assigned.
	d := New(run, mapEnv(map[string]string{"REX_SESSION": "s1"}))
	if _, err := d.Dispatch(context.Background(), Request{Prompt: model.Prompt{ID: "x1"}}); err == nil {
		t.Fatalf("expected error when no agent is assigned")
	}

	// No multiplexer available.
	dNone := New(run, mapEnv(nil))
	if _, err := dNone.Dispatch(context.Background(), Request{Prompt: model.Prompt{ID: "x2", Agent: "claude"}}); err == nil {
		t.Fatalf("expected error when no multiplexer is detected")
	}

	// DryRun succeeds without invoking runner.
	res, err := d.Dispatch(context.Background(), Request{
		Prompt: model.Prompt{ID: "x3", Title: "Dry", Agent: "claude"},
		DryRun: true,
	})
	if err != nil || !res.DryRun || called {
		t.Fatalf("unexpected DryRun: res=%+v err=%v called=%v", res, err, called)
	}
}
