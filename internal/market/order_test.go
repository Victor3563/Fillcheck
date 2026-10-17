package market_test

import (
	"errors"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestOrder_Validate(t *testing.T) {
	tests := []struct {
		name    string
		order   market.Order
		wantErr error
	}{
		{name: "limit", order: market.Order{Side: market.Buy, Kind: market.Limit, Price: 100, Qty: 1}},
		{name: "market ignores price", order: market.Order{Side: market.Sell, Kind: market.Market, Qty: 1}},
		{name: "no side", order: market.Order{Kind: market.Limit, Price: 100, Qty: 1}, wantErr: market.ErrInvalidOrder},
		{name: "zero qty", order: market.Order{Side: market.Buy, Kind: market.Limit, Price: 100}, wantErr: market.ErrInvalidOrder},
		{name: "limit without price", order: market.Order{Side: market.Buy, Kind: market.Limit, Qty: 1}, wantErr: market.ErrInvalidOrder},
		{name: "no kind", order: market.Order{Side: market.Buy, Price: 100, Qty: 1}, wantErr: market.ErrInvalidOrder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			order := tt.order

			// Act
			err := order.Validate()

			// Assert
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestOrder_Reaches_MarketOrderReachesAnyPrice(t *testing.T) {
	// Arrange
	order := market.Order{Side: market.Buy, Kind: market.Market, Qty: 1}

	// Act
	got := order.Reaches(market.MaxPrice)

	// Assert
	if !got {
		t.Error("market buy Reaches(MaxPrice) = false, want true")
	}
}
