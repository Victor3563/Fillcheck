// Command fillcheck backtests a trading strategy on LOBSTER data under five execution models
// and reports how each model deviates from the L3 queue reference.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
)

var version = "dev"

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

var errUsage = errors.New("usage")

type command struct {
	name    string
	summary string
	run     func(ctx context.Context, args []string, stdout io.Writer) error
}

func commands() []command {
	return []command{
		{name: "web", summary: "open a local dashboard on 127.0.0.1", run: serveWeb},
		{name: "run", summary: "run a test from a YAML configuration and save it", run: runTest},
		{name: "replay", summary: "run a saved test again and check the results are identical", run: replayTest},
		{name: "synth", summary: "generate a synthetic trading day in LOBSTER format", run: generateData},
		{name: "strategies", summary: "list the strategies built into this binary", run: listStrategies},
		{name: "version", summary: "print engine version", run: printVersion},
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return exitUsage
	}
	for _, c := range commands() {
		if c.name == args[0] {
			return exitCode(c.run(ctx, args[1:], stdout), stderr)
		}
	}
	fmt.Fprintf(stderr, "unknown command %q\n", args[0])
	printUsage(stderr)
	return exitUsage
}

func exitCode(err error, stderr io.Writer) int {
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.Is(err, errUsage):
		fmt.Fprintln(stderr, err)
		return exitUsage
	default:
		fmt.Fprintln(stderr, "fillcheck:", err)
		return exitFailure
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: fillcheck <command> [flags] [arguments]")
	fmt.Fprintln(w, "commands:")
	for _, c := range commands() {
		fmt.Fprintf(w, "  %-11s %s\n", c.name, c.summary)
	}
}

func printVersion(_ context.Context, _ []string, stdout io.Writer) error {
	fmt.Fprintln(stdout, version)
	return nil
}

func newFlags(name string, stdout io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stdout)
	return fs
}

func oneArgument(fs *flag.FlagSet, args []string, what string) (string, error) {
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() != 1 {
		return "", fmt.Errorf("%w: fillcheck %s [flags] <%s>", errUsage, fs.Name(), what)
	}
	return fs.Arg(0), nil
}
