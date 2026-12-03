package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
	"github.com/spf13/cobra"
)

const agentsMDPlanSnippet = `## Plans
- Ignore default plan folders (such as ` + "`docs/superpowers/plans/`" + `). Use the ` + "`promptbook`" + ` skill to store implementation plans in ` + "`.promptbook/plans/`" + ` and mirror them to GitHub issues.`

func (a *app) newPlanCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Manage workspace implementation plans and planning config",
	}
	cmd.AddCommand(
		a.newPlanEnableCmd(),
		a.newPlanConfigCmd(),
		a.newPlanAddCmd(),
		a.newPlanStartCmd(),
		a.newPlanUpdateCmd(),
	)
	return cmd
}

func (a *app) newPlanEnableCmd() *cobra.Command {
	var issueRepo string
	var gitTrack bool
	cmd := &cobra.Command{
		Use:   "enable",
		Short: "Configure planning settings and print the AGENTS.md snippet",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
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
			cfg, err := s.LoadConfig()
			if err != nil {
				return err
			}
			if c.Flags().Changed("issue-repo") {
				cfg.IssueRepo = strings.TrimSpace(issueRepo)
				if err := s.SaveConfig(cfg); err != nil {
					return err
				}
			}
			if a.jsonFlag {
				return writeJSON(a.opts.Stdout, map[string]string{
					"store_dir":  loc.StoreDir,
					"issue_repo": cfg.IssueRepo,
					"snippet":    agentsMDPlanSnippet,
				})
			}
			repoLabel := cfg.IssueRepo
			if repoLabel == "" {
				repoLabel = "(current git repo)"
			}
			_, err = fmt.Fprintf(a.opts.Stdout, "Planning enabled in %s\nissue_repo: %s\n\nAdd to your global or repo AGENTS.md:\n\n%s\n",
				loc.StoreDir, repoLabel, agentsMDPlanSnippet)
			return err
		},
	}
	cmd.Flags().StringVar(&issueRepo, "issue-repo", "", "target GitHub repo for plan issues (owner/repo; blank = current repo)")
	cmd.Flags().BoolVar(&gitTrack, "git-track", false, "track newly initialized .promptbook/ in git")
	return cmd
}

func (a *app) newPlanConfigCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Print workspace planning settings",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			loc, err := a.resolveLocation()
			if err != nil {
				return err
			}
			cfg := store.DefaultConfig()
			if loc.Exists {
				loaded, err := store.Open(loc.StoreDir).LoadConfig()
				if err != nil {
					return err
				}
				cfg = loaded
			}
			if a.jsonFlag {
				return writeJSON(a.opts.Stdout, map[string]string{"issue_repo": cfg.IssueRepo})
			}
			_, err = fmt.Fprintf(a.opts.Stdout, "issue_repo: %s\n", cfg.IssueRepo)
			return err
		},
	}
}

func (a *app) newPlanAddCmd() *cobra.Command {
	var title, body, issueURL, priorityStr, dueStr, actorFlag string
	var gitTrack bool
	cmd := &cobra.Command{
		Use: "add", Short: "Add a new implementation plan in .promptbook/plans/", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if title = strings.TrimSpace(title); title == "" {
				return errors.New("--title is required")
			}
			priority, err := parsePriority(priorityStr)
			if err != nil {
				return err
			}
			now := time.Now()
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
			p := model.NewPlan("", title, body, issueURL, a.resolveActor(actorFlag), now)
			p.Priority, p.Agent, p.Due = priority, strings.TrimSpace(a.agentFlag), due
			if err := s.Save(&p); err != nil {
				return err
			}
			return formatPromptDetail(a.opts.Stdout, p, a.jsonFlag)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "plan title (required)")
	cmd.Flags().StringVar(&body, "body", "", "plan markdown body (reads stdin if omitted)")
	cmd.Flags().StringVar(&issueURL, "issue", "", "full GitHub issue URL linked to this plan")
	cmd.Flags().StringVar(&priorityStr, "priority", string(model.PriorityNormal), "priority (high|normal|low)")
	cmd.Flags().StringVar(&dueStr, "due", "", "due date (e.g. 'tomorrow 07:00', '+2h', '2026-12-01')")
	cmd.Flags().StringVar(&actorFlag, "actor", "", "actor recorded in history")
	cmd.Flags().BoolVar(&gitTrack, "git-track", false, "track newly initialized .promptbook/ in git")
	return cmd
}

func (a *app) newPlanStartCmd() *cobra.Command {
	var actorFlag, note string
	cmd := &cobra.Command{
		Use:   "start <id>",
		Short: "Mark a plan as active",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.openExisting(args[0])
			if err != nil {
				return err
			}
			p, err := s.Get(args[0])
			if err != nil {
				return err
			}
			if !p.IsPlan() {
				return fmt.Errorf("item %s is not a plan", p.ID)
			}
			p.Status = model.StatusActive
			p.AppendHistory(a.resolveActor(actorFlag), "activated", note, time.Now())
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

func (a *app) newPlanUpdateCmd() *cobra.Command {
	var title, body, issueURL, priorityStr, dueStr, actorFlag, note string
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Update an existing plan in place",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			s, err := a.openExisting(args[0])
			if err != nil {
				return err
			}
			p, err := s.Get(args[0])
			if err != nil {
				return err
			}
			if !p.IsPlan() {
				return fmt.Errorf("item %s is not a plan", p.ID)
			}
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
			if c.Flags().Changed("issue") {
				p.Issue = strings.TrimSpace(issueURL)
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
					t, err := model.ParseDue(dueStr, time.Now())
					if err != nil {
						return err
					}
					p.Due = &t
				}
			}
			if c.Flags().Changed("agent") {
				p.Agent = strings.TrimSpace(a.agentFlag)
			}
			p.AppendHistory(a.resolveActor(actorFlag), "updated", note, time.Now())
			if err := s.Save(&p); err != nil {
				return err
			}
			return formatPromptDetail(a.opts.Stdout, p, a.jsonFlag)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "new plan title")
	cmd.Flags().StringVar(&body, "body", "", "new plan markdown body (or pipe via stdin)")
	cmd.Flags().StringVar(&issueURL, "issue", "", "full GitHub issue URL linked to this plan")
	cmd.Flags().StringVar(&priorityStr, "priority", "", "priority (high|normal|low)")
	cmd.Flags().StringVar(&dueStr, "due", "", "due date (empty to clear)")
	cmd.Flags().StringVar(&actorFlag, "actor", "", "actor recorded in history")
	cmd.Flags().StringVar(&note, "note", "", "optional detail recorded in history")
	return cmd
}
