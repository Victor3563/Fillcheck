package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/app"
	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/runstore"
	"github.com/Victor3563/Fillcheck/internal/synth"
)

func archivedTrace(t *testing.T) *app.EventTrace {
	t.Helper()
	out, opts := sampleRun(t)
	for _, file := range out.Manifest.DataFiles {
		if err := os.Remove(file.Path); err != nil {
			t.Fatal(err)
		}
	}
	trace, err := app.BuildTrace(t.Context(), out.Dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	return trace
}

func TestTrace_StepsAtSameTimeKeepOriginalOrder_TC08(t *testing.T) {
	// Arrange
	trace := archivedTrace(t)
	when := market.Timestamp(34_200_300_000_000)

	// Act
	page, err := trace.Page(app.TraceQuery{Time: &when})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 10 || page.Start != 0 || len(page.Steps) != 10 || page.Index != 4 || !page.Found {
		t.Fatalf("unexpected page at equal time: %+v", page)
	}
	a, b := page.Steps[3], page.Steps[4]
	if a.Frame.Time != when || b.Frame.Time != when || a.Seq != 3 || b.Seq != 4 || len(a.Frame.Bids) != 2 || len(b.Frame.Bids) != 1 {
		t.Errorf("steps at %s merged or reordered: %+v then %+v", when, a, b)
	}
	if page.Counts["activate"] < 1 || page.Counts["advance"] < 1 {
		t.Errorf("missing counts: %v", page.Counts)
	}
}

func TestTrace_SeeksByImpactAndOrder(t *testing.T) {
	trace := archivedTrace(t)
	for _, tt := range []struct {
		name  string
		query app.TraceQuery
		index int
		found bool
	}{
		{"first step", app.TraceQuery{Index: -1, Direction: 1}, 0, true},
		{"last step", app.TraceQuery{Index: 10, Direction: -1}, 9, true},
		{"first advance", app.TraceQuery{Index: -1, Direction: 1, Kind: "advance"}, 2, true},
		{"cancel prior order", app.TraceQuery{Index: 10, Direction: -1, Kind: "cancel", Order: 2}, 7, true},
		{"same order", app.TraceQuery{Index: 2, Direction: 1, Kind: "impact", Order: 1}, 3, true},
		{"earlier change", app.TraceQuery{Index: 3, Direction: -1, Order: 1}, 2, true},
		{"other order", app.TraceQuery{Index: 2, Direction: 1, Kind: "advance", Order: 99}, 2, false},
		{"no wrap", app.TraceQuery{Index: 9, Direction: 1}, 9, false},
		{"no wrap at start", app.TraceQuery{Index: 0, Direction: -1}, 0, false},
		{"earlier time", app.TraceQuery{Time: new(market.Timestamp)}, 0, true},
		{"no impact", app.TraceQuery{Index: -1, Direction: 1, Kind: "fill"}, 0, false},
		{"no matches going back", app.TraceQuery{Index: 10, Direction: -1, Kind: "fill"}, 9, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			q := tt.query

			// Act
			page, err := trace.Page(q)

			// Assert
			if err != nil || page.Found != tt.found || page.Index != tt.index {
				t.Errorf("Page(%+v) returned index=%d found=%t err=%v, want %d/%t", q, page.Index, page.Found, err, tt.index, tt.found)
			}
		})
	}
}

func TestTrace_LegacyWindowKeepsOriginalSequence(t *testing.T) {
	// Arrange
	base, opts := sampleRun(t)
	test := base.Manifest.Test
	test.Period.Start, test.Period.End = "09:30:00.2", "09:30:00.6"
	out, err := app.Run(t.Context(), test, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{runstore.BookFile, runstore.CurveFile} {
		if err := os.Remove(filepath.Join(out.Dir, name)); err != nil {
			t.Fatal(err)
		}
	}

	// Act
	trace, err := app.BuildTrace(t.Context(), out.Dir, opts)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	page, err := trace.Page(app.TraceQuery{})
	if err != nil || page.Total != 6 || page.Steps[0].Seq != 2 || page.Steps[5].Seq != 7 {
		t.Fatalf("unexpected clipped history: %+v, %v", page, err)
	}
	if page.Steps[0].Frame.Bids[0].Qty != 280 || len(page.Steps[0].Frame.Orders) != 0 {
		t.Error("initial depth or strategy state does not match the warmed-up book")
	}
}

func TestBuildTrace_RejectsDivergentSamples(t *testing.T) {
	for _, name := range []string{runstore.BookFile, runstore.CurveFile} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			out, opts := sampleRun(t)
			if err := os.WriteFile(filepath.Join(out.Dir, name), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}

			// Act
			trace, err := app.BuildTrace(t.Context(), out.Dir, opts)

			// Assert
			if trace != nil || err == nil {
				t.Fatal("trace published despite different sampled L3 state")
			}
		})
	}
}

func TestTrace_PageIsIndependent(t *testing.T) {
	// Arrange
	trace := archivedTrace(t)
	prev, err := trace.Page(app.TraceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	prev.Counts["advance"] = 0
	prev.Steps[0].Frame.Bids[0].Qty = 0

	// Act
	page, err := trace.Page(app.TraceQuery{})

	// Assert
	if err != nil || page.Counts["advance"] == 0 || page.Steps[0].Frame.Bids[0].Qty != 400 {
		t.Fatalf("mutated trace: %+v, %v", page, err)
	}
}

func TestTrace_RejectsInvalidQuery(t *testing.T) {
	// Arrange
	trace := archivedTrace(t)
	invalidTime := market.Timestamp(-1)
	queries := []app.TraceQuery{{Index: -1}, {Index: 10}, {Index: -2, Direction: 1}, {Index: 11, Direction: -1}, {Direction: 2}, {Order: -1}, {Kind: "trade"}, {Time: &invalidTime}}
	for _, q := range queries {
		// Act
		_, err := trace.Page(q)

		// Assert
		if !errors.Is(err, app.ErrTraceQuery) {
			t.Errorf("Page(%+v) returned %v, want ErrTraceQuery", q, err)
		}
	}
}

func TestBuildTrace_RefusesAlteredL3Result(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	for i := range out.Report.Models {
		if out.Report.Models[i].IsBaseline {
			out.Report.Models[i].Metrics.PnL++
		}
	}
	raw, err := runstore.EncodeJSON(out.Report)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out.Dir, runstore.ResultsFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	trace, err := app.BuildTrace(t.Context(), out.Dir, opts)

	// Assert
	if trace != nil || err == nil {
		t.Fatal("trace published despite different L3 results")
	}
}

func TestBuildTrace_PreCancelled(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Act
	_, err := app.BuildTrace(ctx, out.Dir, opts)

	// Assert
	if !errors.Is(err, context.Canceled) {
		t.Errorf("BuildTrace() = %v, want context.Canceled", err)
	}
}

func syntheticTrace(t *testing.T, seconds market.Timestamp) *app.EventTrace {
	t.Helper()
	base, opts := sampleRun(t)
	cfg := synth.DefaultOptions()
	cfg.Duration = seconds * 1_000_000_000
	ds, name, err := synth.Generate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	test := base.Manifest.Test
	test.Instrument = cfg.Ticker
	test.Data.Message, test.Data.Orderbook, err = lobster.Save(t.TempDir(), name, ds)
	if err != nil {
		t.Fatal(err)
	}
	out, err := app.Run(t.Context(), test, opts)
	if err != nil {
		t.Fatal(err)
	}
	trace, err := app.BuildTrace(t.Context(), out.Dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if trace.Len() != len(ds.Events) {
		t.Fatalf("got %d steps for %d events", trace.Len(), len(ds.Events))
	}
	return trace
}

func TestTrace_PageCrossesCompressionBlocks(t *testing.T) {
	// Arrange
	trace := syntheticTrace(t, 25)
	all, err := trace.All()
	if err != nil {
		t.Fatal(err)
	}
	for i := range all {
		if all[i].Seq != i {
			t.Fatalf("event %d has Seq %d", i, all[i].Seq)
		}
	}
	for _, idx := range []int{0, 127, 128, 255, 256, len(all) - 1} {
		// Act
		page, err := trace.Page(app.TraceQuery{Index: idx})

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != len(all) || page.Index != idx || len(page.Steps) > 129 || page.Start > idx || page.Start+len(page.Steps) <= idx {
			t.Fatalf("page %d: total=%d start=%d size=%d", idx, page.Total, page.Start, len(page.Steps))
		}
		if diff := cmp.Diff(all[page.Start:page.Start+len(page.Steps)], page.Steps); diff != "" {
			t.Fatalf("page %d (-want +got): %s", idx, diff)
		}
	}
}

func TestTrace_CountsDistinctEvents(t *testing.T) {
	// Arrange
	trace := syntheticTrace(t, 30)
	all, err := trace.All()
	if err != nil {
		t.Fatal(err)
	}
	counts := distinctEventCounts(all)

	// Act
	page, err := trace.Page(app.TraceQuery{})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	for kind, count := range counts {
		if page.Counts[kind] != count {
			t.Errorf("event count for %s = %d, want %d", kind, page.Counts[kind], count)
		}
	}
}

func distinctEventCounts(steps []engine.EventStep) map[string]int {
	counts := map[string]int{}
	for i := range steps {
		onEvent := map[string]bool{}
		for j := range steps[i].Changes {
			change := &steps[i].Changes[j]
			onEvent[change.Kind] = true
			switch change.Kind {
			case "advance", "fill", "cancel", "expire":
				onEvent["impact"] = true
			}
		}
		for kind := range onEvent {
			counts[kind]++
		}
	}
	return counts
}
