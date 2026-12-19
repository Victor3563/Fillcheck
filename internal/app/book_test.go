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

func TestRun_SavesL3BookAlongsideEquity_TC06(t *testing.T) {
	// Arrange
	out, _ := sampleRun(t)
	var curve struct{ Times []market.Timestamp }
	if err := json.Unmarshal(out.Curve, &curve); err != nil {
		t.Fatal(err)
	}
	var frames []struct {
		Time     market.Timestamp
		Bids     []market.Level
		Asks     []market.Level
		Position market.Qty
		Fills    int
		Halted   bool
	}

	// Act
	raw, err := runstore.LoadBook(out.Dir)

	// Assert
	if err != nil || !bytes.Equal(raw, out.Book) {
		t.Fatalf("stored book differs from run output, error = %v", err)
	}
	if err := json.Unmarshal(raw, &frames); err != nil {
		t.Fatal(err)
	}
	if len(frames) == 0 || len(frames) != len(curve.Times) {
		t.Fatalf("got %d book frames for %d samples", len(frames), len(curve.Times))
	}
	for i, frame := range frames {
		if frame.Time != curve.Times[i] {
			t.Errorf("frame %d at %d, want %d", i, frame.Time, curve.Times[i])
		}
	}
	first, last := frames[0], frames[len(frames)-1]
	if len(first.Bids) != 2 || first.Bids[0].Qty != 400 || len(first.Asks) != 2 || first.Asks[0].Qty != 250 {
		t.Fatalf("unexpected first frame: %+v", first)
	}
	if first.Halted || !last.Halted || len(last.Bids) != 1 || last.Bids[0].Qty != 240 {
		t.Fatalf("unexpected book after trading halt: %+v", last)
	}
	for _, row := range out.Report.Models {
		if row.IsBaseline && (last.Position != row.Metrics.Position || last.Fills != row.Metrics.Trades) {
			t.Errorf("last frame does not match baseline: %+v, metrics %+v", last, row.Metrics)
		}
	}
}

func TestReplay_LegacyRunReconstructsBookWithoutWriting_TC08(t *testing.T) {
	for _, name := range []string{"with curve", "without curve"} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			out, opts := sampleRun(t)
			if err := os.Remove(filepath.Join(out.Dir, runstore.BookFile)); err != nil {
				t.Fatal(err)
			}
			if name == "without curve" {
				if err := os.Remove(filepath.Join(out.Dir, runstore.CurveFile)); err != nil {
					t.Fatal(err)
				}
			}

			// Act
			replay, err := app.ReplayRun(t.Context(), out.Dir, opts)

			// Assert
			if err != nil || !replay.Identical || len(out.Book) == 0 || !bytes.Equal(out.Book, replay.Repeated.Book) {
				t.Fatalf("legacy replay identical = %t, error = %v", replay.Identical, err)
			}
			if _, err := runstore.LoadBook(out.Dir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("replay changed the saved book: %v", err)
			}
		})
	}
}

func TestReplay_VerifiesBookBytes_TC08(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	if err := runstore.SaveBook(out.Dir, append(out.Book, '\n')); err != nil {
		t.Fatal(err)
	}

	// Act
	replay, err := app.ReplayRun(t.Context(), out.Dir, opts)

	// Assert
	if err != nil || replay.Identical {
		t.Fatalf("replayed altered book identical = %t, error = %v", replay.Identical, err)
	}
	if !bytes.Equal(out.Results, replay.Repeated.Results) || !bytes.Equal(out.Curve, replay.Repeated.Curve) {
		t.Fatal("expected only the book to differ")
	}
}

func TestReplay_FailsOnTruncatedBook_TC08(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	if err := os.WriteFile(filepath.Join(out.Dir, runstore.BookFile), []byte("["), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := app.ReplayRun(t.Context(), out.Dir, opts)

	// Assert
	if err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected a corrupted book to fail replay, got %v", err)
	}
}
