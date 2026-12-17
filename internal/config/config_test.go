package config_test

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/config"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const validYAML = `
instrument: AAPL
data:
  message: data/AAPL_message.csv
  orderbook: /abs/AAPL_orderbook.csv
period:
  start: "09:30:00"
  end: "10:00:00.5"
strategy:
  name: maker
  params:
    size: 100
costs:
  fee_per_share: "0.0030"
models:
  slippage_ticks: 2
`

func TestParse_Valid_FR01(t *testing.T) {
	// Arrange
	base := t.TempDir()
	orderbook := filepath.Join(t.TempDir(), "absolute path", "AAPL_orderbook.csv")
	r := strings.NewReader(strings.Replace(validYAML, "/abs/AAPL_orderbook.csv", strconv.Quote(orderbook), 1))

	// Act
	got, err := config.Parse(r, base)

	// Assert
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	want := config.Test{
		Instrument: "AAPL",
		Data:       config.Data{Message: filepath.Join(base, "data", "AAPL_message.csv"), Orderbook: orderbook},
		Period:     config.Period{Start: "09:30:00", End: "10:00:00.5"},
		Strategy:   config.Strategy{Name: "maker", Params: map[string]string{"size": "100"}},
		Costs:      config.Costs{FeePerShare: "0.0030"},
		Models:     config.Models{SlippageTicks: 2},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("config mismatch (-want +got):\n%s", diff)
	}
}

func TestParse_Defaults(t *testing.T) {
	// Arrange
	r := strings.NewReader("instrument: X\ndata: {message: m.csv, orderbook: o.csv}\nstrategy: {name: idle}\n")

	// Act
	got, err := config.Parse(r, "/")

	// Assert
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got.Models.SlippageTicks != config.DefaultSlippageTicks || got.Costs.FeePerShare != "0" || got.Period != (config.Period{}) {
		t.Errorf("defaults = %+v", got)
	}
}

func TestParse_Invalid(t *testing.T) {
	tests := []struct {
		name string
		edit func(string) string
	}{
		{name: "unknown field", edit: func(s string) string { return s + "colour: red\n" }},
		{name: "missing instrument", edit: func(s string) string { return strings.Replace(s, "instrument: AAPL", "", 1) }},
		{name: "missing strategy", edit: func(s string) string { return strings.Replace(s, "name: maker", "name: \"\"", 1) }},
		{name: "end before start", edit: func(s string) string { return strings.Replace(s, `"10:00:00.5"`, `"09:00:00"`, 1) }},
		{name: "bad clock", edit: func(s string) string { return strings.Replace(s, `"09:30:00"`, `"9h30"`, 1) }},
		{name: "negative slippage", edit: func(s string) string { return strings.Replace(s, "slippage_ticks: 2", "slippage_ticks: -1", 1) }},
		{name: "fee with too many decimals", edit: func(s string) string { return strings.Replace(s, `"0.0030"`, `"0.00301"`, 1) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := strings.NewReader(tt.edit(validYAML))

			// Act
			_, err := config.Parse(r, "/")

			// Assert
			if !errors.Is(err, config.ErrConfig) {
				t.Errorf("Parse() error = %v, want ErrConfig", err)
			}
		})
	}
}

func TestParseClock(t *testing.T) {
	tests := []struct {
		in      string
		want    market.Timestamp
		wantErr bool
	}{
		{in: "09:30:00", want: 34_200_000_000_000},
		{in: "09:30:00.000000001", want: 34_200_000_000_001},
		{in: "16:00:00.25", want: 57_600_250_000_000},
		{in: "24:00:00", want: 86_400_000_000_000},
		{in: "24:00:01", wantErr: true},
		{in: "09:60:00", wantErr: true},
		{in: "09:30", wantErr: true},
		{in: "-1:00:00", wantErr: true},
		{in: "09:30:00.1234567890", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			// Arrange
			s := tt.in

			// Act
			got, err := config.ParseClock(s)

			// Assert
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseClock(%q) error = %v, wantErr %t", s, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseClock(%q) = %d, want %d", s, got, tt.want)
			}
		})
	}
}

func TestFormatClock_RoundTrip(t *testing.T) {
	for _, s := range []string{"09:30:00", "16:00:00.25", "10:15:30.000000001"} {
		t.Run(s, func(t *testing.T) {
			// Arrange
			ts, err := config.ParseClock(s)
			if err != nil {
				t.Fatalf("ParseClock() error = %v", err)
			}

			// Act
			got := config.FormatClock(ts)

			// Assert
			if got != s {
				t.Errorf("FormatClock() = %q, want %q", got, s)
			}
		})
	}
}

func TestParseDollars(t *testing.T) {
	tests := []struct {
		in      string
		want    market.Money
		wantErr bool
	}{
		{in: "0", want: 0},
		{in: "0.0035", want: 35},
		{in: "1.5", want: 15_000},
		{in: "-0.01", wantErr: true},
		{in: "0.00001", wantErr: true},
		{in: "abc", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			// Arrange
			s := tt.in

			// Act
			got, err := config.ParseDollars(s)

			// Assert
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseDollars(%q) error = %v, wantErr %t", s, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseDollars(%q) = %d, want %d", s, got, tt.want)
			}
		})
	}
}

func TestPeriod_Window_DefaultsToData(t *testing.T) {
	// Arrange
	p := config.Period{End: "10:00:00"}

	// Act
	start, end, err := p.Window(100, 200)

	// Assert
	if err != nil || start != 100 || end != 36_000_000_000_000 {
		t.Errorf("Window() = %d, %d, %v; want 100, 36000000000000, nil", start, end, err)
	}
}
