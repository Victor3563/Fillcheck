package book_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	bid100 market.Price = 1_000_000
	bid99  market.Price = 999_900
	ask101 market.Price = 1_000_100
	ask102 market.Price = 1_000_200
)

func TestBook_ReplayMatchesOrderbookFileOnEveryRow(t *testing.T) {
	// Arrange
	ds, err := lobster.Load(
		"../lobster/testdata/TEST_2012-06-21_34200000_57600000_message_2.csv",
		"../lobster/testdata/TEST_2012-06-21_34200000_57600000_orderbook_2.csv",
	)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	b := book.FromDepth(ds.InitialDepth())

	for i, ev := range ds.Events {
		// Act
		err := b.Apply(ev)

		// Assert
		if err != nil {
			t.Fatalf("Apply(event %d) error = %v", i, err)
		}
		if diff := cmp.Diff(ds.Snapshots[i], b.Depth(ds.Levels)); diff != "" {
			t.Fatalf("book after event %d (%s) differs from orderbook row (-want +got):\n%s", i, ev.Type, diff)
		}
	}
}

func TestBook_SubmissionJoinsTailOfQueue(t *testing.T) {
	// Arrange
	b := book.FromDepth(market.Depth{Bids: []market.Level{{Price: bid100, Qty: 300}}})

	// Act
	mustApply(t, b, submit(11, market.Buy, bid100, 100))

	// Assert
	want := []book.QueueEntry{{OrderID: market.AnonymousOrderID, Qty: 300}, {OrderID: 11, Qty: 100}}
	if diff := cmp.Diff(want, b.Queue(market.Buy, bid100)); diff != "" {
		t.Errorf("queue mismatch (-want +got):\n%s", diff)
	}
}

func TestBook_UnknownOrderConsumesAnonymousVolume(t *testing.T) {
	// Arrange
	b := book.FromDepth(market.Depth{Bids: []market.Level{{Price: bid100, Qty: 300}}})
	mustApply(t, b, submit(11, market.Buy, bid100, 100))

	// Act
	mustApply(t, b, market.Event{Type: market.Execution, OrderID: 5, Size: 120, Price: bid100, Side: market.Buy})

	// Assert
	want := []book.QueueEntry{{OrderID: market.AnonymousOrderID, Qty: 180}, {OrderID: 11, Qty: 100}}
	if diff := cmp.Diff(want, b.Queue(market.Buy, bid100)); diff != "" {
		t.Errorf("queue mismatch (-want +got):\n%s", diff)
	}
}

func TestBook_UnknownOrderOnUnknownLevelIsIgnored(t *testing.T) {
	// Arrange
	b := book.New()

	// Act
	err := b.Apply(market.Event{Type: market.Deletion, OrderID: 5, Size: 10, Price: bid100, Side: market.Buy})

	// Assert
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if _, ok := b.Best(market.Buy); ok {
		t.Error("Best(buy) found a level, want empty book")
	}
}

func TestBook_DeletionRemovesWholeOrderAndEmptyLevel(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(11, market.Sell, ask101, 100))
	mustApply(t, b, submit(12, market.Sell, ask102, 50))

	// Act
	mustApply(t, b, market.Event{Type: market.Deletion, OrderID: 11, Size: 1, Price: ask101, Side: market.Sell})

	// Assert
	best, _ := b.Best(market.Sell)
	if best != (market.Level{Price: ask102, Qty: 50}) {
		t.Errorf("Best(sell) = %+v, want 100.02 × 50", best)
	}
}

func TestBook_PartialCancellationKeepsPriority(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(11, market.Buy, bid100, 100))
	mustApply(t, b, submit(12, market.Buy, bid100, 100))

	// Act
	mustApply(t, b, market.Event{Type: market.Cancellation, OrderID: 11, Size: 60, Price: bid100, Side: market.Buy})

	// Assert
	want := []book.QueueEntry{{OrderID: 11, Qty: 40}, {OrderID: 12, Qty: 100}}
	if diff := cmp.Diff(want, b.Queue(market.Buy, bid100)); diff != "" {
		t.Errorf("queue mismatch (-want +got):\n%s", diff)
	}
}

func TestBook_DuplicateSubmission_ReturnsError(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(11, market.Buy, bid100, 100))

	// Act
	err := b.Apply(submit(11, market.Buy, bid99, 100))

	// Assert
	if !errors.Is(err, book.ErrDuplicateOrder) {
		t.Errorf("Apply() error = %v, want ErrDuplicateOrder", err)
	}
}

func TestBook_TradesWithoutBookChange(t *testing.T) {
	tests := []market.EventType{market.HiddenExecution, market.Cross, market.Halt}
	for _, typ := range tests {
		t.Run(typ.String(), func(t *testing.T) {
			// Arrange
			b := book.FromDepth(market.Depth{Bids: []market.Level{{Price: bid100, Qty: 300}}})

			// Act
			mustApply(t, b, market.Event{Type: typ, OrderID: 9, Size: 300, Price: bid100, Side: market.Buy})

			// Assert
			if got := b.LevelQty(market.Buy, bid100); got != 300 {
				t.Errorf("LevelQty = %d, want 300", got)
			}
		})
	}
}

func TestBook_LevelsAreSortedBestFirst(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(1, market.Buy, bid99, 10))
	mustApply(t, b, submit(2, market.Buy, bid100, 20))
	mustApply(t, b, submit(3, market.Sell, ask102, 30))
	mustApply(t, b, submit(4, market.Sell, ask101, 40))

	// Act
	got := b.Depth(0)

	// Assert
	want := market.Depth{
		Bids: []market.Level{{Price: bid100, Qty: 20}, {Price: bid99, Qty: 10}},
		Asks: []market.Level{{Price: ask101, Qty: 40}, {Price: ask102, Qty: 30}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("depth mismatch (-want +got):\n%s", diff)
	}
}

func TestBook_QueueReturnsCopy(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(1, market.Buy, bid100, 10))
	q := b.Queue(market.Buy, bid100)

	// Act
	q[0].Qty = 999

	// Assert
	if got := b.LevelQty(market.Buy, bid100); got != 10 {
		t.Errorf("LevelQty after mutating copy = %d, want 10", got)
	}
}

func TestMid(t *testing.T) {
	tests := []struct {
		name   string
		depth  market.Depth
		want   market.Price
		wantOK bool
	}{
		{
			name: "both sides",
			depth: market.Depth{
				Bids: []market.Level{{Price: bid100, Qty: 1}},
				Asks: []market.Level{{Price: ask101, Qty: 1}},
			},
			want: 1_000_050, wantOK: true,
		},
		{name: "one side", depth: market.Depth{Bids: []market.Level{{Price: bid100, Qty: 1}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := book.FromDepth(tt.depth)

			// Act
			got, ok := book.Mid(b)

			// Assert
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("Mid() = %d, %t; want %d, %t", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func submit(id market.OrderID, side market.Side, price market.Price, qty market.Qty) market.Event {
	return market.Event{Type: market.Submission, OrderID: id, Size: qty, Price: price, Side: side}
}

func mustApply(t *testing.T, b *book.Book, ev market.Event) {
	t.Helper()
	if err := b.Apply(ev); err != nil {
		t.Fatalf("Apply(%+v) error = %v", ev, err)
	}
}
