package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gcg/promptbook/internal/dispatch"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
	"github.com/spf13/cobra"
)

type RootOptions struct {
	Version    string
	LaunchTUI  func(store.Location) error
	Dispatcher *dispatch.Dispatcher
	Now        func() time.Time
	Stdout     io.Writer
	Stderr     io.Writer
	Stdin      io.Reader
}

type app struct {
	opts      RootOptions
	dirFlag   string
	agentFlag string
	jsonFlag  bool
}

func NewRootCmd(opts RootOptions) *cobra.Command {
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Dispatcher == nil {
		opts.Dispatcher = dispatch.NewDefault()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}

	a := &app{opts: opts}
	cmd := &cobra.Command{
		Use:          "promptbook",
		Short:        "Local Markdown-first prompt notebook and todo CLI/TUI",
		Version:      opts.Version,
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, _ []string) error {
			if strings.TrimSpace(a.agentFlag) != "" || a.opts.LaunchTUI == nil {
				return a.runList(listFilter{status: "open"})
			}
			loc, err := a.resolveLocation()
			if err != nil {
				return err
			}
			return a.opts.LaunchTUI(loc)
		},
	}
	cmd.SetOut(opts.Stdout)
	cmd.SetErr(opts.Stderr)
	cmd.SetIn(opts.Stdin)

	pf := cmd.PersistentFlags()
	pf.StringVarP(&a.dirFlag, "dir", "C", "", "workspace directory")
	pf.StringVar(&a.agentFlag, "agent", "", "agent name (filters list/root; assigns on add/update; targets on dispatch)")
	pf.BoolVar(&a.jsonFlag, "json", false, "output as JSON")

	cmd.AddCommand(
		a.newListCmd(),
		a.newShowCmd(),
		a.newAddCmd(),
		a.newUpdateCmd(),
		a.newStatusCmd("done <id>", "Mark a prompt as done", "completed", model.StatusDone),
		a.newStatusCmd("reopen <id>", "Reopen a completed prompt", "reopened", model.StatusOpen),
		a.newDeleteCmd(),
		a.newDispatchCmd(),
		a.newLogCmd(),
		a.newInitCmd(),
		a.newPlanCmd(),
		a.newSkillCmd(),
		a.newAliasCmd(),
	)
	return cmd
}

func (a *app) resolveLocation() (store.Location, error) {
	return store.Resolve(store.ResolveOptions{DirFlag: a.dirFlag, EnvStoreDir: os.Getenv("PROMPTBOOK_DIR")})
}

func (a *app) openExisting(id string) (*store.Store, error) {
	loc, err := a.resolveLocation()
	if err != nil {
		return nil, err
	}
	if !loc.Exists {
		return nil, fmt.Errorf("%w: %s", store.ErrNotFound, id)
	}
	return store.Open(loc.StoreDir), nil
}

func (a *app) resolveActor(actorFlag string) string {
	if actor := strings.TrimSpace(actorFlag); actor != "" {
		return actor
	}
	if agent := strings.TrimSpace(a.agentFlag); agent != "" {
		return agent
	}
	return "user"
}
