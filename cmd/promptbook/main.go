package main

import (
	"io"
	"os"

	"github.com/gcg/promtbook/internal/cli"
	"github.com/gcg/promtbook/internal/store"
	"github.com/spf13/cobra"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	var cmd *cobra.Command
	cmd = cli.NewRootCmd(cli.RootOptions{
		Version: version,
		Stdout:  stdout,
		Stderr:  stderr,
		Stdin:   os.Stdin,
		LaunchTUI: func(store.Location) error {
			return cmd.Help()
		},
	})
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return 1
	}
	return 0
}
