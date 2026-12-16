package lobster_test

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
)

// TestLoad_AAPL20120621_ReconcileEveryRow uses the official 10-level sample.
// Run tools/fetch-aapl.ps1 once to prepare the files. Tests never access the network.
func TestLoad_AAPL20120621_ReconcileEveryRow(t *testing.T) {
	// Arrange
	if testing.Short() {
		t.Skip("full trading day")
	}
	const (
		base      = "../../data/AAPL_2012-06-21_34200000_57600000_"
		message   = base + "message_10.csv"
		orderbook = base + "orderbook_10.csv"
		rows      = 400_391
	)
	_, msgErr := os.Stat(message)
	_, obErr := os.Stat(orderbook)
	if errors.Is(msgErr, os.ErrNotExist) && errors.Is(obErr, os.ErrNotExist) {
		t.Skip("AAPL sample unavailable; prepare with pwsh -File tools/fetch-aapl.ps1")
	}
	ds, err := lobster.Load(message, orderbook)
	if err != nil {
		t.Fatal(err)
	}
	if ds.Levels != 10 || len(ds.Events) != rows || len(ds.Snapshots) != rows {
		t.Fatalf("want 10 levels and %d rows per file, got %d levels and %d/%d rows", rows, ds.Levels, len(ds.Events), len(ds.Snapshots))
	}
	b := book.FromDepth(ds.InitialDepth())
	var changedRows, corrections int

	// Act
	for i, event := range ds.Events {
		if err := b.Apply(event); err != nil {
			t.Fatalf("row %d: %v", i+1, err)
		}
		want := ds.Snapshots[i]
		if !sameDepth(b.Depth(ds.Levels), want) {
			changedRows++
		}
		corrections += b.Reconcile(want, ds.Levels)
		if got := b.Depth(ds.Levels); !sameDepth(got, want) {
			t.Fatalf("row %d after reconciliation: got %+v, want %+v", i+1, got, want)
		}
	}

	// Assert
	if changedRows != 17_005 || corrections != 21_761 {
		t.Errorf("reconciled %d rows and %d levels, want 17005 rows and 21761 levels", changedRows, corrections)
	}
	t.Logf("%d snapshots matched, %d rows with %d corrected levels", rows, changedRows, corrections)
}

func sameDepth(a, b market.Depth) bool {
	return slices.Equal(a.Asks, b.Asks) && slices.Equal(a.Bids, b.Bids)
}
