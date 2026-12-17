package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/runstore"
)

var (
	ErrEngineVersion = errors.New("engine version differs from the saved test")
	ErrDataChanged   = runstore.ErrDataChanged
)

// Replay is the result of running a saved test again.
type Replay struct {
	Saved     runstore.Saved
	Repeated  Outcome
	Identical bool
}

// ReplayRun runs the test saved in dir again with the same engine version and data, without
// touching the saved files, and compares results byte for byte (TC-08).
func ReplayRun(ctx context.Context, dir string, opts Options) (Replay, error) {
	saved, err := runstore.Load(dir)
	if err != nil {
		return Replay{}, err
	}
	m := saved.Manifest
	if m.EngineVersion != opts.EngineVersion {
		return Replay{}, fmt.Errorf("%w: saved %s, running %s", ErrEngineVersion, m.EngineVersion, opts.EngineVersion)
	}
	opts.CreatedAt = m.CreatedAt
	repeated, err := execute(ctx, m.Test, opts, &saved)
	if err != nil {
		return Replay{}, err
	}
	identical := bytes.Equal(saved.Results, repeated.Results) && repeated.Manifest.RunID == m.RunID
	return Replay{Saved: saved, Repeated: repeated, Identical: identical}, nil
}
