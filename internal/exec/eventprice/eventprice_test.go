package eventprice_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/eventprice"
	"github.com/Victor3563/Fillcheck/internal/exec/exectest"
	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestEventPrice_Contract(t *testing.T) {
	exectest.RunContract(t, exectest.Contract{New: eventprice.New})
}

func TestEventPrice_PassiveBuyFillsInFullOnAnyTradeAtLimit(t *testing.T) {
	// Arrange
	m := eventprice.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Bid, 100), b)

	// Act
	fills := m.OnEvent(exectest.SellHitsBid(5, 9, exectest.Bid, 10), b)

	// Assert
	want := []market.Fill{{OrderID: 1, Side: market.Buy, Price: exectest.Bid, Qty: 100, Time: 5, Seq: 5}}
	if diff := cmp.Diff(want, fills); diff != "" {
		t.Errorf("fills mismatch (-want +got):\n%s", diff)
	}
}

func TestEventPrice_PassiveBuyFillsAtLimitWhenAskReachesIt(t *testing.T) {
	// Arrange
	m := eventprice.New()
	exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Bid, 100), exectest.Book())
	m.OnEvent(exectest.Quiet(0), exectest.Book())
	touched := book.FromDepth(market.Depth{Asks: []market.Level{{Price: exectest.Below, Qty: 1}}})

	// Act
	fills := m.OnEvent(exectest.Quiet(1), touched)

	// Assert
	if len(fills) != 1 || fills[0].Price != exectest.Bid || fills[0].Qty != 100 {
		t.Errorf("fills = %+v, want 100 at the limit %d", fills, exectest.Bid)
	}
}

func TestEventPrice_AggressiveBuyFillsInFullAtBestAskIgnoringVolume(t *testing.T) {
	// Arrange
	m := eventprice.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Ask+market.Tick, 10_000), b)

	// Act
	fills := m.OnEvent(exectest.Quiet(0), b)

	// Assert
	if len(fills) != 1 || fills[0].Price != exectest.Ask || fills[0].Qty != 10_000 {
		t.Errorf("fills = %+v, want 10000 at best ask %d", fills, exectest.Ask)
	}
}

func TestEventPrice_TradeOnOppositeSideDoesNotFillPassiveBuy(t *testing.T) {
	// Arrange
	m := eventprice.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Bid, 100), b)

	// Act
	fills := m.OnEvent(exectest.BuyLiftsAsk(0, 9, exectest.Ask, 500), b)

	// Assert
	if len(fills) != 0 {
		t.Errorf("fills = %+v, want none", fills)
	}
}

func TestEventPrice_MarketOrderFillsAtBestOpposite(t *testing.T) {
	// Arrange
	m := eventprice.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, market.Order{ID: 1, Side: market.Sell, Kind: market.Market, Qty: 50}, b)

	// Act
	fills := m.OnEvent(exectest.Quiet(0), b)

	// Assert
	if len(fills) != 1 || fills[0].Price != exectest.Bid || fills[0].Qty != 50 {
		t.Errorf("fills = %+v, want 50 at best bid", fills)
	}
}

func TestEventPrice_PassiveBuyFillsInFull(t *testing.T) {
	tests := []struct {
		name string
		ev   market.Event
	}{
		{name: "trade through the limit", ev: exectest.SellHitsBid(1, 9, exectest.Below, 10)},
		{name: "new sell priced through the limit", ev: exectest.Msg{Type: market.Submission, ID: 9, Side: market.Sell, Price: exectest.Below, Qty: 10}.At(1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			m := eventprice.New()
			b := exectest.Book()
			exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Bid, 100), b)

			// Act
			fills := m.OnEvent(tt.ev, b)

			// Assert
			if len(fills) != 1 || fills[0].Price != exectest.Bid || fills[0].Qty != 100 {
				t.Errorf("fills = %+v, want 100 at the limit %d", fills, exectest.Bid)
			}
		})
	}
}

var _ exec.Model = eventprice.New()
