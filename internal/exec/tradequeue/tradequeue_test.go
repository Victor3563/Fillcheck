package tradequeue_test

import (
	"testing"

	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/exectest"
	"github.com/Victor3563/Fillcheck/internal/exec/tradequeue"
	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestTradeQueue_Contract(t *testing.T) {
	exectest.RunContract(t, exectest.Contract{New: func() exec.Model { return tradequeue.New() }})
}

func TestTradeQueue_Passive(t *testing.T) {
	tests := []struct {
		name   string
		events []market.Event
		want   market.Qty
	}{
		{
			name:   "trades smaller than the queue ahead do not fill",
			events: []market.Event{exectest.SellHitsBid(0, 9, exectest.Bid, 250)},
			want:   0,
		},
		{
			name: "volume beyond the queue ahead fills",
			events: []market.Event{
				exectest.SellHitsBid(0, 9, exectest.Bid, 250),
				exectest.SellHitsBid(1, 9, exectest.Bid, 120),
			},
			want: 70,
		},
		{
			name: "cancellations do not move the queue",
			events: []market.Event{
				exectest.Msg{Type: market.Deletion, ID: 9, Side: market.Buy, Price: exectest.Bid, Qty: 300}.At(0),
				exectest.SellHitsBid(1, 9, exectest.Bid, 250),
			},
			want: 0,
		},
		{
			name:   "trade through the limit fills regardless of the queue",
			events: []market.Event{exectest.SellHitsBid(0, 9, exectest.Below, 40)},
			want:   40,
		},
		{
			name:   "sell order priced through our bid fills",
			events: []market.Event{exectest.Msg{Type: market.Submission, ID: 9, Side: market.Sell, Price: exectest.Bid, Qty: 25}.At(0)},
			want:   25,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			m := tradequeue.New()
			b := exectest.Book()
			exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Bid, 100), b)
			var fills []market.Fill

			// Act
			for _, ev := range tt.events {
				fills = append(fills, m.OnEvent(ev, b)...)
			}

			// Assert
			if got := exectest.TotalQty(fills); got != tt.want {
				t.Errorf("filled %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTradeQueue_EmptyLevel_FirstTradeFills(t *testing.T) {
	// Arrange
	m := tradequeue.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, exectest.LimitBuy(1, exectest.Below, 100), b)

	// Act
	fills := m.OnEvent(exectest.SellHitsBid(0, 9, exectest.Below, 30), b)

	// Assert
	if got := exectest.TotalQty(fills); got != 30 {
		t.Errorf("filled %d, want 30", got)
	}
}
