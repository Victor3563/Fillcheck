package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/exec/eventprice"
	"github.com/Victor3563/Fillcheck/internal/exec/exectest"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
	"github.com/Victor3563/Fillcheck/internal/strategy/strategytest"
	"github.com/Victor3563/Fillcheck/internal/synth"
)

const (
	bid market.Price = 1_000_000
	ask market.Price = 1_000_100
)

func tinyHistory() engine.Input {
	events := make([]market.Event, 10)
	for i := range events {
		events[i] = market.Event{
			Seq: i, Time: market.Timestamp(100 + i), Type: market.Submission,
			OrderID: market.OrderID(1000 + i), Size: 10, Price: bid - market.Tick, Side: market.Buy,
		}
	}
	return engine.Input{
		Events: events,
		Initial: market.Depth{
			Bids: []market.Level{{Price: bid, Qty: 300}},
			Asks: []market.Level{{Price: ask, Qty: 500}},
		},
		Window: engine.Window{Start: 0, End: 1 << 50},
	}
}

func syntheticHistory(t *testing.T) engine.Input {
	t.Helper()
	opts := synth.DefaultOptions()
	opts.Duration = 3 * 60 * 1_000_000_000
	ds, name, err := synth.Generate(opts)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	return engine.Input{
		Events: ds.Events, Snapshots: ds.Snapshots, Levels: ds.Levels, Initial: ds.InitialDepth(),
		Window: engine.Window{Start: name.Start, End: name.End},
	}
}

func TestRun_OrderReachesEmulationOnNextEvent_FR02(t *testing.T) {
	// Arrange
	in := tinyHistory()
	model := &exectest.Recorder{}
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 4, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 25},
	}}

	// Act
	result, err := engine.Run(context.Background(), in, model, algo)

	// Assert
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	want := []exectest.Activation{{
		Order:    market.Order{ID: 1, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 25},
		FirstSeq: 5,
	}}
	if diff := cmp.Diff(want, model.Activations); diff != "" {
		t.Errorf("activations mismatch (-want +got):\n%s", diff)
	}
	if result.Orders != 1 {
		t.Errorf("Orders = %d, want 1", result.Orders)
	}
}

func TestRun_IdleStrategyPlacesNoOrders_FR02(t *testing.T) {
	// Arrange
	in := tinyHistory()
	model := &exectest.Recorder{}

	// Act
	result, err := engine.Run(context.Background(), in, model, &strategytest.Recorder{})

	// Assert
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(model.Activations) != 0 || result.Orders != 0 || result.Metrics.Trades != 0 {
		t.Errorf("activations = %d, orders = %d, trades = %d; want all zero",
			len(model.Activations), result.Orders, result.Metrics.Trades)
	}
}

func TestRun_MarketOrderFillsOnFollowingEventNotOnDecisionEvent_ADR0004(t *testing.T) {
	// Arrange
	in := tinyHistory()
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 2, Side: market.Buy, Kind: market.Market, Qty: 10},
	}}

	// Act
	result, err := engine.Run(context.Background(), in, eventprice.New(), algo)

	// Assert
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(algo.Fills) != 1 || algo.Fills[0].Seq != 3 || algo.Fills[0].Price != ask {
		t.Errorf("fills = %+v, want one at the ask on event 3", algo.Fills)
	}
	if result.Metrics.Position != 10 {
		t.Errorf("Position = %d, want 10", result.Metrics.Position)
	}
}

func TestRun_CancelledBeforeActivationNeverFills(t *testing.T) {
	// Arrange
	in := tinyHistory()
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 2, Side: market.Buy, Kind: market.Limit, Price: ask, Qty: 10},
		{Seq: 2, Cancel: 1},
	}}

	// Act
	result, err := engine.Run(context.Background(), in, eventprice.New(), algo)

	// Assert
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Metrics.Trades != 0 {
		t.Errorf("Trades = %d, want 0", result.Metrics.Trades)
	}
}

func TestRun_StrategySeesOnlyEventsInsideWindow(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Window = engine.Window{Start: 103, End: 106}
	rec := &strategytest.Recorder{}

	// Act
	_, err := engine.Run(context.Background(), in, eventprice.New(), rec)

	// Assert
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	seqs := make([]int, 0, len(rec.Observations))
	for _, o := range rec.Observations {
		seqs = append(seqs, o.Seq)
	}
	if diff := cmp.Diff([]int{3, 4, 5, 6}, seqs); diff != "" {
		t.Errorf("observed events mismatch (-want +got):\n%s", diff)
	}
}

func TestRun_InvalidOrderIsRejectedToStrategy(t *testing.T) {
	// Arrange
	in := tinyHistory()
	algo := &strategytest.Scripted{Actions: []strategytest.Action{
		{Seq: 1, Side: market.Buy, Kind: market.Limit, Price: bid, Qty: 0},
	}}

	// Act
	result, err := engine.Run(context.Background(), in, eventprice.New(), algo)

	// Assert
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(algo.Errors) != 1 || result.Orders != 0 {
		t.Errorf("strategy errors = %v, orders = %d; want one rejection and no orders", algo.Errors, result.Orders)
	}
}

func TestRun_NoLookahead_NFR04(t *testing.T) {
	// Arrange
	in := syntheticHistory(t)
	cut := len(in.Events) / 2
	changed := in
	changed.Events = append([]market.Event(nil), in.Events...)
	changed.Snapshots = nil
	in.Snapshots = nil
	for i := cut + 1; i < len(changed.Events); i++ {
		changed.Events[i].Time++
		if changed.Events[i].Type == market.HiddenExecution {
			changed.Events[i].Size *= 7
		}
	}
	original, altered := &strategytest.Recorder{}, &strategytest.Recorder{}

	// Act
	_, errOriginal := engine.Run(context.Background(), in, eventprice.New(), original)
	_, errAltered := engine.Run(context.Background(), changed, eventprice.New(), altered)

	// Assert
	if errOriginal != nil || errAltered != nil {
		t.Fatalf("Run() errors = %v, %v", errOriginal, errAltered)
	}
	if diff := cmp.Diff(original.Observations[:cut+1], altered.Observations[:cut+1]); diff != "" {
		t.Errorf("observations up to the cut differ (-original +altered):\n%s", diff)
	}
	if cmp.Equal(original.Observations, altered.Observations) {
		t.Error("observations after the cut are identical; the alteration proves nothing")
	}
}

type panicking struct{ strategytest.Recorder }

func (p *panicking) OnEvent(strategy.MarketView, market.Event, strategy.OrderSink) {
	panic("division by zero")
}

func TestRun_StrategyPanic_BecomesError(t *testing.T) {
	// Arrange
	in := tinyHistory()

	// Act
	_, err := engine.Run(context.Background(), in, eventprice.New(), &panicking{})

	// Assert
	if !errors.Is(err, engine.ErrStrategyPanic) || !strings.Contains(err.Error(), "event 0") {
		t.Errorf("Run() error = %v, want ErrStrategyPanic at event 0", err)
	}
}

func TestRun_CancelledContext_Stops(t *testing.T) {
	// Arrange
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Act
	_, err := engine.Run(ctx, tinyHistory(), eventprice.New(), &strategytest.Recorder{})

	// Assert
	if err == nil {
		t.Error("Run() error = nil, want context cancellation")
	}
}

var _ strategy.Strategy = (*strategytest.Recorder)(nil)
