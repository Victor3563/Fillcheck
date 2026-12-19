package portfolio_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/portfolio"
)

type step struct {
	fill *market.Fill
	mark market.Price
}

func buy(price market.Price, qty market.Qty) step {
	return step{fill: &market.Fill{Side: market.Buy, Price: price, Qty: qty}}
}

func sell(price market.Price, qty market.Qty) step {
	return step{fill: &market.Fill{Side: market.Sell, Price: price, Qty: qty}}
}

func mark(price market.Price) step {
	return step{mark: price}
}

func revalue() step {
	return step{}
}

func replay(t *testing.T, p *portfolio.Portfolio, steps []step) {
	t.Helper()
	for _, s := range steps {
		var err error
		switch {
		case s.fill != nil:
			err = p.Apply(*s.fill)
		case s.mark == 0:
			err = p.Revalue()
		default:
			err = p.Mark(s.mark)
		}
		if err != nil {
			t.Fatalf("step %+v error = %v", s, err)
		}
	}
}

func TestPortfolio_ControlCalculation_TC04(t *testing.T) {
	tests := []struct {
		name  string
		fee   market.Money
		steps []step
		want  portfolio.Metrics
	}{
		{
			name:  "no trades",
			steps: []step{mark(1_000_000), mark(900_000)},
			want:  portfolio.Metrics{},
		},
		{
			name: "round trip with profit",
			steps: []step{
				buy(1_000_000, 100), mark(1_000_050), mark(999_000), sell(1_001_000, 100), mark(1_002_000),
			},
			want: portfolio.Metrics{PnL: 100_000, Trades: 2, MaxDrawdown: 105_000, Volume: 200},
		},
		{
			name: "open position valued at last mark",
			steps: []step{
				buy(1_000_000, 100), mark(1_000_100), mark(1_000_300),
			},
			want: portfolio.Metrics{PnL: 30_000, Trades: 1, Position: 100, Volume: 100},
		},
		{
			name: "short position loses when price rises",
			steps: []step{
				sell(1_000_000, 50), mark(1_000_000), mark(1_002_000), mark(1_001_000),
			},
			want: portfolio.Metrics{PnL: -50_000, Trades: 1, MaxDrawdown: 100_000, Position: -50, Volume: 50},
		},
		{
			name: "fees reduce cash on every fill",
			fee:  30,
			steps: []step{
				buy(1_000_000, 100), sell(1_000_000, 100), revalue(),
			},
			want: portfolio.Metrics{PnL: -6_000, Trades: 2, MaxDrawdown: 6_000, Volume: 200, Fees: 6_000},
		},
		{
			name: "fill and new mark on one event count as one point",
			steps: []step{
				mark(1_000_000), buy(1_010_000, 100), mark(1_009_500),
			},
			want: portfolio.Metrics{PnL: -50_000, Trades: 1, MaxDrawdown: 50_000, Position: 100, Volume: 100},
		},
		{
			name: "drawdown measured from the running peak",
			steps: []step{
				buy(990_000, 10), mark(1_010_000), mark(1_005_000), mark(1_020_000), mark(1_000_000),
			},
			want: portfolio.Metrics{PnL: 100_000, Trades: 1, MaxDrawdown: 200_000, Position: 10, Volume: 10},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := portfolio.New(tt.fee)

			// Act
			replay(t, p, tt.steps)

			// Assert
			got, err := p.Metrics()
			if err != nil {
				t.Fatalf("Metrics() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("metrics mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPortfolio_Overflow_ReturnsError(t *testing.T) {
	// Arrange
	p := portfolio.New(0)

	// Act
	err := p.Apply(market.Fill{Side: market.Buy, Price: market.MaxPrice, Qty: 1 << 62})

	// Assert
	if !errors.Is(err, market.ErrOverflow) {
		t.Errorf("Apply() error = %v, want ErrOverflow", err)
	}
}

func TestPortfolio_DrawdownOverflow_ReturnsError(t *testing.T) {
	// Arrange
	p := portfolio.New(0)
	replay(t, p, []step{
		buy(1, 2_000_000_000), mark(market.MaxPrice),
		sell(1, 2_000_000_000), mark(1),
		sell(1, 8_000_000_000),
	})

	// Act
	err := p.Mark(market.MaxPrice)

	// Assert
	if !errors.Is(err, market.ErrOverflow) {
		t.Errorf("Mark() error = %v, want ErrOverflow", err)
	}
}

func TestPortfolio_ValuationExcludesUnmarkedFills(t *testing.T) {
	// Arrange
	p := portfolio.New(1)
	replay(t, p, []step{buy(1_000, 2), mark(1_100), mark(1_020), mark(1_080)})

	// Act
	err := p.Apply(market.Fill{Side: market.Sell, Price: 2_000, Qty: 1})

	// Assert
	if err != nil || p.Position() != 1 {
		t.Fatalf("Apply() error = %v, position = %d, want one remaining share", err, p.Position())
	}
	want := portfolio.Valuation{PnL: 158, Peak: 198, MaxDrawdown: 160}
	if got := p.Valuation(); got != want {
		t.Errorf("Valuation() = %+v, want %+v", got, want)
	}
}

func TestPortfolio_InvalidMarkKeepsPreviousValuation(t *testing.T) {
	// Arrange
	p := portfolio.New(0)
	replay(t, p, []step{buy(1, 10_000_000_000), mark(2)})
	previous := p.Valuation()

	// Act
	err := p.Mark(market.MaxPrice)

	// Assert
	if !errors.Is(err, market.ErrOverflow) || p.Valuation() != previous {
		t.Errorf("Mark() error = %v, valuation = %+v, want overflow and %+v", err, p.Valuation(), previous)
	}
}
