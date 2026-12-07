package dispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const rexListBlocksLua = `local out = {}
for _, b in ipairs(rex.session.list_blocks{}.blocks or {}) do
  local ok, p = pcall(rex.block.call, "com.superlogical.terminal", "process", { block_id = b.block_id })
  local fg = ok and p and p.foreground or nil
  table.insert(out, { block_id = b.block_id, label = b.label or "", cwd = fg and fg.cwd or "", argv0 = fg and fg.argv0 or "" })
end
return out`

type rexBlock struct {
	BlockID string `json:"block_id"`
	Label   string `json:"label"`
	CWD     string `json:"cwd"`
	Argv0   string `json:"argv0"`
}

type Rex struct {
	run RunFunc
	env EnvFunc
}

func NewRex(run RunFunc, env EnvFunc) *Rex { return &Rex{run: run, env: env} }
func (r *Rex) Name() string                { return "rex" }
func (r *Rex) Available() bool {
	return strings.TrimSpace(r.env("REX_SESSION")) != "" || strings.TrimSpace(r.env("REX_BLOCK")) != ""
}

func (r *Rex) FindTarget(ctx context.Context, cwd, agent string) (Target, bool, error) {
	out, err := r.run(ctx, "", "", "rex", "do", "-e", rexListBlocksLua, "--json")
	if err != nil {
		return Target{}, false, err
	}
	trimmed := strings.TrimSpace(out)
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return Target{}, false, nil
	}
	var blocks []rexBlock
	if err := json.Unmarshal([]byte(trimmed), &blocks); err != nil {
		return Target{}, false, fmt.Errorf("parse rex blocks: %w", err)
	}
	selfBlock := strings.TrimSpace(r.env("REX_BLOCK"))
	for _, b := range blocks {
		if b.BlockID == "" || b.BlockID == selfBlock || !cwdMatches(b.CWD, cwd) {
			continue
		}
		if matchesAgent(b.Argv0, agent) || matchesAgent(b.Label, agent) {
			return Target{ID: b.BlockID, Label: b.Label, CWD: b.CWD, Command: b.Argv0}, true, nil
		}
	}
	return Target{}, false, nil
}

func (r *Rex) Send(ctx context.Context, target Target, message string) error {
	if _, err := r.run(ctx, "", "", "rex", "send", "-b", target.ID, "--", message); err != nil {
		return err
	}
	_, err := r.run(ctx, "", "", "rex", "send-key", "-b", target.ID, "enter")
	return err
}

func (r *Rex) Spawn(ctx context.Context, cwd, agent string, cmd []string) error {
	args := append([]string{"run", "--label=" + agent, "--split=below", "--"}, cmd...)
	_, err := r.run(ctx, cwd, "", "rex", args...)
	return err
}
