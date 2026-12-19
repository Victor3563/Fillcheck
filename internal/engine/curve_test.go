package engine_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/exec/eventprice"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy/strategytest"
)

func markedHistory() engine.Input {
	in := tinyHistory()
	in.Window = engine.Window{Start: 100, End: 114}
	in.Settings.FeePerShare = 3
	in.Levels = 1
	times := []market.Timestamp{100, 101, 103, 105, 106, 106, 114}
	in.Events = in.Events[:len(times)]
	for i, shift := range []market.Price{0, 0, 200, -200, 0, 100, 300} {
		in.Events[i].Time = times[i]
		in.Snapshots = append(in.Snapshots, market.Depth{
			Bids: []market.Level{{Price: bid + shift, Qty: 300}},
			Asks: []market.Level{{Price: ask + shift, Qty: 500}},
		})
	}
	return in
}

func buyTen() *strategytest.Scripted {
	return &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 0, Side: market.Buy, Kind: market.Market, Qty: 10},
	}}
}

func TestRun_CurveUsesLastObservationAndTracksUnsampledDrawdown_TC04(t *testing.T) {
	// Arrange
	in := markedHistory()

	// Act
	r, err := engine.Run(context.Background(), in, eventprice.New(), buyTen())

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.Point{
		{Time: 100},
		{Time: 102, PnL: -530, Drawdown: 530},
		{Time: 104, PnL: 1470},
		{Time: 106, PnL: 470, Drawdown: 1000},
		{Time: 108, PnL: 470, Drawdown: 1000},
		{Time: 110, PnL: 470, Drawdown: 1000},
		{Time: 112, PnL: 470, Drawdown: 1000},
		{Time: 114, PnL: 2470},
	}
	if diff := cmp.Diff(want, r.Curve); diff != "" {
		t.Errorf("equity curve mismatch (-want +got):\n%s", diff)
	}
	if r.PeakTime != 103 || r.TroughTime != 105 || r.Metrics.MaxDrawdown != 4000 {
		t.Errorf("peak %d, trough %d, drawdown %d, want 103, 105, 4000", r.PeakTime, r.TroughTime, r.Metrics.MaxDrawdown)
	}
}

func TestRun_CurveAtSingleInstantIncludesAllEvents(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Window = engine.Window{Start: 100, End: 100}
	in.Events[1].Time = 100

	// Act
	r, err := engine.Run(context.Background(), in, eventprice.New(), buyTen())

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.Point{{Time: 100, PnL: -500, Drawdown: 500}}
	if diff := cmp.Diff(want, r.Curve); diff != "" {
		t.Errorf("equity curve mismatch (-want +got):\n%s", diff)
	}
}

func TestRun_CurveTrimsWindowAndDefaultsToStartWithoutLosses(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Window = engine.Window{Start: 105, End: 106}

	// Act
	r, err := engine.Run(context.Background(), in, eventprice.New(), buyTen())

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.Point{{Time: 105}, {Time: 106}}
	if diff := cmp.Diff(want, r.Curve); diff != "" {
		t.Errorf("equity curve mismatch (-want +got):\n%s", diff)
	}
	if r.PeakTime != 105 || r.TroughTime != 105 {
		t.Errorf("peak %d, trough %d, want window start", r.PeakTime, r.TroughTime)
	}
}

func TestRun_NegativeStartRejectedBeforeCurveAllocation(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Window = engine.Window{Start: -1 << 63, End: 100}

	// Act
	_, err := engine.Run(context.Background(), in, eventprice.New(), buyTen())

	// Assert
	if !errors.Is(err, engine.ErrInput) {
		t.Errorf("Run() error = %v, want ErrInput", err)
	}
}

func TestRunAll_CurvesBoundedAndSynchronized_TC07(t *testing.T) {
	// Arrange
	in := syntheticHistory(t)
	in.Window.End--

	// Act
	results := runAll(t, in, makerFactory(t))

	// Assert
	n := len(results[0].Curve)
	if n != 1801 {
		t.Fatalf("got %d points for %d events, want 1801", n, len(in.Events))
	}
	for _, result := range results {
		curve := result.Curve
		if len(curve) != n || curve[0].Time != in.Window.Start || curve[n-1].Time != in.Window.End {
			t.Fatalf("%s: wrong curve length or bounds", result.Model)
		}
		if curve[n-1].PnL != result.Metrics.PnL {
			t.Errorf("%s: final equity %d, want %d", result.Model, curve[n-1].PnL, result.Metrics.PnL)
		}
		for i, point := range curve {
			if point.Time != results[0].Curve[i].Time || (i > 0 && point.Time <= curve[i-1].Time) {
				t.Fatalf("%s: invalid time at point %d", result.Model, i)
			}
			if point.Drawdown < 0 || point.Drawdown > result.Metrics.MaxDrawdown {
				t.Fatalf("%s: drawdown outside [0, %d] at point %d", result.Model, result.Metrics.MaxDrawdown, i)
			}
		}
	}
}
