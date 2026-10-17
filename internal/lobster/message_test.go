package lobster_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestParseMessageLine_Submission(t *testing.T) {
	// Arrange
	line := "34200.004241176,1,16113575,18,5853300,1"

	// Act
	got, err := lobster.ParseMessageLine(line, 7)

	// Assert
	if err != nil {
		t.Fatalf("ParseMessageLine() error = %v", err)
	}
	want := market.Event{
		Seq: 7, Time: 34_200_004_241_176, Type: market.Submission,
		OrderID: 16113575, Size: 18, Price: 5_853_300, Side: market.Buy,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("event mismatch (-want +got):\n%s", diff)
	}
}

func TestParseMessageLine_Time(t *testing.T) {
	tests := []struct {
		field string
		want  market.Timestamp
	}{
		{field: "34200", want: 34_200_000_000_000},
		{field: "34200.1", want: 34_200_100_000_000},
		{field: "34200.000000001", want: 34_200_000_000_001},
		{field: "57599.999999999", want: 57_599_999_999_999},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			// Arrange
			line := tt.field + ",3,1,10,1000000,-1"

			// Act
			ev, err := lobster.ParseMessageLine(line, 0)

			// Assert
			if err != nil {
				t.Fatalf("ParseMessageLine(%q) error = %v", line, err)
			}
			if ev.Time != tt.want {
				t.Errorf("Time = %d, want %d", ev.Time, tt.want)
			}
		})
	}
}

func TestParseMessageLine_Halt_HasNoSide(t *testing.T) {
	// Arrange
	line := "34200.7,7,0,0,-1,-1"

	// Act
	ev, err := lobster.ParseMessageLine(line, 0)

	// Assert
	if err != nil {
		t.Fatalf("ParseMessageLine() error = %v", err)
	}
	if ev.Type != market.Halt || ev.Side != market.SideUnknown || ev.Price != -1 {
		t.Errorf("event = %+v, want halt with price -1 and no side", ev)
	}
}

func TestParseMessageLine_Invalid(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{name: "too few columns", line: "34200.1,1,1,10,1000000"},
		{name: "too many columns", line: "34200.1,1,1,10,1000000,1,0"},
		{name: "unknown type", line: "34200.1,9,1,10,1000000,1"},
		{name: "zero size", line: "34200.1,1,1,0,1000000,1"},
		{name: "unknown direction", line: "34200.1,1,1,10,1000000,0"},
		{name: "text in number", line: "34200.1,1,abc,10,1000000,1"},
		{name: "too precise time", line: "34200.0000000001,1,1,10,1000000,1"},
		{name: "negative time", line: "-1.5,1,1,10,1000000,1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			line := tt.line

			// Act
			_, err := lobster.ParseMessageLine(line, 0)

			// Assert
			if !errors.Is(err, lobster.ErrFormat) {
				t.Errorf("ParseMessageLine(%q) error = %v, want ErrFormat", line, err)
			}
		})
	}
}

func TestParseMessages_ErrorNamesLine(t *testing.T) {
	// Arrange
	input := "34200.1,1,1,10,1000000,1\n34200.2,1,2,-5,1000000,1\n"

	// Act
	_, err := lobster.ParseMessages(strings.NewReader(input))

	// Assert
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("ParseMessages() error = %v, want it to mention line 2", err)
	}
}

func TestParseMessages_SkipsBlankLinesAndNumbersRows(t *testing.T) {
	// Arrange
	input := "34200.1,1,1,10,1000000,1\r\n\n34200.2,3,1,10,1000000,1\n"

	// Act
	events, err := lobster.ParseMessages(strings.NewReader(input))

	// Assert
	if err != nil {
		t.Fatalf("ParseMessages() error = %v", err)
	}
	if len(events) != 2 || events[0].Seq != 0 || events[1].Seq != 1 {
		t.Errorf("events = %+v, want two events with Seq 0 and 1", events)
	}
}

func FuzzParseMessageLine(f *testing.F) {
	f.Add("34200.004241176,1,16113575,18,5853300,1")
	f.Add("34200.7,7,0,0,-1,-1")
	f.Add("34200.1,4,5,120,1000000,1")
	f.Add(",,,,,")
	f.Fuzz(func(t *testing.T, line string) {
		// Arrange
		seq := 0

		// Act
		ev, err := lobster.ParseMessageLine(line, seq)

		// Assert
		if err == nil {
			if verr := ev.Validate(); verr != nil {
				t.Errorf("ParseMessageLine(%q) returned invalid event: %v", line, verr)
			}
		}
	})
}
