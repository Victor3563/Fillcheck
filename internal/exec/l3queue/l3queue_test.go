package l3queue_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/exectest"
	"github.com/Victor3563/Fillcheck/internal/exec/l3queue"
	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestL3Queue_Contract(t *testing.T) {
	exectest.RunContract(t, exectest.Contract{New: func() exec.Model { return l3queue.New() }})
}

const (
	first  market.OrderID = 1
	second market.OrderID = 2
	later  market.OrderID = 3
)

func bookWithTwoBids(t *testing.T) *book.Book {
	t.Helper()
	b := book.New()
	for _, ev := range []market.Event{
		exectest.Msg{Type: market.Submission, ID: first, Side: market.Buy, Price: exectest.Bid, Qty: 100}.At(0),
		exectest.Msg{Type: market.Submission, ID: second, Side: market.Buy, Price: exectest.Bid, Qty: 200}.At(0),
		exectest.Msg{Type: market.Submission, ID: 50, Side: market.Sell, Price: exectest.Ask, Qty: 500}.At(0),
	} {
		if err := b.Apply(ev); err != nil {
			t.Fatalf("Apply() error = %v", err)
		}
	}
	return b
}

func TestL3Queue_Passive(t *testing.T) {
	tests := []struct {
		name   string
		events []market.Event
		want   market.Qty
	}{
		{
			name:   "execution of an order ahead only moves the queue",
			events: []market.Event{exectest.SellHitsBid(1, first, exectest.Bid, 100)},
			want:   0,
		},
		{
			name: "execution of an order that joined later fills us first",
			events: []market.Event{
				exectest.Msg{Type: market.Submission, ID: later, Side: market.Buy, Price: exectest.Bid, Qty: 80}.At(1),
				exectest.SellHitsBid(2, later, exectest.Bid, 60),
			},
			want: 60,
		},
		{
			name: "cancellations ahead do not fill by themselves",
			events: []market.Event{
				exectest.Msg{Type: market.Deletion, ID: first, Side: market.Buy, Price: exectest.Bid, Qty: 100}.At(1),
				exectest.Msg{Type: market.Cancellation, ID: second, Side: market.Buy, Price: exectest.Bid, Qty: 150}.At(2),
			},
			want: 0,
		},
		{
			name: "hidden execution at our price leaves the queue alone",
			events: []market.Event{
				exectest.Msg{Type: market.HiddenExecution, ID: 77, Side: market.Buy, Price: exectest.Bid, Qty: 500}.At(1),
			},
			want: 0,
		},
		{
			name: "hidden execution through our price fills",
			events: []market.Event{
				exectest.Msg{Type: market.HiddenExecution, ID: 77, Side: market.Buy, Price: exectest.Below, Qty: 40}.At(1),
			},
			want: 40,
		},
		{
			name:   "trade through our price fills",
			events: []market.Event{exectest.SellHitsBid(1, 77, exectest.Below, 30)},
			want:   30,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			m := l3queue.New()
			b := bookWithTwoBids(t)
			exectest.MustActivate(t, m, exectest.LimitBuy(100, exectest.Bid, 100), b)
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

func TestL3Queue_CancellationsAheadLetLaterExecutionsReachUs(t *testing.T) {
	// Arrange
	m := l3queue.New()
	b := bookWithTwoBids(t)
	exectest.MustActivate(t, m, exectest.LimitBuy(100, exectest.Bid, 100), b)
	m.OnEvent(exectest.Msg{Type: market.Deletion, ID: first, Side: market.Buy, Price: exectest.Bid, Qty: 100}.At(1), b)
	m.OnEvent(exectest.Msg{Type: market.Deletion, ID: second, Side: market.Buy, Price: exectest.Bid, Qty: 200}.At(2), b)
	m.OnEvent(exectest.Msg{Type: market.Submission, ID: later, Side: market.Buy, Price: exectest.Bid, Qty: 50}.At(3), b)

	// Act
	fills := m.OnEvent(exectest.SellHitsBid(4, later, exectest.Bid, 50), b)

	// Assert
	if got := exectest.TotalQty(fills); got != 50 {
		t.Errorf("filled %d, want 50", got)
	}
}

func TestL3Queue_ExecutionsOfUnknownOrdersAheadNeverFillUs(t *testing.T) {
	// Arrange
	m := l3queue.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, exectest.LimitBuy(100, exectest.Bid, 100), b)
	m.OnEvent(exectest.Msg{Type: market.Deletion, ID: 5, Side: market.Buy, Price: exectest.Bid, Qty: 300}.At(1), b)

	// Act
	fills := m.OnEvent(exectest.SellHitsBid(2, 6, exectest.Bid, 500), b)

	// Assert
	if len(fills) != 0 {
		t.Errorf("fills = %+v, want none", fills)
	}
}

func TestL3Queue_DeletedOrderBehindNoLongerFillsUs(t *testing.T) {
	// Arrange
	m := l3queue.New()
	b := bookWithTwoBids(t)
	exectest.MustActivate(t, m, exectest.LimitBuy(100, exectest.Bid, 100), b)
	m.OnEvent(exectest.Msg{Type: market.Submission, ID: later, Side: market.Buy, Price: exectest.Bid, Qty: 80}.At(1), b)
	m.OnEvent(exectest.Msg{Type: market.Deletion, ID: later, Side: market.Buy, Price: exectest.Bid, Qty: 80}.At(2), b)

	// Act
	fills := m.OnEvent(exectest.SellHitsBid(3, later, exectest.Bid, 80), b)

	// Assert
	if len(fills) != 0 {
		t.Errorf("fills = %+v, want none", fills)
	}
}

func TestL3Queue_QuotationOnlyPeriodPreservesPriority(t *testing.T) {
	// Arrange
	m := l3queue.New()
	b := book.FromDepth(market.Depth{Asks: []market.Level{{Price: exectest.Ask, Qty: 60}}})
	exectest.MustActivate(t, m, exectest.LimitBuy(100, exectest.Below, 25), b)
	events := []market.Event{
		{Type: market.Halt, Price: -1},
		{Type: market.Halt, Price: 0},
		exectest.Msg{Type: market.Submission, ID: later, Side: market.Buy, Price: exectest.Below, Qty: 50}.At(2),
		{Type: market.Halt, Price: market.TradingResumed},
		exectest.SellHitsBid(4, later, exectest.Below, 10),
	}
	var fills []market.Fill

	// Act
	for _, ev := range events {
		if err := b.Apply(ev); err != nil {
			t.Fatal(err)
		}
		fills = append(fills, m.OnEvent(ev, b)...)
	}

	// Assert
	if len(fills) != 1 || fills[0].Seq != 4 || fills[0].Qty != 10 {
		t.Errorf("fills = %+v, want 10 shares after trading resumes", fills)
	}
}

func TestL3Queue_NewSellThroughOurBidFillsUs(t *testing.T) {
	// Arrange
	m := l3queue.New()
	b := bookWithTwoBids(t)
	exectest.MustActivate(t, m, exectest.LimitBuy(100, exectest.Bid, 100), b)

	// Act
	fills := m.OnEvent(exectest.Msg{Type: market.Submission, ID: 60, Side: market.Sell, Price: exectest.Below, Qty: 70}.At(1), b)

	// Assert
	want := []market.Fill{{OrderID: 100, Side: market.Buy, Price: exectest.Bid, Qty: 70, Time: 1, Seq: 1}}
	if diff := cmp.Diff(want, fills); diff != "" {
		t.Errorf("fills mismatch (-want +got):\n%s", diff)
	}
}

func TestL3Queue_AggressiveRemainderRestsAndWaitsForOrdersBehind(t *testing.T) {
	// Arrange
	m := l3queue.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, exectest.LimitBuy(100, exectest.Ask, 600), b)
	taken := exectest.TotalQty(m.OnEvent(exectest.Quiet(0), b))
	m.OnEvent(exectest.Msg{Type: market.Submission, ID: later, Side: market.Buy, Price: exectest.Ask, Qty: 50}.At(1), b)

	// Act
	fills := m.OnEvent(exectest.Msg{Type: market.Execution, ID: later, Side: market.Buy, Price: exectest.Ask, Qty: 50}.At(2), b)

	// Assert
	if taken != 500 {
		t.Errorf("aggressive part filled %d, want the visible 500", taken)
	}
	if got := exectest.TotalQty(fills); got != 50 {
		t.Errorf("passive remainder filled %d, want 50", got)
	}
}

func TestL3Queue_TraceReadsOnlyLiveMatchingState(t *testing.T) {
	// Arrange
	m := l3queue.New()
	b := exectest.Book()
	exectest.MustActivate(t, m, exectest.LimitBuy(100, exectest.Ask, 600), b)
	exectest.MustActivate(t, m, exectest.LimitBuy(200, exectest.Bid, 25), b)
	if !m.IsTaking(100, b) || m.IsTaking(200, b) || m.IsTaking(300, b) {
		t.Fatal("only 100 should take on this event")
	}

	// Act
	fills := m.OnEvent(exectest.Msg{Type: market.Submission, Side: market.Buy, Price: exectest.Bid, ID: later, Qty: 10}.At(1), b)

	// Assert
	if exectest.TotalQty(fills) != 500 || m.IsTaking(100, b) {
		t.Errorf("resting remainder should no longer take: %+v", fills)
	}
	if !m.IsBehind(200, later) || m.IsBehind(100, later) || m.IsBehind(300, later) || m.IsBehind(200, market.AnonymousOrderID) {
		t.Error("wrong priority for later or anonymous order")
	}
}
