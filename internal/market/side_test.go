package market_test

import (
	"testing"

	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestSide_String(t *testing.T) {
	tests := []struct {
		name string
		side market.Side
		want string
	}{
		{name: "buy", side: market.Buy, want: "buy"},
		{name: "sell", side: market.Sell, want: "sell"},
		{name: "unknown", side: market.SideUnknown, want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			side := tt.side

			// Act
			got := side.String()

			// Assert
			if got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSide_Opposite(t *testing.T) {
	tests := []struct {
		side market.Side
		want market.Side
	}{
		{side: market.Buy, want: market.Sell},
		{side: market.Sell, want: market.Buy},
		{side: market.SideUnknown, want: market.SideUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.side.String(), func(t *testing.T) {
			// Arrange
			side := tt.side

			// Act
			got := side.Opposite()

			// Assert
			if got != tt.want {
				t.Errorf("%s.Opposite() = %s, want %s", side, got, tt.want)
			}
		})
	}
}

func TestSide_Reaches(t *testing.T) {
	tests := []struct {
		name  string
		side  market.Side
		limit market.Price
		price market.Price
		want  bool
	}{
		{name: "buy below limit", side: market.Buy, limit: 100, price: 99, want: true},
		{name: "buy at limit", side: market.Buy, limit: 100, price: 100, want: true},
		{name: "buy above limit", side: market.Buy, limit: 100, price: 101, want: false},
		{name: "sell above limit", side: market.Sell, limit: 100, price: 101, want: true},
		{name: "sell at limit", side: market.Sell, limit: 100, price: 100, want: true},
		{name: "sell below limit", side: market.Sell, limit: 100, price: 99, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			side := tt.side

			// Act
			got := side.Reaches(tt.limit, tt.price)

			// Assert
			if got != tt.want {
				t.Errorf("%s.Reaches(%d, %d) = %t, want %t", side, tt.limit, tt.price, got, tt.want)
			}
		})
	}
}

func TestSide_Improves(t *testing.T) {
	tests := []struct {
		name string
		side market.Side
		a, b market.Price
		want bool
	}{
		{name: "higher bid", side: market.Buy, a: 101, b: 100, want: true},
		{name: "equal bid", side: market.Buy, a: 100, b: 100, want: false},
		{name: "lower ask", side: market.Sell, a: 99, b: 100, want: true},
		{name: "higher ask", side: market.Sell, a: 101, b: 100, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			side := tt.side

			// Act
			got := side.Improves(tt.a, tt.b)

			// Assert
			if got != tt.want {
				t.Errorf("%s.Improves(%d, %d) = %t, want %t", side, tt.a, tt.b, got, tt.want)
			}
		})
	}
}
