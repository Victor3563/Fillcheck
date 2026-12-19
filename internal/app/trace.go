package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/report"
	"github.com/Victor3563/Fillcheck/internal/runstore"
)

var errTraceMismatch = errors.New("event replay differs from saved L3 result")

// BuildTrace replays only the reference model from validated inputs and publishes
// its event history after checking the saved baseline and any sampled series.
func BuildTrace(ctx context.Context, dir string, opts Options) (*EventTrace, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	saved, err := runstore.Load(dir)
	if err != nil {
		return nil, err
	}
	in, err := traceInput(saved, opts)
	if err != nil {
		return nil, err
	}
	s := saved.Manifest.Test.Strategy
	algo, err := opts.Strategies.New(s.Name, s.Params)
	if err != nil {
		return nil, err
	}
	writer, err := newTraceWriter()
	if err != nil {
		return nil, err
	}
	row, err := engine.TraceL3(ctx, in, algo, writer.emit)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := verifyTrace(saved, &row); err != nil {
		return nil, err
	}
	return writer.finish()
}

func traceInput(saved runstore.Saved, opts Options) (engine.Input, error) {
	m := saved.Manifest
	if m.EngineVersion != opts.EngineVersion {
		return engine.Input{}, fmt.Errorf("%w: saved %s, running %s", ErrEngineVersion, m.EngineVersion, opts.EngineVersion)
	}
	if m.Baseline != engine.Baseline || m.RunID != filepath.Base(saved.Dir) {
		return engine.Input{}, fmt.Errorf("%w: unexpected baseline or run id", runstore.ErrManifest)
	}
	if opts.Strategies == nil {
		return engine.Input{}, errors.New("missing strategy registry")
	}
	data, err := replayData(saved)
	if err != nil {
		return engine.Input{}, err
	}
	return loadInput(m.Test, data.paths)
}

func verifyTrace(saved runstore.Saved, row *engine.Result) error {
	var rep report.Report
	if err := json.Unmarshal(saved.Results, &rep); err != nil {
		return fmt.Errorf("read saved L3 result: %w", err)
	}
	if rep.Baseline != engine.Baseline || rep.MoneyUnit != report.MoneyUnit || rep.DataCorrections != row.Corrections || !sameBaseline(rep.Models, row) {
		return errTraceMismatch
	}
	if err := verifyTraceCurve(saved.Dir, row); err != nil {
		return err
	}
	return verifyTraceBook(saved.Dir, row)
}

func sameBaseline(models []report.Row, row *engine.Result) bool {
	matches := 0
	for _, model := range models {
		if model.Model != engine.Baseline && !model.IsBaseline {
			continue
		}
		if model.Model != engine.Baseline || !model.IsBaseline || model.Metrics != row.Metrics || model.Orders != row.Orders {
			return false
		}
		matches++
	}
	return matches == 1
}

func verifyTraceBook(dir string, row *engine.Result) error {
	stored, err := runstore.LoadBook(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	raw, err := json.Marshal(row.Book)
	if err != nil {
		return fmt.Errorf("encode repeated book: %w", err)
	}
	if !bytes.Equal(stored, raw) {
		return fmt.Errorf("%w: %s", errTraceMismatch, runstore.BookFile)
	}
	return nil
}

func verifyTraceCurve(dir string, row *engine.Result) error {
	stored, err := runstore.LoadCurve(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var c chart
	if err := json.Unmarshal(stored, &c); err != nil {
		return fmt.Errorf("decode saved curve: %w", err)
	}
	if !c.matches(row) {
		return fmt.Errorf("%w: %s", errTraceMismatch, runstore.CurveFile)
	}
	return nil
}

func (c chart) matches(row *engine.Result) bool {
	s := c.Models[engine.Baseline]
	n := len(row.Curve)
	if len(c.Times) != n || len(s.PnL) != n || len(s.Drawdown) != n || s.Peak != row.PeakTime || s.Trough != row.TroughTime {
		return false
	}
	for i, p := range row.Curve {
		if p.Time != c.Times[i] || p.PnL != s.PnL[i] || p.Drawdown != s.Drawdown[i] {
			return false
		}
	}
	return true
}
