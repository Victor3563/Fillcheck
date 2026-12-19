package engine_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/exec/l3queue"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy/strategytest"
)

func trace(t *testing.T, in engine.Input, actions ...strategytest.Action) []engine.EventStep {
	t.Helper()
	var steps []engine.EventStep
	_, err := engine.TraceL3(t.Context(), in, &strategytest.Scripted{Actions: actions}, func(s engine.EventStep) error {
		steps = append(steps, s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return steps
}

func TestTraceL3_SameTimestampIsNotOneStep_NFR04(t *testing.T) {
	// Arrange
	in := orderHistory()
	order := strategytest.Action{Seq: 1, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 30}

	// Act
	steps := trace(t, in, order)

	// Assert
	if len(steps) != 7 {
		t.Fatalf("got %d steps, want 7 events in window", len(steps))
	}
	for i, s := range steps {
		if s.Seq != i+1 || s.Frame.Time != in.Events[i+1].Time || s.Changes == nil {
			t.Fatalf("step %d: %+v", i, s)
		}
	}
	if len(steps[0].Changes) != 0 || len(steps[0].Frame.Orders) != 0 {
		t.Fatal("pending limit visible on decision")
	}
	if steps[1].Frame.Orders[0].Behind != 40 || steps[2].Frame.Orders[0].Behind != 35 || len(steps[2].Changes) != 0 {
		t.Fatalf("changes behind must not advance us: %+v", steps[1:3])
	}
	want := [][]engine.OrderChange{
		{},
		{{ID: 1, Kind: "activate", Reason: "limit", Side: "buy", Price: bid, Qty: 30, Remaining: 30, Before: 320, After: 320}},
		{},
		{{ID: 1, Kind: "advance", Reason: "deletion", Side: "buy", Price: bid, Qty: 20, Remaining: 30, Before: 320, After: 300}},
		{{ID: 1, Kind: "advance", Reason: "execution", Side: "buy", Price: bid, Qty: 300, Remaining: 30, Before: 300, After: 0}},
		{{ID: 1, Kind: "fill", Reason: "fifo", Side: "buy", Price: bid, Qty: 10, Remaining: 20}},
		{{ID: 1, Kind: "fill", Reason: "fifo", Side: "buy", Price: bid, Qty: 20}},
	}
	for i, step := range steps {
		if diff := cmp.Diff(want[i], step.Changes); diff != "" {
			t.Errorf("changes at step %d (-want +got): %s", i, diff)
		}
	}
}

func TestTraceL3_MatchesNormalRunAndRetainsNoConsumerState(t *testing.T) {
	// Arrange
	in := syntheticHistory(t)
	factory := makerFactory(t)
	algo, err := factory()
	if err != nil {
		t.Fatal(err)
	}
	want, err := engine.Run(t.Context(), in, l3queue.New(), algo)
	if err != nil {
		t.Fatal(err)
	}
	algo, err = factory()
	if err != nil {
		t.Fatal(err)
	}

	// Act
	got, err := engine.TraceL3(t.Context(), in, algo, func(s engine.EventStep) error {
		if len(s.Frame.Orders) != 0 {
			s.Frame.Orders[0].Qty = 0
		}
		if len(s.Changes) != 0 {
			s.Changes[0].Qty = 0
		}
		return nil
	})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("different trace result (-want +got): %s", diff)
	}
}

func TestTraceL3_EmitStopsImmediately(t *testing.T) {
	// Arrange
	in := tinyHistory()
	stop := errors.New("stop")
	var count int

	// Act
	_, err := engine.TraceL3(t.Context(), in, &strategytest.Scripted{}, func(engine.EventStep) error { count++; return stop })

	// Assert
	if !errors.Is(err, stop) || count != 1 {
		t.Errorf("got %d events, %v; want one event and stop", count, err)
	}
}

func TestTraceL3_RepricingUsesThePreviousBook(t *testing.T) {
	// Arrange
	in := tinyHistory()
	improved := bid + 50
	in.Events[1].Price = improved
	in.Events[2] = market.Event{Seq: 2, Time: 102, Type: market.Deletion, Side: market.Buy, OrderID: 1001, Price: improved, Size: 10}

	// Act
	steps := trace(t, in,
		strategytest.Action{Seq: 0, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 25},
		strategytest.Action{Seq: 1, Cancel: 1},
		strategytest.Action{Seq: 1, Side: market.Buy, Kind: market.Limit, Price: improved, Qty: 30},
		strategytest.Action{Seq: 2, Cancel: 1},
	)

	// Assert
	want := []engine.OrderChange{
		{ID: 1, Kind: "cancel", Reason: "reprice", Side: "buy", Price: bid, Qty: 25, Before: 300, PreviousBest: improved, ReplacementID: 2, ReplacementPrice: improved},
		{ID: 2, Kind: "activate", Reason: "limit", Side: "buy", Price: improved, Qty: 30, Remaining: 30, Before: 10, After: 10},
		{ID: 2, Kind: "advance", Reason: "deletion", Side: "buy", Price: improved, Qty: 10, Remaining: 30, Before: 10},
	}
	if diff := cmp.Diff(want, steps[2].Changes); diff != "" {
		t.Errorf("wrong order of reprice and market event (-want +got): %s", diff)
	}
	if len(steps[3].Changes) != 0 {
		t.Errorf("duplicate cancellation must have no effect: %+v", steps[3].Changes)
	}
}

func TestTraceL3_CancelsOnlyUnfilledRemainder(t *testing.T) {
	// Arrange
	in := orderHistory()

	// Act
	steps := trace(t, in,
		strategytest.Action{Seq: 1, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 30},
		strategytest.Action{Seq: 6, Cancel: 1},
	)

	// Assert
	want := []engine.OrderChange{
		{ID: 1, Kind: "cancel", Reason: "strategy", Side: "buy", Price: bid, Qty: 20, PreviousPosition: 10, PreviousBest: bid},
	}
	last := steps[len(steps)-1]
	if diff := cmp.Diff(want, last.Changes); diff != "" {
		t.Errorf("cancellation mismatch (-want +got): %s", diff)
	}
	if last.Frame.Fills != 1 || last.Frame.Position != 10 || len(last.Frame.Orders) != 0 {
		t.Errorf("canceled order unexpectedly active or filled: %+v", last)
	}
}

func TestTraceL3_MarketRemainderExpiresAfterTwoLevels(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Initial.Asks = append(in.Initial.Asks, market.Level{Price: ask + 100, Qty: 10})
	place := strategytest.Action{Seq: 0, Side: market.Buy, Kind: market.Market, Qty: 550}

	// Act
	steps := trace(t, in, place)

	// Assert
	want := []engine.OrderChange{
		{ID: 1, Kind: "activate", Reason: "market", Side: "buy", Qty: 550, Remaining: 550, Unknown: true},
		{ID: 1, Kind: "fill", Reason: "aggressive", Side: "buy", Price: ask, Qty: 500, Remaining: 50},
		{ID: 1, Kind: "fill", Reason: "aggressive", Side: "buy", Price: ask + 100, Qty: 10, Remaining: 40},
		{ID: 1, Kind: "expire", Reason: "market", Side: "buy", Qty: 40},
	}
	if diff := cmp.Diff(want, steps[1].Changes); diff != "" {
		t.Errorf("market order mismatch (-want +got): %s", diff)
	}
	if steps[1].Frame.Fills != 2 || steps[1].Frame.Position != 510 || len(steps[2].Changes) != 0 {
		t.Errorf("unexpected market lifecycle: %+v", steps[1:3])
	}
}

func TestTraceL3_TradingHaltDefersLimitButExpiresMarket(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Events[1] = market.Event{Seq: 1, Time: 101, Type: market.Halt, Price: -1}
	in.Events[3] = market.Event{Seq: 3, Time: 103, Type: market.Halt, Price: market.TradingResumed}

	// Act
	steps := trace(t, in,
		strategytest.Action{Seq: 0, Side: market.Buy, Kind: market.Limit, Price: ask, Qty: 10},
		strategytest.Action{Seq: 0, Side: market.Buy, Kind: market.Market, Qty: 20},
	)

	// Assert
	if !steps[1].Frame.Halted || len(steps[1].Changes) != 3 || steps[1].Changes[2].Kind != "expire" || steps[1].Changes[2].Qty != 20 {
		t.Errorf("expected expiration on halt: %+v", steps[1])
	}
	for _, s := range steps[1:4] {
		if s.Frame.Fills != 0 {
			t.Errorf("execution during halt or on marker: %+v", s)
		}
	}
	want := []engine.OrderChange{{ID: 1, Kind: "fill", Reason: "aggressive", Side: "buy", Qty: 10, Price: ask}}
	if diff := cmp.Diff(want, steps[4].Changes); diff != "" {
		t.Errorf("resume mismatch (-want +got): %s", diff)
	}
}

func TestTraceL3_FillsAtLimitIdentifyCrossAndThrough(t *testing.T) {
	for _, tt := range []struct {
		reason string
		kind   market.EventType
		side   market.Side
		price  market.Price
	}{
		{"cross", market.Submission, market.Sell, bid},
		{"through", market.Execution, market.Buy, bid - 1},
		{"through", market.HiddenExecution, market.Buy, bid - 1},
	} {
		t.Run(tt.kind.String(), func(t *testing.T) {
			// Arrange
			in := tinyHistory()
			in.Events[2] = market.Event{Seq: 2, Time: 102, Type: tt.kind, Side: tt.side, Price: tt.price, Size: 8, OrderID: 99}

			// Act
			steps := trace(t, in, strategytest.Action{Seq: 0, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 20})

			// Assert
			want := []engine.OrderChange{{ID: 1, Kind: "fill", Reason: tt.reason, Side: "buy", Price: bid, Qty: 8, Remaining: 12}}
			if diff := cmp.Diff(want, steps[2].Changes); diff != "" {
				t.Errorf("fill reason (-want +got): %s", diff)
			}
		})
	}
}

func TestTraceL3_DistinguishesCancellationAndSnapshotCorrection(t *testing.T) {
	// Arrange
	in := markedHistory()
	in.Window.End = 101
	in.Events[1] = market.Event{Seq: 1, Time: 101, Type: market.Cancellation, Side: market.Buy, Price: bid, Size: 20, OrderID: 17}
	in.Snapshots[1].Bids[0].Qty = 200

	// Act
	steps := trace(t, in, strategytest.Action{Seq: 0, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 50})

	// Assert
	want := []engine.OrderChange{
		{ID: 1, Kind: "activate", Reason: "limit", Side: "buy", Price: bid, Qty: 50, Remaining: 50, Before: 300, After: 300},
		{ID: 1, Kind: "advance", Reason: "cancellation", Side: "buy", Price: bid, Qty: 20, Remaining: 50, Before: 300, After: 280},
		{ID: 1, Kind: "adjust", Reason: "reconcile", Side: "buy", Price: bid, Qty: 80, Remaining: 50, Before: 280, After: 200},
	}
	if diff := cmp.Diff(want, steps[1].Changes); diff != "" {
		t.Errorf("wrong attribution (-want +got): %s", diff)
	}
	if steps[1].Corrections != 1 {
		t.Errorf("corrections=%d, want 1", steps[1].Corrections)
	}
}

func TestTraceL3_LeavingDepthDoesNotAdvanceOrder(t *testing.T) {
	// Arrange
	in := markedHistory()
	in.Window.End = 105

	// Act
	steps := trace(t, in, strategytest.Action{Seq: 0, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 50})

	// Assert
	for i, reason := range []string{"hidden", "visible"} {
		changes := steps[i+2].Changes
		if len(changes) != 1 || changes[0].Kind != "adjust" || changes[0].Reason != reason || !changes[0].Unknown {
			t.Errorf("want %s notification: %+v", reason, changes)
		}
	}
}
