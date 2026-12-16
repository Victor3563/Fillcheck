package lobster_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestParseOrderbook_DropsEmptyLevels(t *testing.T) {
	// Arrange
	input := "1000100,300,1000000,240,9999999999,0,-9999999999,0\n"

	// Act
	snapshots, levels, err := lobster.ParseOrderbook(strings.NewReader(input))

	// Assert
	if err != nil {
		t.Fatalf("ParseOrderbook() error = %v", err)
	}
	want := []market.Depth{{
		Bids: []market.Level{{Price: 1_000_000, Qty: 240}},
		Asks: []market.Level{{Price: 1_000_100, Qty: 300}},
	}}
	if diff := cmp.Diff(want, snapshots); diff != "" {
		t.Errorf("snapshots mismatch (-want +got):\n%s", diff)
	}
	if levels != 2 {
		t.Errorf("levels = %d, want 2", levels)
	}
}

func TestParseOrderbook_OnlyUnchangedSidesShareStorage(t *testing.T) {
	// Arrange
	input := "1000100,20,1000000,10\n" +
		"1000100,20,1000000,8\n" +
		"1000100,15,1000000,8\n" +
		"9999999999,0,1000000,8\n" +
		"1000200,5,1000000,9\n"

	// Act
	got, _, err := lobster.ParseOrderbook(strings.NewReader(input))

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []market.Depth{
		{Asks: []market.Level{{Price: 1_000_100, Qty: 20}}, Bids: []market.Level{{Price: 1_000_000, Qty: 10}}},
		{Asks: []market.Level{{Price: 1_000_100, Qty: 20}}, Bids: []market.Level{{Price: 1_000_000, Qty: 8}}},
		{Asks: []market.Level{{Price: 1_000_100, Qty: 15}}, Bids: []market.Level{{Price: 1_000_000, Qty: 8}}},
		{Asks: []market.Level{}, Bids: []market.Level{{Price: 1_000_000, Qty: 8}}},
		{Asks: []market.Level{{Price: 1_000_200, Qty: 5}}, Bids: []market.Level{{Price: 1_000_000, Qty: 9}}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("historical snapshots changed (-want +got):\n%s", diff)
	}
	if &got[0].Asks[0] != &got[1].Asks[0] || &got[1].Bids[0] != &got[2].Bids[0] {
		t.Error("unchanged sides were copied")
	}
}

func TestParseOrderbook_Invalid(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "not a multiple of four", input: "1000100,300,1000000\n"},
		{name: "level count changes", input: "1,1,1,1\n1,1,1,1,2,2,2,2\n"},
		{name: "negative size", input: "1000100,-3,1000000,240\n"},
		{name: "not a number", input: "x,300,1000000,240\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := strings.NewReader(tt.input)

			// Act
			_, _, err := lobster.ParseOrderbook(r)

			// Assert
			if !errors.Is(err, lobster.ErrFormat) {
				t.Errorf("ParseOrderbook() error = %v, want ErrFormat", err)
			}
		})
	}
}
