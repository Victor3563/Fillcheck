package book_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestReconcile_ConsistentBook_ChangesNothing(t *testing.T) {
	// Arrange
	depth := market.Depth{
		Bids: []market.Level{{Price: bid100, Qty: 300}},
		Asks: []market.Level{{Price: ask101, Qty: 200}},
	}
	b := book.FromDepth(depth)

	// Act
	corrected := b.Reconcile(depth, 1)

	// Assert
	if corrected != 0 {
		t.Errorf("Reconcile() = %d, want 0", corrected)
	}
}

func TestReconcile_LevelComingIntoView_GetsAnonymousVolumeAtFront(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(11, market.Buy, bid99, 50))
	snapshot := market.Depth{Bids: []market.Level{{Price: bid99, Qty: 80}}}

	// Act
	corrected := b.Reconcile(snapshot, 1)

	// Assert
	want := []book.QueueEntry{{OrderID: market.AnonymousOrderID, Qty: 30}, {OrderID: 11, Qty: 50}}
	if diff := cmp.Diff(want, b.Queue(market.Buy, bid99)); diff != "" {
		t.Errorf("queue mismatch (-want +got):\n%s", diff)
	}
	if corrected != 1 {
		t.Errorf("Reconcile() = %d, want 1", corrected)
	}
}

func TestReconcile_ExtraVolume_RemovedFromFront(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(11, market.Sell, ask101, 50))
	mustApply(t, b, submit(12, market.Sell, ask101, 50))
	snapshot := market.Depth{Asks: []market.Level{{Price: ask101, Qty: 30}}}

	// Act
	b.Reconcile(snapshot, 1)

	// Assert
	want := []book.QueueEntry{{OrderID: 12, Qty: 30}}
	if diff := cmp.Diff(want, b.Queue(market.Sell, ask101)); diff != "" {
		t.Errorf("queue mismatch (-want +got):\n%s", diff)
	}
}

func TestReconcile_VisibleLevelMissingFromSnapshot_IsCleared(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(11, market.Buy, bid100, 50))
	mustApply(t, b, submit(12, market.Buy, bid99, 70))
	snapshot := market.Depth{Bids: []market.Level{{Price: bid99, Qty: 70}}}

	// Act
	b.Reconcile(snapshot, 2)

	// Assert
	want := []market.Level{{Price: bid99, Qty: 70}}
	if diff := cmp.Diff(want, b.Levels(market.Buy, 0)); diff != "" {
		t.Errorf("bids mismatch (-want +got):\n%s", diff)
	}
}

func TestReconcile_LevelsBeyondSnapshotDepth_AreKept(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(11, market.Buy, bid100, 50))
	mustApply(t, b, submit(12, market.Buy, bid99, 70))
	snapshot := market.Depth{Bids: []market.Level{{Price: bid100, Qty: 50}}}

	// Act
	corrected := b.Reconcile(snapshot, 1)

	// Assert
	if corrected != 0 || b.LevelQty(market.Buy, bid99) != 70 {
		t.Errorf("Reconcile() = %d, level 99.99 = %d; want 0 and 70", corrected, b.LevelQty(market.Buy, bid99))
	}
}

func TestReconcile_ClearedOrderCanBeSubmittedAgainWithoutError(t *testing.T) {
	// Arrange
	b := book.New()
	mustApply(t, b, submit(11, market.Buy, bid100, 50))
	b.Reconcile(market.Depth{}, 1)

	// Act
	err := b.Apply(submit(11, market.Buy, bid100, 50))

	// Assert
	if err != nil {
		t.Errorf("Apply() after clearing error = %v, want nil", err)
	}
}
