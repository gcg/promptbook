package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gcg/promptbook/internal/alias"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/skill"
	"github.com/gcg/promptbook/internal/store"
	"github.com/spf13/cobra"
)

type listFilter struct {
	status, priority, kind string
	dueOnly, dueNow        bool
}

func (a *app) newListCmd() *cobra.Command {
	var f listFilter
	cmd := &cobra.Command{
		Use: "list", Short: "List prompts and plans in the current workspace", Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error { return a.runList(f) },
	}
	cmd.Flags().StringVar(&f.status, "status", "open", "filter by status (open|pending|active|done|all)")
	cmd.Flags().StringVar(&f.kind, "kind", "all", "filter by kind (all|prompt|plan)")
	cmd.Flags().StringVar(&f.priority, "priority", "", "filter by priority (high|normal|low)")
	cmd.Flags().BoolVar(&f.dueOnly, "due-only", false, "only items with a due date")
	cmd.Flags().BoolVar(&f.dueNow, "due-now", false, "only items due now or overdue")
	return cmd
}

func (a *app) runList(f listFilter) error {
	statusFilter := strings.ToLower(strings.TrimSpace(f.status))
	if statusFilter == "" {
		statusFilter = "open"
	}
	switch statusFilter {
	case "open", "pending", "active", "done", "all":
	default:
		return fmt.Errorf("invalid status %q (expected open, pending, active, done, or all)", f.status)
	}
	kindFilter := strings.ToLower(strings.TrimSpace(f.kind))
	if kindFilter == "" {
		kindFilter = "all"
	}
	if kindFilter != "all" && kindFilter != "prompt" && kindFilter != "plan" {
		return fmt.Errorf("invalid kind %q (expected all, prompt, or plan)", f.kind)
	}
	var priorityFilter model.Priority
	if strings.TrimSpace(f.priority) != "" {
		var err error
		if priorityFilter, err = parsePriority(f.priority); err != nil {
			return err
		}
	}

	loc, err := a.resolveLocation()
	if err != nil {
		return err
	}
	if !loc.Exists {
		return formatPromptList(a.opts.Stdout, nil, a.jsonFlag)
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

	now := time.Now()
	filtered := make([]model.Prompt, 0, len(prompts))
	for _, p := range prompts {
		pPriority := p.Priority
		if pPriority == "" {
			pPriority = model.PriorityNormal
		}
		statusMatch := statusFilter == "all" ||
			(statusFilter == "open" && p.IsOpen()) ||
			string(p.Status) == statusFilter
		kindMatch := kindFilter == "all" || string(p.EffectiveKind()) == kindFilter
		if !statusMatch || !kindMatch ||
			!p.MatchesAgent(a.agentFlag) ||
			(priorityFilter != "" && pPriority != priorityFilter) ||
			(f.dueOnly && p.Due == nil) ||
			(f.dueNow && (p.Due == nil || p.Due.After(now))) {
			continue
		}
		filtered = append(filtered, p)
	}
	model.SortPrompts(filtered, cfg.DefaultSort, now)
	return formatPromptList(a.opts.Stdout, filtered, a.jsonFlag)
}

func (a *app) newShowCmd() *cobra.Command {
	return &cobra.Command{
		Use: "show <id>", Short: "Show a single prompt", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.openExisting(args[0])
			if err != nil {
				return err
			}
			p, err := s.Get(args[0])
			if err != nil {
				return err
			}
			return formatPromptDetail(a.opts.Stdout, p, a.jsonFlag)
		},
	}
}

func (a *app) newAddCmd() *cobra.Command {
	var title, body, priorityStr, dueStr, actorFlag, dispatchModeStr string
	var gitTrack, autoFire bool
	cmd := &cobra.Command{
		Use: "add", Short: "Add a new prompt", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if title = strings.TrimSpace(title); title == "" {
				return errors.New("--title is required")
			}
			priority, err := parsePriority(priorityStr)
			if err != nil {
				return err
			}
			var dispatchMode model.DispatchMode
			if strings.TrimSpace(dispatchModeStr) != "" {
				if dispatchMode, err = model.ParseDispatchMode(dispatchModeStr); err != nil {
					return err
				}
			}
			now := a.opts.Now()
			var due *time.Time
			if strings.TrimSpace(dueStr) != "" {
				t, err := model.ParseDue(dueStr, now)
				if err != nil {
					return err
				}
				due = &t
			}
			if !c.Flags().Changed("body") {
				if body, err = readBodyFromStdin(a.opts.Stdin); err != nil {
					return err
				}
			}
			loc, err := a.resolveLocation()
			if err != nil {
				return err
			}
			s := store.Open(loc.StoreDir)
			if !loc.Exists {
				if s, err = store.Init(loc.StoreDir, !gitTrack); err != nil {
					return err
				}
			}
			p := model.NewPrompt("", title, body, a.resolveActor(actorFlag), now)
			p.Priority, p.Agent, p.Due = priority, strings.TrimSpace(a.agentFlag), due
			p.AutoFire, p.DispatchMode = autoFire, dispatchMode
			if err := s.Save(&p); err != nil {
				return err
			}
			return formatPromptDetail(a.opts.Stdout, p, a.jsonFlag)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "prompt title (required)")
	cmd.Flags().StringVar(&body, "body", "", "prompt markdown body (reads stdin if omitted)")
	cmd.Flags().StringVar(&priorityStr, "priority", string(model.PriorityNormal), "priority (high|normal|low)")
	cmd.Flags().StringVar(&dueStr, "due", "", "due date (e.g. 'tomorrow 07:00', '+2h', '2026-12-01')")
	cmd.Flags().StringVar(&actorFlag, "actor", "", "actor recorded in history")
	cmd.Flags().BoolVar(&gitTrack, "git-track", false, "track newly initialized .promptbook/ in git")
	cmd.Flags().BoolVar(&autoFire, "auto-fire", false, "automatically dispatch to agent when due")
	cmd.Flags().StringVar(&dispatchModeStr, "dispatch-mode", "", "agent dispatch mode (new|reuse)")
	return cmd
}

func (a *app) newUpdateCmd() *cobra.Command {
	var title, body, priorityStr, dueStr, actorFlag, note, dispatchModeStr string
	var autoFire bool
	cmd := &cobra.Command{
		Use:     "update <id>",
		Aliases: []string{"edit"},
		Short:   "Update an existing prompt in place",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			s, err := a.openExisting(args[0])
			if err != nil {
				return err
			}
			p, err := s.Get(args[0])
			if err != nil {
				return err
			}
			now := a.opts.Now()
			if c.Flags().Changed("title") {
				if title = strings.TrimSpace(title); title == "" {
					return errors.New("--title cannot be empty")
				}
				p.Title = title
			}
			if c.Flags().Changed("body") {
				p.Body = body
			} else if stdinBody, err := readBodyFromStdin(a.opts.Stdin); err != nil {
				return err
			} else if stdinBody != "" {
				p.Body = stdinBody
			}
			if c.Flags().Changed("priority") {
				pr, err := parsePriority(priorityStr)
				if err != nil {
					return err
				}
				p.Priority = pr
			}
			if c.Flags().Changed("due") {
				if strings.TrimSpace(dueStr) == "" {
					p.Due = nil
				} else {
					t, err := model.ParseDue(dueStr, now)
					if err != nil {
						return err
					}
					if t.After(now) && (p.Due == nil || !p.Due.Equal(t)) {
						p.ClearDispatched()
					}
					p.Due = &t
				}
			}
			if c.Flags().Changed("agent") {
				p.Agent = strings.TrimSpace(a.agentFlag)
			}
			if c.Flags().Changed("auto-fire") {
				p.AutoFire = autoFire
			}
			if c.Flags().Changed("dispatch-mode") {
				if strings.TrimSpace(dispatchModeStr) == "" {
					p.DispatchMode = ""
				} else {
					dm, err := model.ParseDispatchMode(dispatchModeStr)
					if err != nil {
						return err
					}
					p.DispatchMode = dm
				}
			}
			p.AppendHistory(a.resolveActor(actorFlag), "updated", note, now)
			if err := s.Save(&p); err != nil {
				return err
			}
			return formatPromptDetail(a.opts.Stdout, p, a.jsonFlag)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "new prompt title")
	cmd.Flags().StringVar(&body, "body", "", "new prompt markdown body (or pipe via stdin)")
	cmd.Flags().StringVar(&priorityStr, "priority", "", "priority (high|normal|low)")
	cmd.Flags().StringVar(&dueStr, "due", "", "due date (empty to clear)")
	cmd.Flags().BoolVar(&autoFire, "auto-fire", false, "automatically dispatch to agent when due")
	cmd.Flags().StringVar(&dispatchModeStr, "dispatch-mode", "", "agent dispatch mode (new|reuse; empty to clear)")
	cmd.Flags().StringVar(&actorFlag, "actor", "", "actor recorded in history")
	cmd.Flags().StringVar(&note, "note", "", "optional detail recorded in history")
	return cmd
}

func (a *app) newStatusCmd(use, short, action string, targetStatus model.Status) *cobra.Command {
	var actorFlag, note string
	cmd := &cobra.Command{
		Use: use, Short: short, Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.openExisting(args[0])
			if err != nil {
				return err
			}
			p, err := s.Get(args[0])
			if err != nil {
				return err
			}
			nextStatus := targetStatus
			if targetStatus == model.StatusOpen && p.IsPlan() {
				nextStatus = model.StatusActive
			}
			p.Status = nextStatus
			if targetStatus == model.StatusOpen {
				p.ClearDispatched()
			}
			p.AppendHistory(a.resolveActor(actorFlag), action, note, a.opts.Now())
			if err := s.Save(&p); err != nil {
				return err
			}
			return formatPromptDetail(a.opts.Stdout, p, a.jsonFlag)
		},
	}
	cmd.Flags().StringVar(&actorFlag, "actor", "", "actor recorded in history")
	cmd.Flags().StringVar(&note, "note", "", "optional detail recorded in history")
	return cmd
}

func (a *app) newDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use: "delete <id>", Short: "Delete a prompt", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.openExisting(args[0])
			if err != nil {
				return err
			}
			if err := s.Delete(args[0]); err != nil {
				return err
			}
			if a.jsonFlag {
				return writeJSON(a.opts.Stdout, map[string]any{"id": args[0], "deleted": true})
			}
			_, err = fmt.Fprintf(a.opts.Stdout, "Deleted prompt [%s]\n", args[0])
			return err
		},
	}
}

func (a *app) newLogCmd() *cobra.Command {
	return &cobra.Command{
		Use: "log <id>", Short: "Show history log for a prompt", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.openExisting(args[0])
			if err != nil {
				return err
			}
			p, err := s.Get(args[0])
			if err != nil {
				return err
			}
			return formatHistory(a.opts.Stdout, p, a.jsonFlag)
		},
	}
}

func (a *app) newInitCmd() *cobra.Command {
	var gitTrack, gitIgnore bool
	cmd := &cobra.Command{
		Use: "init", Short: "Initialize .promptbook/ in the current workspace", Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if gitTrack && gitIgnore {
				return errors.New("--git-track and --git-ignore are mutually exclusive")
			}
			loc, err := a.resolveLocation()
			if err != nil {
				return err
			}
			ignore := !gitTrack
			if loc.Exists && !gitTrack && !gitIgnore {
				ignore = store.Open(loc.StoreDir).IsGitIgnored()
			}
			s, err := store.Init(loc.StoreDir, ignore)
			if err != nil {
				return err
			}
			if a.jsonFlag {
				return writeJSON(a.opts.Stdout, map[string]any{"store_dir": loc.StoreDir, "git_ignored": s.IsGitIgnored()})
			}
			mode := "gitignored"
			if !s.IsGitIgnored() {
				mode = "git-tracked"
			}
			_, err = fmt.Fprintf(a.opts.Stdout, "Initialized %s (%s)\n", loc.StoreDir, mode)
			return err
		},
	}
	cmd.Flags().BoolVar(&gitTrack, "git-track", false, "track .promptbook/ in git")
	cmd.Flags().BoolVar(&gitIgnore, "git-ignore", false, "ignore .promptbook/ in git (default)")
	return cmd
}

func (a *app) newSkillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Print or install the embedded promptbook agent skill",
	}

	printCmd := &cobra.Command{
		Use:   "print",
		Short: "Print the embedded SKILL.md to stdout",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if a.jsonFlag {
				return writeJSON(a.opts.Stdout, map[string]string{"content": skill.Content()})
			}
			_, err := io.WriteString(a.opts.Stdout, skill.Content())
			return err
		},
	}

	var targetFlag string
	installCmd := &cobra.Command{
		Use:   "install [target]",
		Short: "Install SKILL.md for an agent (" + strings.Join(skill.Targets(), ", ") + ")",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			target := strings.TrimSpace(targetFlag)
			if len(args) == 1 {
				target = strings.TrimSpace(args[0])
			}
			if target == "" {
				return fmt.Errorf("target is required (supported: %s)", strings.Join(skill.Targets(), ", "))
			}
			dest, err := skill.Install(target, "")
			if err != nil {
				return err
			}
			if a.jsonFlag {
				return writeJSON(a.opts.Stdout, map[string]string{"target": target, "path": dest})
			}
			_, err = fmt.Fprintf(a.opts.Stdout, "Installed promptbook skill for %s at %s\n", target, dest)
			return err
		},
	}
	installCmd.Flags().StringVar(&targetFlag, "target", "", "agent target ("+strings.Join(skill.Targets(), "|")+")")

	cmd.AddCommand(printCmd, installCmd)
	return cmd
}

func (a *app) newAliasCmd() *cobra.Command {
	var aliasName, shellName string
	var force bool
	cmd := &cobra.Command{
		Use:   "alias",
		Short: "Install a shell alias for promptbook",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			res, err := alias.Install(alias.Options{
				Name:  aliasName,
				Shell: shellName,
				Force: force,
			})
			if err != nil {
				return err
			}
			if a.jsonFlag {
				return writeJSON(a.opts.Stdout, res)
			}
			if res.AlreadyPresent {
				_, err = fmt.Fprintf(a.opts.Stdout, "Alias already present in %s: %s\n", res.RCFile, res.Line)
				return err
			}
			_, err = fmt.Fprintf(a.opts.Stdout, "Added alias to %s: %s\nRun 'source %s' or open a new shell to activate.\n", res.RCFile, res.Line, res.RCFile)
			return err
		},
	}
	cmd.Flags().StringVar(&aliasName, "alias", "pb", "shell alias name")
	cmd.Flags().StringVar(&shellName, "shell", "", "target shell (zsh|bash|fish; auto-detected from $SHELL)")
	cmd.Flags().BoolVar(&force, "force", false, "override existing command on PATH or alias in RC file")
	return cmd
}

func parsePriority(s string) (model.Priority, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(model.PriorityNormal):
		return model.PriorityNormal, nil
	case string(model.PriorityHigh):
		return model.PriorityHigh, nil
	case string(model.PriorityLow):
		return model.PriorityLow, nil
	default:
		return "", fmt.Errorf("invalid priority %q (expected high, normal, or low)", s)
	}
}

func readBodyFromStdin(r io.Reader) (string, error) {
	if r == nil {
		return "", nil
	}
	if f, ok := r.(*os.File); ok {
		if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice != 0 {
			return "", nil
		}
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("read body from stdin: %w", err)
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}
