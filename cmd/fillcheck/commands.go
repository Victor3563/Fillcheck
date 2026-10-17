package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Victor3563/Fillcheck/examples/strategies"
	"github.com/Victor3563/Fillcheck/internal/app"
	"github.com/Victor3563/Fillcheck/internal/config"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
	"github.com/Victor3563/Fillcheck/internal/synth"
)

func registry() (*strategy.Registry, error) {
	r := strategy.NewRegistry()
	if err := strategies.Register(r); err != nil {
		return nil, err
	}
	return r, nil
}

func options(runsDir string) (app.Options, error) {
	r, err := registry()
	if err != nil {
		return app.Options{}, err
	}
	return app.Options{
		EngineVersion: version,
		RunsDir:       runsDir,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		Strategies:    r,
	}, nil
}

func runTest(ctx context.Context, args []string, stdout io.Writer) error {
	fs := newFlags("run", stdout)
	runsDir := fs.String("out", "runs", "directory for saved tests")
	path, err := oneArgument(fs, args, "config.yaml")
	if err != nil {
		return err
	}
	test, err := config.Load(path)
	if err != nil {
		return err
	}
	opts, err := options(*runsDir)
	if err != nil {
		return err
	}
	out, err := app.Run(ctx, test, opts)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s\nSaved to %s\n", out.Markdown, out.Dir)
	return nil
}

func replayTest(ctx context.Context, args []string, stdout io.Writer) error {
	fs := newFlags("replay", stdout)
	dir, err := oneArgument(fs, args, "runs/<run-id>")
	if err != nil {
		return err
	}
	opts, err := options("")
	if err != nil {
		return err
	}
	replay, err := app.ReplayRun(ctx, dir, opts)
	if err != nil {
		return err
	}
	if !replay.Identical {
		return fmt.Errorf("test %s did not reproduce: results differ from %s", replay.Saved.Manifest.RunID, dir)
	}
	fmt.Fprintf(stdout, "Test %s reproduced: results are identical.\n", replay.Saved.Manifest.RunID)
	return nil
}

func generateData(_ context.Context, args []string, stdout io.Writer) error {
	opts := synth.DefaultOptions()
	fs := newFlags("synth", stdout)
	dir := fs.String("out", "data", "directory for the generated files")
	fs.Uint64Var(&opts.Seed, "seed", opts.Seed, "random seed; the same seed gives the same day")
	fs.StringVar(&opts.Ticker, "ticker", opts.Ticker, "instrument name in the file names")
	minutes := fs.Int("minutes", 30, "length of the trading period from 09:30")
	fs.IntVar(&opts.Levels, "levels", opts.Levels, "orderbook levels per side")
	if err := fs.Parse(args); err != nil {
		return err
	}
	opts.Duration = market.Timestamp(*minutes) * market.Timestamp(time.Minute)
	ds, name, err := synth.Generate(opts)
	if err != nil {
		return err
	}
	if err := makeDir(*dir); err != nil {
		return err
	}
	msg, ob, err := lobster.Save(*dir, name, ds)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%d events\n%s\n%s\n", len(ds.Events), msg, ob)
	return nil
}

func listStrategies(_ context.Context, _ []string, stdout io.Writer) error {
	r, err := registry()
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, strings.Join(r.Names(), "\n"))
	return nil
}

const dataDirMode = 0o755

func makeDir(dir string) error {
	if err := os.MkdirAll(dir, dataDirMode); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	return nil
}
