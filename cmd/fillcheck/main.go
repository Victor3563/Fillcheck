// Command fillcheck backtests a trading strategy on LOBSTER data under five execution models
// and reports how each model deviates from the L3 queue reference.
package main

import (
	"fmt"
	"io"
	"os"
)

var version = "dev"

const (
	exitOK    = 0
	exitUsage = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return exitUsage
	}

	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, version)
		return exitOK
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		printUsage(stderr)
		return exitUsage
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: fillcheck <command>")
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  version    print engine version")
}
