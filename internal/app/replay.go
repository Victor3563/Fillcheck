package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"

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
	curve, err := runstore.LoadCurve(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Replay{}, err
	}
	book, err := runstore.LoadBook(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Replay{}, err
	}
	opts.CreatedAt = m.CreatedAt
	repeated, err := execute(ctx, m.Test, opts, &saved)
	if err != nil {
		return Replay{}, err
	}
	identical := repeated.matches(saved, curve, book)
	return Replay{Saved: saved, Repeated: repeated, Identical: identical}, nil
}

func (o *Outcome) matches(saved runstore.Saved, curve, book []byte) bool {
	return o.Manifest.RunID == saved.Manifest.RunID && bytes.Equal(saved.Results, o.Results) &&
		(curve == nil || bytes.Equal(curve, o.Curve)) &&
		(book == nil || bytes.Equal(book, o.Book))
}
