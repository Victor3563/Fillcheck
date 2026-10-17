package slippage_test

import (
	"errors"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/exectest"
	"github.com/Victor3563/Fillcheck/internal/exec/slippage"
	"github.com/Victor3563/Fillcheck/internal/market"
)

func newModel(t *testing.T, ticks int64) exec.Model {
	t.Helper()
	m, err := slippage.New(ticks)
	if err != nil {
		t.Fatalf("New(%d) error = %v", ticks, err)
	}
	return m
}

func TestSlippage_Contract(t *testing.T) {
	exectest.RunContract(t, exectest.Contract{
		New:             func() exec.Model { return newModel(t, slippage.DefaultTicks) },
		PriceMayBeWorse: true,
	})
}

func TestSlippage_FillPriceWorseByTicks(t *testing.T) {
	tests := []struct {
		name  string
		order market.Order
		event market.Event
		want  market.Price
	}{
		{
			name:  "aggressive buy pays more",
			order: exectest.LimitBuy(1, exectest.Ask, 10),
			event: exectest.Quiet(0),
			want:  exectest.Ask + 2*market.Tick,
		},
		{
			name:  "passive sell receives less",
			order: exectest.LimitSell(1, exectest.Ask, 10),
			event: exectest.BuyLiftsAsk(0, 9, exectest.Ask, 10),
			want:  exectest.Ask - 2*market.Tick,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			m := newModel(t, 2)
			b := exectest.Book()
			exectest.MustActivate(t, m, tt.order, b)

			// Act
			fills := m.OnEvent(tt.event, b)

			// Assert
			if len(fills) != 1 || fills[0].Price != tt.want {
				t.Errorf("fills = %+v, want one at %d", fills, tt.want)
			}
		})
	}
}

func TestSlippage_NegativeTicks_ReturnsError(t *testing.T) {
	// Arrange
	ticks := int64(-1)

	// Act
	_, err := slippage.New(ticks)

	// Assert
	if !errors.Is(err, slippage.ErrTicks) {
		t.Errorf("New(-1) error = %v, want ErrTicks", err)
	}
}
