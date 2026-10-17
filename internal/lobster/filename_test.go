package lobster_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/lobster"
)

func TestParseFileName(t *testing.T) {
	// Arrange
	path := "/data/AAPL_2012-06-21_34200000_57600000_message_10.csv"

	// Act
	got, err := lobster.ParseFileName(path)

	// Assert
	if err != nil {
		t.Fatalf("ParseFileName() error = %v", err)
	}
	want := lobster.FileName{
		Ticker: "AAPL", Date: "2012-06-21",
		Start: 34_200_000_000_000, End: 57_600_000_000_000,
		Kind: lobster.KindMessage, Levels: 10,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("FileName mismatch (-want +got):\n%s", diff)
	}
}

func TestFileName_StringRoundTrip(t *testing.T) {
	// Arrange
	name := "AAPL_2012-06-21_34200000_57600000_orderbook_10.csv"
	parsed, err := lobster.ParseFileName(name)
	if err != nil {
		t.Fatalf("ParseFileName() error = %v", err)
	}

	// Act
	got := parsed.String()

	// Assert
	if got != name {
		t.Errorf("String() = %q, want %q", got, name)
	}
}

func TestParseFileName_Unconventional_ReturnsError(t *testing.T) {
	// Arrange
	path := "messages.csv"

	// Act
	_, err := lobster.ParseFileName(path)

	// Assert
	if !errors.Is(err, lobster.ErrFormat) {
		t.Errorf("ParseFileName(%q) error = %v, want ErrFormat", path, err)
	}
}
