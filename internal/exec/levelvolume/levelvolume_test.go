package levelvolume_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/exectest"
	"github.com/Victor3563/Fillcheck/internal/exec/levelvolume"
	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestLevelVolume_Contract(t *testing.T) {
	exectest.RunContract(t, exectest.Contract{New: func() exec.Model { return levelvolume.New() }})
}

func TestLevelVolume_PassiveFills(t *testing.T) {
	tests := []struct {
		name  string
		event market.Event
		want  market.Qty
	}{
		{name: "trade at limit fills its volume", event: exectest.SellHitsBid(0, 9, exectest.Bid, 30), want: 30},
		{name: "trade through limit fills its volume", event: exectest.SellHitsBid(0, 9, exectest.Below, 40), want: 40},
		{name: "trade larger than order fills the order", event: exectest.SellHitsBid(0, 9, exectest.Bid, 500), want: 100},
		{name: "trade on the other side does not fill", event: exectest.BuyLiftsAsk(0, 9, exectest.Ask, 500), want: 0},
		{name: "hidden execution at limit fills", event: exectest.Msg{Type: market.HiddenExecution, ID: 9, Side: market.Buy, Price: exectest.Bid, Qty: 20}.At(0), want: 20},
		{name: "sell order priced through our bid fills", event: exectest.Msg{Type: market.Submission, ID: 9, Side: market.Sell, Price: exectest.Bid, Qty: 25}.At(0), want: 25},
		{name: "cancellation at our level does not fill", event: exectest.Msg{Type: market.Deletion, ID: 9, Side: market.Buy, Price: exectest.Bid, Qty: 300}.At(0), want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			m := levelvolume.New()
			b := exectest.Book()
			exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Bid, 100), b)

			// Act
			fills := m.OnEvent(tt.event, b)

			// Assert
			if got := exectest.TotalQty(fills); got != tt.want {
				t.Errorf("filled %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLevelVolume_AggressiveBuySweepsLevelsUpToLimit(t *testing.T) {
	// Arrange
	m := levelvolume.New()
	b := book.FromDepth(market.Depth{Asks: []market.Level{
		{Price: exectest.Ask, Qty: 500},
		{Price: exectest.Ask + market.Tick, Qty: 300},
		{Price: exectest.Ask + 2*market.Tick, Qty: 900},
	}})
	exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Ask+market.Tick, 1_000), b)

	// Act
	fills := m.OnEvent(exectest.Quiet(0), b)

	// Assert
	want := []market.Fill{
		{OrderID: 1, Side: market.Buy, Price: exectest.Ask, Qty: 500},
		{OrderID: 1, Side: market.Buy, Price: exectest.Ask + market.Tick, Qty: 300},
	}
	if diff := cmp.Diff(want, fills); diff != "" {
		t.Errorf("fills mismatch (-want +got):\n%s", diff)
	}
	if open := m.OpenOrders(); len(open) != 1 || open[0].Qty != 200 {
		t.Errorf("OpenOrders() = %+v, want remainder of 200 resting", open)
	}
}

func TestLevelVolume_MarketOrderRemainderExpires(t *testing.T) {
	// Arrange
	m := levelvolume.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, market.Order{ID: 1, Side: market.Buy, Kind: market.Market, Qty: 800}, b)

	// Act
	fills := m.OnEvent(exectest.Quiet(0), b)

	// Assert
	if got := exectest.TotalQty(fills); got != 500 {
		t.Errorf("filled %d, want 500 available at the ask", got)
	}
	if open := m.OpenOrders(); len(open) != 0 {
		t.Errorf("OpenOrders() = %+v, want none", open)
	}
}
