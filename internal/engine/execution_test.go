package engine_test

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/exec/exectest"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
	"github.com/Victor3563/Fillcheck/internal/strategy/strategytest"
)

func TestRunAll_AggressiveOrderCannotReachDisplacedLevel(t *testing.T) {
	// Arrange
	const base = "../lobster/testdata/TEST_2012-06-21_34200000_57600000_"
	ds, err := lobster.Load(base+"message_2.csv", base+"orderbook_2.csv")
	if err != nil {
		t.Fatal(err)
	}
	in := engine.Input{
		Events: ds.Events, Snapshots: ds.Snapshots, Initial: ds.InitialDepth(), Levels: ds.Levels,
		Window: engine.Window{Start: ds.Events[5].Time, End: ds.Events[6].Time},
	}
	factory := func() (strategy.Strategy, error) {
		return &strategytest.Scripted{Actions: []strategytest.Action{
			{Seq: 5, Kind: market.Market, Side: market.Buy, Qty: 500},
		}}, nil
	}

	// Act
	results := runAll(t, in, factory)

	// Assert
	for _, result := range results {
		wantQty, wantFills := market.Qty(70+300), 2
		if result.Model == "eventprice" || result.Model == "slippage" {
			wantQty, wantFills = 500, 1
		}
		if result.Metrics.Volume != wantQty || result.Metrics.Trades != wantFills {
			t.Errorf("%s filled %d in %d trades, want %d in %d",
				result.Model, result.Metrics.Volume, result.Metrics.Trades, wantQty, wantFills)
		}
	}
}

func TestRunAll_HaltBeforeWindowAndAuction(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Events[0] = market.Event{Seq: 0, Time: 100, Type: market.Halt, Price: -1}
	in.Window.Start = 101
	in.Events[3] = market.Event{Seq: 3, Time: 103, Type: market.Halt, Price: market.TradingResumed}
	in.Events[4] = market.Event{Seq: 4, Time: 104, Type: market.Cross, Side: market.Sell, Price: ask, Size: 80}
	factory := func() (strategy.Strategy, error) {
		return &strategytest.Scripted{Actions: []strategytest.Action{
			{Seq: 1, Kind: market.Market, Side: market.Sell, Qty: 10},
			{Seq: 2, Kind: market.Market, Side: market.Sell, Qty: 20},
			{Seq: 3, Kind: market.Market, Side: market.Sell, Qty: 30},
			{Seq: 4, Kind: market.Market, Side: market.Sell, Qty: 40},
		}}, nil
	}

	// Act
	results := runAll(t, in, factory)

	// Assert
	for _, r := range results {
		if r.Orders != 4 || r.Metrics.Volume != 40 || r.Metrics.Trades != 1 {
			t.Errorf("%s got %d orders and %+v, want 4 orders and one 40-share sale", r.Model, r.Orders, r.Metrics)
		}
	}
}

func TestRun_MakerOrdersAndCancelsBeforeCut_TC10(t *testing.T) {
	// Arrange
	const bestAsk = ask + 10*market.Tick
	input := func(lastBid market.Price) engine.Input {
		in := tinyHistory()
		in.Events = in.Events[:4]
		in.Levels = 1
		in.Initial.Asks[0].Price = bestAsk
		for i, price := range []market.Price{bid + market.Tick, bid + 2*market.Tick, lastBid, lastBid + market.Tick} {
			in.Events[i].Price = price
			in.Snapshots = append(in.Snapshots, market.Depth{
				Bids: []market.Level{{Price: price, Qty: 10}}, Asks: in.Initial.Asks,
			})
		}
		return in
	}
	maker := makerFactory(t)
	record := func(in engine.Input) *exectest.Recorder {
		algo, err := maker()
		if err != nil {
			t.Fatal(err)
		}
		model := &exectest.Recorder{}
		if _, err := engine.Run(context.Background(), in, model, algo); err != nil {
			t.Fatal(err)
		}
		return model
	}

	// Act
	first := record(input(bid + 3*market.Tick))
	changed := record(input(bid + 5*market.Tick))

	// Assert
	wantPrefix := []exectest.Activation{
		{Order: exectest.LimitBuy(1, bid+market.Tick, 100), FirstSeq: 1},
		{Order: exectest.LimitSell(2, bestAsk, 100), FirstSeq: 1},
		{Order: exectest.LimitBuy(3, bid+2*market.Tick, 100), FirstSeq: 2},
	}
	for _, model := range []*exectest.Recorder{first, changed} {
		if len(model.Activations) != 4 {
			t.Fatalf("got %d activations, want 4", len(model.Activations))
		}
		if diff := cmp.Diff(wantPrefix, model.Activations[:3]); diff != "" {
			t.Errorf("orders decided through event 1 differ (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]market.OrderID{1, 3}, model.Cancels); diff != "" {
			t.Errorf("unexpected cancellations (-want +got):\n%s", diff)
		}
	}
	if first.Activations[3] == changed.Activations[3] {
		t.Error("changed bid on event 2 did not change the maker's next order")
	}
}
