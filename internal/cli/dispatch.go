package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gcg/promptbook/internal/dispatch"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
	"github.com/spf13/cobra"
)

type dispatchOutput struct {
	ID     string          `json:"id"`
	Title  string          `json:"title"`
	Result dispatch.Result `json:"result"`
}

func (a *app) newDispatchCmd() *cobra.Command {
	var dueOnly, dryRun bool
	var modeStr, actorFlag string
	cmd := &cobra.Command{
		Use:   "dispatch [<id>]",
		Short: "Dispatch a prompt (or all due auto-fire prompts) to its agent",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if dueOnly && len(args) > 0 {
				return errors.New("cannot combine <id> with --due")
			}
			if !dueOnly && len(args) == 0 {
				return errors.New("provide a prompt <id> or --due")
			}
			var modeOverride model.DispatchMode
			if strings.TrimSpace(modeStr) != "" {
				var err error
				if modeOverride, err = model.ParseDispatchMode(modeStr); err != nil {
					return err
				}
			}
			ctx := c.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			if dueOnly {
				return a.runDispatchDue(ctx, modeOverride, dryRun, actorFlag)
			}
			return a.runDispatchOne(ctx, args[0], modeOverride, dryRun, actorFlag)
		},
	}
	cmd.Flags().BoolVar(&dueOnly, "due", false, "dispatch all open due prompts with auto_fire enabled")
	cmd.Flags().StringVar(&modeStr, "mode", "", "override dispatch mode (new|reuse)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview dispatch without invoking the multiplexer")
	cmd.Flags().StringVar(&actorFlag, "actor", "", "actor recorded in history")
	return cmd
}

func (a *app) runDispatchOne(ctx context.Context, id string, modeOverride model.DispatchMode, dryRun bool, actorFlag string) error {
	loc, err := a.resolveLocation()
	if err != nil {
		return err
	}
	if !loc.Exists {
		return fmt.Errorf("%w: %s", store.ErrNotFound, id)
	}
	s := store.Open(loc.StoreDir)
	p, err := s.Get(id)
	if err != nil {
		return err
	}
	if p.IsDone() {
		return fmt.Errorf("prompt [%s] is already done; reopen it before dispatching", p.ID)
	}
	cfg, err := s.LoadConfig()
	if err != nil {
		cfg = store.DefaultConfig()
	}
	res, err := a.dispatchPrompt(ctx, s, &p, loc.WorkspaceDir, cfg, a.agentFlag, modeOverride, dryRun, a.resolveActor(actorFlag))
	if err != nil {
		return err
	}
	return a.writeDispatchOutputs([]dispatchOutput{{ID: p.ID, Title: p.Title, Result: res}}, false)
}

func (a *app) runDispatchDue(ctx context.Context, modeOverride model.DispatchMode, dryRun bool, actorFlag string) error {
	loc, err := a.resolveLocation()
	if err != nil {
		return err
	}
	if !loc.Exists {
		return a.writeDispatchOutputs(nil, true)
	}
	s := store.Open(loc.StoreDir)
	prompts, warns := s.List()
	for _, w := range warns {
		fmt.Fprintf(a.opts.Stderr, "warning: %v\n", w)
	}
	cfg, err := s.LoadConfig()
	if err != nil {
		cfg = store.DefaultConfig()
	}
	now := a.opts.Now()
	model.SortPrompts(prompts, cfg.DefaultSort, now)

	actor := a.resolveActor(actorFlag)
	var outputs []dispatchOutput
	var errs []error
	for i := range prompts {
		p := prompts[i]
		if !p.IsDueForAutoFire(now) || !p.MatchesAgent(a.agentFlag) {
			continue
		}
		override := ""
		if strings.TrimSpace(p.Agent) == "" {
			override = a.agentFlag
		}
		if dispatch.ResolveAgent(p, cfg, override) == "" {
			fmt.Fprintf(a.opts.Stderr, "warning: skipping [%s] %q: no agent assigned\n", p.ID, p.Title)
			continue
		}
		res, err := a.dispatchPrompt(ctx, s, &p, loc.WorkspaceDir, cfg, override, modeOverride, dryRun, actor)
		if err != nil {
			errs = append(errs, fmt.Errorf("[%s]: %w", p.ID, err))
			continue
		}
		outputs = append(outputs, dispatchOutput{ID: p.ID, Title: p.Title, Result: res})
	}
	if len(outputs) > 0 || a.jsonFlag || len(errs) == 0 {
		if err := a.writeDispatchOutputs(outputs, true); err != nil {
			return err
		}
	}
	return errors.Join(errs...)
}

func (a *app) dispatchPrompt(
	ctx context.Context,
	s *store.Store,
	p *model.Prompt,
	workDir string,
	cfg store.Config,
	agentOverride string,
	modeOverride model.DispatchMode,
	dryRun bool,
	actor string,
) (dispatch.Result, error) {
	now := a.opts.Now()
	prevDispatched := p.DispatchedAt
	if !dryRun {
		p.DispatchedAt = &now
		if err := s.Save(p); err != nil {
			p.DispatchedAt = prevDispatched
			return dispatch.Result{}, err
		}
	}
	res, err := a.opts.Dispatcher.Dispatch(ctx, dispatch.Request{
		Prompt:        *p,
		WorkDir:       workDir,
		Config:        cfg,
		AgentOverride: agentOverride,
		ModeOverride:  modeOverride,
		DryRun:        dryRun,
	})
	if err != nil {
		if !dryRun {
			p.DispatchedAt = prevDispatched
			if rbErr := s.Save(p); rbErr != nil {
				return dispatch.Result{}, fmt.Errorf("%w (rollback failed: %v)", err, rbErr)
			}
		}
		return dispatch.Result{}, err
	}
	if !dryRun {
		detail := fmt.Sprintf("%s via %s (%s)", res.Agent, res.Backend, res.Mode)
		if res.TargetID != "" {
			detail += " target=" + res.TargetID
		} else if res.Fallback {
			detail += " fallback"
		}
		p.AppendHistory(actor, "dispatched", detail, now)
		if err := s.Save(p); err != nil {
			return res, err
		}
	}
	return res, nil
}

func (a *app) writeDispatchOutputs(items []dispatchOutput, listMode bool) error {
	if a.jsonFlag {
		if listMode {
			if items == nil {
				items = []dispatchOutput{}
			}
			return writeJSON(a.opts.Stdout, items)
		}
		return writeJSON(a.opts.Stdout, items[0])
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(a.opts.Stdout, "No due prompts to dispatch.")
		return err
	}
	for _, item := range items {
		prefix := "Dispatched"
		if item.Result.DryRun {
			prefix = "Dry-run dispatch"
		}
		extra := ""
		if item.Result.TargetID != "" {
			extra = " -> " + item.Result.TargetID
		} else if item.Result.Fallback {
			extra = " (fallback to new)"
		}
		if _, err := fmt.Fprintf(a.opts.Stdout, "%s [%s] %q to %s via %s (%s)%s\n",
			prefix, item.ID, item.Title, item.Result.Agent, item.Result.Backend, item.Result.Mode, extra); err != nil {
			return err
		}
	}
	return nil
}
