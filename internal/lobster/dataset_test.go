package lobster_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	fixtureMessage   = "testdata/TEST_2012-06-21_34200000_57600000_message_2.csv"
	fixtureOrderbook = "testdata/TEST_2012-06-21_34200000_57600000_orderbook_2.csv"
)

func TestLoad_Fixture(t *testing.T) {
	// Arrange
	msg, ob := fixtureMessage, fixtureOrderbook

	// Act
	ds, err := lobster.Load(msg, ob)

	// Assert
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(ds.Events) != 10 || len(ds.Snapshots) != 10 || ds.Levels != 2 {
		t.Errorf("Load() = %d events, %d snapshots, %d levels; want 10, 10, 2",
			len(ds.Events), len(ds.Snapshots), ds.Levels)
	}
}

func TestLoad_RowCountMismatch_ReturnsError(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	msg := filepath.Join(dir, "m.csv")
	ob := filepath.Join(dir, "o.csv")
	writeFile(t, msg, "34200.1,1,1,10,1000000,1\n34200.2,1,2,10,1000000,1\n")
	writeFile(t, ob, "1000100,300,1000000,10\n")

	// Act
	_, err := lobster.Load(msg, ob)

	// Assert
	if !errors.Is(err, lobster.ErrFormat) {
		t.Errorf("Load() error = %v, want ErrFormat", err)
	}
}

func TestLoad_EventsOutOfOrder_ReturnsError(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	msg := filepath.Join(dir, "m.csv")
	ob := filepath.Join(dir, "o.csv")
	writeFile(t, msg, "34200.2,1,1,10,1000000,1\n34200.1,1,2,10,1000000,1\n")
	writeFile(t, ob, "1000100,300,1000000,10\n1000100,300,1000000,20\n")

	// Act
	_, err := lobster.Load(msg, ob)

	// Assert
	if !errors.Is(err, lobster.ErrFormat) || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("Load() error = %v, want ErrFormat naming line 2", err)
	}
}

func TestLoad_MissingFile_ReturnsError(t *testing.T) {
	// Arrange
	msg := filepath.Join(t.TempDir(), "absent.csv")

	// Act
	_, err := lobster.Load(msg, fixtureOrderbook)

	// Assert
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load() error = %v, want ErrNotExist", err)
	}
}

func TestDataset_InitialDepth_UndoesFirstEvent(t *testing.T) {
	// Arrange
	ds, err := lobster.Load(fixtureMessage, fixtureOrderbook)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Act
	got := ds.InitialDepth()

	// Assert
	want := market.Depth{
		Bids: []market.Level{{Price: 1_000_000, Qty: 300}, {Price: 999_900, Qty: 200}},
		Asks: []market.Level{{Price: 1_000_100, Qty: 250}, {Price: 1_000_200, Qty: 400}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("InitialDepth mismatch (-want +got):\n%s", diff)
	}
}

func TestDataset_InitialDepth_RestoresLevelRemovedByFirstEvent(t *testing.T) {
	// Arrange
	ds := lobster.Dataset{
		Events: []market.Event{{Type: market.Deletion, OrderID: 1, Size: 50, Price: 1_000_100, Side: market.Sell}},
		Snapshots: []market.Depth{{
			Bids: []market.Level{{Price: 1_000_000, Qty: 10}},
			Asks: []market.Level{{Price: 1_000_200, Qty: 20}},
		}},
	}

	// Act
	got := ds.InitialDepth()

	// Assert
	wantAsks := []market.Level{{Price: 1_000_100, Qty: 50}, {Price: 1_000_200, Qty: 20}}
	if diff := cmp.Diff(wantAsks, got.Asks); diff != "" {
		t.Errorf("asks mismatch (-want +got):\n%s", diff)
	}
}

func TestWrite_RoundTrip(t *testing.T) {
	// Arrange
	ds, err := lobster.Load(fixtureMessage, fixtureOrderbook)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	var msg, ob bytes.Buffer

	// Act
	errMsg := lobster.WriteMessages(&msg, ds.Events)
	errOb := lobster.WriteOrderbook(&ob, ds.Snapshots, ds.Levels)

	// Assert
	if errMsg != nil || errOb != nil {
		t.Fatalf("write errors: %v, %v", errMsg, errOb)
	}
	events, err := lobster.ParseMessages(&msg)
	if err != nil {
		t.Fatalf("ParseMessages() error = %v", err)
	}
	snapshots, _, err := lobster.ParseOrderbook(&ob)
	if err != nil {
		t.Fatalf("ParseOrderbook() error = %v", err)
	}
	if diff := cmp.Diff(ds.Events, events); diff != "" {
		t.Errorf("events changed by round trip (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(ds.Snapshots, snapshots); diff != "" {
		t.Errorf("snapshots changed by round trip (-want +got):\n%s", diff)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
