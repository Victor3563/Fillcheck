package app_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/app"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/runstore"
)

func TestRun_SavesAlignedEquityForAllModels(t *testing.T) {
	// Arrange
	out, _ := sampleRun(t)
	var curve struct {
		Times  []market.Timestamp
		Models map[string]struct {
			PnL, Drawdown []market.Money
			Peak, Trough  market.Timestamp
		}
	}

	// Act
	raw, err := runstore.LoadCurve(out.Dir)

	// Assert
	if err != nil || !bytes.Equal(raw, out.Curve) {
		t.Fatalf("stored equity differs from run output, error = %v", err)
	}
	if err := json.Unmarshal(raw, &curve); err != nil {
		t.Fatal(err)
	}
	n := len(curve.Times)
	if n < 2 || curve.Times[0] != 34_200_000_000_001 || curve.Times[n-1] != 34_200_800_000_000 {
		t.Fatalf("unexpected sample range (%d timestamps)", n)
	}
	if len(curve.Models) != 5 {
		t.Fatalf("got %d curves, want 5", len(curve.Models))
	}
	for _, row := range out.Report.Models {
		m := curve.Models[row.Model]
		if len(m.PnL) != n || len(m.Drawdown) != n || m.PnL[n-1] != row.Metrics.PnL {
			t.Errorf("%s: series not aligned with time axis or final PnL", row.Model)
		}
		if m.Peak < curve.Times[0] || m.Trough < m.Peak || m.Trough > curve.Times[n-1] {
			t.Errorf("%s: drawdown interval outside window: %s to %s", row.Model, m.Peak, m.Trough)
		}
		for _, d := range m.Drawdown {
			if d < 0 || d > row.Metrics.MaxDrawdown {
				t.Fatalf("%s: drawdown %d outside [0, %d]", row.Model, d, row.Metrics.MaxDrawdown)
			}
		}
	}
}

func TestReplay_LegacyRunReconstructsCurveWithoutWriting_TC08(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	path := filepath.Join(out.Dir, runstore.CurveFile)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	// Act
	replay, err := app.ReplayRun(t.Context(), out.Dir, opts)

	// Assert
	if err != nil || !replay.Identical || len(out.Curve) == 0 || !bytes.Equal(out.Curve, replay.Repeated.Curve) {
		t.Fatalf("legacy replay identical = %t, error = %v", replay.Identical, err)
	}
	if _, err := runstore.LoadCurve(out.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("replay changed the saved run: %v", err)
	}
}

func TestReplay_RejectsAlteredCurve_TC08(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	changed := bytes.Replace(out.Curve, []byte(`"pnl":[0`), []byte(`"pnl":[1`), 1)
	if err := runstore.SaveCurve(out.Dir, changed); err != nil {
		t.Fatal(err)
	}

	// Act
	replay, err := app.ReplayRun(t.Context(), out.Dir, opts)

	// Assert
	if err != nil || replay.Identical {
		t.Fatalf("replayed altered curve identical = %t, error = %v", replay.Identical, err)
	}
	if !bytes.Equal(out.Results, replay.Repeated.Results) {
		t.Fatal("expected only the equity curve to differ")
	}
}

func TestReplay_FailsOnTruncatedCurve_TC08(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	if err := os.WriteFile(filepath.Join(out.Dir, runstore.CurveFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := app.ReplayRun(t.Context(), out.Dir, opts)

	// Assert
	if err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected a corrupted curve to fail replay, got %v", err)
	}
}
