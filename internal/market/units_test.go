package market_test

import (
	"errors"
	"math"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestNotional(t *testing.T) {
	tests := []struct {
		name    string
		price   market.Price
		qty     market.Qty
		want    market.Money
		wantErr error
	}{
		{name: "positive", price: 1_000_000, qty: 300, want: 300_000_000},
		{name: "short position", price: 1_000_000, qty: -3, want: -3_000_000},
		{name: "zero quantity", price: 1_000_000, qty: 0, want: 0},
		{name: "overflow", price: market.MaxPrice, qty: math.MaxInt64 / 2, wantErr: market.ErrOverflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			price, qty := tt.price, tt.qty

			// Act
			got, err := market.Notional(price, qty)

			// Assert
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Notional(%d, %d) error = %v, want %v", price, qty, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("Notional(%d, %d) = %d, want %d", price, qty, got, tt.want)
			}
		})
	}
}

func TestAddMoney_Overflow_ReturnsError(t *testing.T) {
	// Arrange
	a, b := market.Money(math.MaxInt64-1), market.Money(2)

	// Act
	_, err := market.AddMoney(a, b)

	// Assert
	if !errors.Is(err, market.ErrOverflow) {
		t.Errorf("AddMoney(%d, %d) error = %v, want ErrOverflow", a, b, err)
	}
}

func TestAddMoney_NegativeOverflow_ReturnsError(t *testing.T) {
	// Arrange
	a, b := market.Money(math.MinInt64+1), market.Money(-2)

	// Act
	_, err := market.AddMoney(a, b)

	// Assert
	if !errors.Is(err, market.ErrOverflow) {
		t.Errorf("AddMoney(%d, %d) error = %v, want ErrOverflow", a, b, err)
	}
}

func TestTimestamp_String(t *testing.T) {
	// Arrange
	ts := market.Timestamp(34_200_004_241_176)

	// Act
	got := ts.String()

	// Assert
	if want := "09:30:00.004241176"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestMoney_Dollars(t *testing.T) {
	tests := []struct {
		m    market.Money
		want string
	}{
		{m: 0, want: "0.0000"},
		{m: 35, want: "0.0035"},
		{m: -123_400, want: "-12.3400"},
		{m: math.MinInt64, want: "-922337203685477.5808"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			// Arrange
			m := tt.m

			// Act
			got := m.Dollars()

			// Assert
			if got != tt.want {
				t.Errorf("Dollars() = %q, want %q", got, tt.want)
			}
		})
	}
}
