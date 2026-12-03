package main

import (
	"io"
	"os"

	"github.com/charmbracelet/x/term"
	"github.com/gcg/promptbook/internal/cli"
	"github.com/gcg/promptbook/internal/store"
	"github.com/gcg/promptbook/internal/tui"
	"github.com/spf13/cobra"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	var cmd *cobra.Command
	launchTUI := func(store.Location) error { return cmd.Help() }
	if f, ok := stdout.(*os.File); ok && term.IsTerminal(f.Fd()) && term.IsTerminal(os.Stdin.Fd()) {
		launchTUI = func(loc store.Location) error { return tui.Run(loc, version) }
	}
	cmd = cli.NewRootCmd(cli.RootOptions{Version: version, Stdout: stdout, Stderr: stderr, Stdin: os.Stdin, LaunchTUI: launchTUI})
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return 1
	}
	return 0
}
