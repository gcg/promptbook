package main

import (
	"fmt"
	"io"
	"os"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, _ io.Writer) int {
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-v") {
		fmt.Fprintf(stdout, "promptbook %s\n", version)
		return 0
	}
	fmt.Fprintln(stdout, "Usage: promptbook [--version|-v]")
	return 0
}
