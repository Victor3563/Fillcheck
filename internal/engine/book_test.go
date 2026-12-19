package engine_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/exec/l3queue"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy/strategytest"
)

func orderHistory() engine.Input {
	in := tinyHistory()
	in.Window = engine.Window{Start: 100, End: 107}
	in.Events = []market.Event{
		{Seq: 0, Time: 99, Type: market.Submission, OrderID: 2, Size: 30, Price: bid, Side: market.Buy},
		{Seq: 1, Time: 101, Type: market.Cancellation, OrderID: 2, Size: 10, Price: bid, Side: market.Buy},
		{Seq: 2, Time: 102, Type: market.Submission, OrderID: 1, Size: 40, Price: bid, Side: market.Buy},
		{Seq: 3, Time: 102, Type: market.Cancellation, OrderID: 1, Size: 5, Price: bid, Side: market.Buy},
		{Seq: 4, Time: 103, Type: market.Deletion, OrderID: 2, Size: 20, Price: bid, Side: market.Buy},
		{Seq: 5, Time: 103, Type: market.Execution, OrderID: 3, Size: 300, Price: bid, Side: market.Buy},
		{Seq: 6, Time: 104, Type: market.Execution, OrderID: 1, Size: 10, Price: bid, Side: market.Buy},
		{Seq: 7, Time: 106, Type: market.Execution, OrderID: 1, Size: 25, Price: bid, Side: market.Buy},
		{Seq: 8, Time: 108, Type: market.Submission, OrderID: 4, Size: 30, Price: bid, Side: market.Buy},
	}
	return in
}

func TestRun_BookReportsFIFOAfterActivationWithoutLookahead_NFR04(t *testing.T) {
	// Arrange
	in := orderHistory()
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 1, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 30},
	}}

	// Act
	r, err := engine.Run(context.Background(), in, l3queue.New(), algo)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Book) != 8 {
		t.Fatalf("got %d book frames, want 8", len(r.Book))
	}
	if first := r.Book[0]; first.Time != 100 || first.Bids[0].Qty != 330 || len(first.Orders) != 0 {
		t.Errorf("initial frame = %+v, want warm-up only", first)
	}
	if decision := r.Book[1]; len(decision.Orders) != 0 || decision.Bids[0].Qty != 320 {
		t.Errorf("decision frame = %+v, order should still be pending", decision)
	}
	want := engine.BookFrame{
		Time: 102,
		Bids: []engine.BookLevel{{Price: bid, Qty: 355}},
		Asks: []engine.BookLevel{{Price: ask, Qty: 500}},
		Orders: []engine.BookOrder{{
			ID: 1, Side: "buy", Price: bid, Qty: 30, Visible: true,
			Ahead: 320, Anonymous: 300, Behind: 35,
			Entries: []engine.BookEntry{{Qty: 300}, {ID: 2, Qty: 20}, {ID: 1, Qty: 35, Behind: true}},
		}},
	}
	if diff := cmp.Diff(want, r.Book[2]); diff != "" {
		t.Errorf("frame after both events at 102 (-want +got):\n%s", diff)
	}
	if f := r.Book[3]; f.Fills != 0 || f.Orders[0].Ahead != 0 || f.Orders[0].Behind != 35 {
		t.Errorf("frame after deletion and execution = %+v", f)
	}
	for _, f := range r.Book[4:6] {
		if f.Position != 10 || f.Fills != 1 || f.LastFill.Qty != 10 || f.Orders[0].Qty != 20 || f.Orders[0].Behind != 25 {
			t.Errorf("partial fill = %+v", f)
		}
	}
	last := r.Book[7]
	fill := &engine.BookFill{ID: 1, Time: 106, Side: "buy", Price: bid, Qty: 20}
	if last.Fills != 2 || last.Position != 30 || len(last.Orders)+len(last.Bids) != 0 || !cmp.Equal(fill, last.LastFill) {
		t.Errorf("final frame = %+v, want completed order, empty bids and fill %+v", last, fill)
	}
}

func TestRun_BookDistinguishesEmptyPriceAndUnknownDepth(t *testing.T) {
	// Arrange
	in := markedHistory()
	in.Window.End = 102
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 0, Side: market.Sell, Kind: market.Limit, Price: ask + market.Tick, Qty: 20},
		{Seq: 0, Side: market.Buy, Kind: market.Limit, Price: bid + 1, Qty: 15},
	}}

	// Act
	r, err := engine.Run(context.Background(), in, l3queue.New(), algo)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.BookOrder{
		{ID: 1, Side: "sell", Price: ask + market.Tick, Qty: 20},
		{ID: 2, Side: "buy", Price: bid + 1, Qty: 15, Visible: true},
	}
	if diff := cmp.Diff(want, r.Book[2].Orders); diff != "" {
		t.Errorf("known depth (-want +got):\n%s", diff)
	}
}

func TestRun_BookShowsHaltAndCancellation(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Window = engine.Window{Start: 100, End: 102}
	in.Events[1] = market.Event{Seq: 1, Time: 101, Type: market.Halt, Price: -1}
	in.Events[2] = market.Event{Seq: 2, Time: 102, Type: market.Halt, Price: market.TradingResumed}
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 0, Side: market.Sell, Kind: market.Limit, Price: ask, Qty: 20},
		{Seq: 1, Cancel: 1},
	}}

	// Act
	r, err := engine.Run(context.Background(), in, l3queue.New(), algo)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !r.Book[1].Halted || r.Book[1].Orders[0].Ahead != 500 || r.Book[2].Halted || len(r.Book[2].Orders) != 0 {
		t.Errorf("halt and resume = %+v", r.Book)
	}
}

func TestRun_BookAtSingleInstantShowsLastMarketFillAndTruncatesLadder(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Window = engine.Window{Start: 100, End: 100}
	in.Events[1].Time = 100
	for i := market.Price(1); i <= 12; i++ {
		in.Initial.Asks = append(in.Initial.Asks, market.Level{Price: ask + i*market.Tick, Qty: 30})
	}
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 0, Side: market.Buy, Kind: market.Market, Qty: 540},
	}}

	// Act
	r, err := engine.Run(context.Background(), in, l3queue.New(), algo)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Book) != 1 {
		t.Fatalf("got %d frames for a single instant", len(r.Book))
	}
	f := r.Book[0]
	if len(f.Asks) != 10 || f.Asks[0].Qty != 500 || f.Asks[9].Price != ask+9*market.Tick {
		t.Errorf("historical asks after market order = %+v, want 10 unchanged levels", f.Asks)
	}
	want := &engine.BookFill{ID: 1, Side: "buy", Price: ask + 2*market.Tick, Qty: 10, Time: 100}
	if f.Fills != 3 || f.Position != 540 || len(f.Orders) != 0 || !cmp.Equal(f.LastFill, want) {
		t.Errorf("market fill = %+v, expected final fill %+v", f, want)
	}
}

func TestRun_BookTracksIndependentPriorityForTwoOrdersAtSamePrice(t *testing.T) {
	// Arrange
	in := orderHistory()
	in.Window.End = 102
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 1, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 10},
		{Seq: 2, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 25},
	}}

	// Act
	r, err := engine.Run(context.Background(), in, l3queue.New(), algo)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	orders := r.Book[2].Orders
	if len(orders) != 2 || orders[0].Ahead != 320 || orders[0].Behind != 35 || orders[1].Ahead != 355 || orders[1].Behind != 0 {
		t.Errorf("individual exchange priorities = %+v, want 320/35 and 355/0", orders)
	}
}

func TestRun_BookOmitsLongQueuesButCountsEveryOrder(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Window = engine.Window{Start: 100, End: 101}
	in.Events = make([]market.Event, 256)
	for i := range in.Events {
		in.Events[i] = market.Event{
			Seq: i, Time: 100, Type: market.Submission, OrderID: market.OrderID(i + 1), Size: 2, Price: bid, Side: market.Buy,
		}
	}
	in.Events[255].Time = 101
	algo := &strategytest.Scripted{Actions: []strategytest.Action{{Seq: 127, Side: market.Buy, Price: bid, Qty: 50}}}

	// Act
	r, err := engine.Run(context.Background(), in, l3queue.New(), algo)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	first := r.Book[0].Orders[0]
	if first.Aggregated || len(first.Entries) != 256 || first.Behind != 254 {
		t.Errorf("at limit: aggregated = %v, %d entries, %d behind", first.Aggregated, len(first.Entries), first.Behind)
	}
	want := engine.BookOrder{
		ID: 1, Side: "buy", Price: bid, Qty: 50, Visible: true, Aggregated: true, Ahead: 556, Behind: 256, Anonymous: 300,
	}
	if diff := cmp.Diff(want, r.Book[1].Orders[0]); diff != "" {
		t.Errorf("aggregated queue (-want +got):\n%s", diff)
	}
}

func TestBookOrder_ExchangeIDsPreservePrecisionInJSON(t *testing.T) {
	// Arrange
	order := engine.BookOrder{ID: 1, Entries: []engine.BookEntry{{ID: 9007199254740993, Qty: 10}}}

	// Act
	raw, err := json.Marshal(order)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		ID      int
		Entries []struct{ ID string }
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ID != 1 || len(decoded.Entries) != 1 || decoded.Entries[0].ID != "9007199254740993" {
		t.Errorf("unexpected identifiers in %s", raw)
	}
}

func TestRunAll_OnlyBaselineRecordsBookAtEachEquitySample(t *testing.T) {
	// Arrange
	in := syntheticHistory(t)

	// Act
	results := runAll(t, in, makerFactory(t))

	// Assert
	for i := range results {
		r := &results[i]
		if r.Model != engine.Baseline {
			if r.Book != nil {
				t.Errorf("unexpected book on model %s", r.Model)
			}
			continue
		}
		if len(r.Book) != len(r.Curve) {
			t.Fatalf("got %d book frames for %d samples", len(r.Book), len(r.Curve))
		}
		for j := range r.Book {
			f := &r.Book[j]
			if f.Time != r.Curve[j].Time || (f.LastFill != nil && f.LastFill.Time > f.Time) {
				t.Errorf("frame %d out of sync at %d", j, f.Time)
			}
			if f.Bids == nil || f.Asks == nil || f.Orders == nil || len(f.Bids) > 10 || len(f.Asks) > 10 {
				t.Errorf("frame %d missing arrays or unbounded depth", j)
			}
		}
		if last := r.Book[len(r.Book)-1]; last.Fills != r.Metrics.Trades || last.Position != r.Metrics.Position {
			t.Errorf("final frame = %+v, metrics = %+v", last, r.Metrics)
		}
	}
}
