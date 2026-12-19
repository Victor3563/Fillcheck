package portfolio

import (
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/market"
)

// Metrics are the result of one run. Money is in LOBSTER units ($0.0001).
type Metrics struct {
	PnL         market.Money `json:"pnl"`
	Trades      int          `json:"trades"`
	MaxDrawdown market.Money `json:"max_drawdown"`
	Position    market.Qty   `json:"final_position"`
	Volume      market.Qty   `json:"volume"`
	Fees        market.Money `json:"fees"`
}

// Valuation records the last completed revaluation and the running extremes including it.
type Valuation struct {
	PnL         market.Money
	Peak        market.Money
	MaxDrawdown market.Money
}

// Portfolio starts flat with zero capital. It is not safe for concurrent use.
type Portfolio struct {
	feePerShare market.Money
	cash        market.Money
	position    market.Qty
	mark        market.Price
	hasMark     bool
	valuation   Valuation
	trades      int
	volume      market.Qty
	fees        market.Money
}

func New(feePerShare market.Money) *Portfolio {
	return &Portfolio{feePerShare: feePerShare}
}

// Apply books a fill without revaluing: equity is measured once per event by Mark or Revalue
// (ADR-0007). Until the first mark, the position is valued at the fill price.
func (p *Portfolio) Apply(f market.Fill) error {
	notional, err := market.Notional(f.Price, f.Qty)
	if err != nil {
		return fmt.Errorf("fill on event %d: %w", f.Seq, err)
	}
	fee, err := market.Notional(market.Price(p.feePerShare), f.Qty)
	if err != nil {
		return fmt.Errorf("fee on event %d: %w", f.Seq, err)
	}
	if f.Side == market.Buy {
		notional = -notional
		p.position += f.Qty
	} else {
		p.position -= f.Qty
	}
	if p.cash, err = market.AddMoney(p.cash, notional-fee); err != nil {
		return fmt.Errorf("cash on event %d: %w", f.Seq, err)
	}
	if p.fees, err = market.AddMoney(p.fees, fee); err != nil {
		return fmt.Errorf("fees on event %d: %w", f.Seq, err)
	}
	p.trades++
	p.volume += f.Qty
	if !p.hasMark {
		p.mark = f.Price
	}
	return nil
}

// Mark revalues the position at price, normally the mid after the latest event.
func (p *Portfolio) Mark(price market.Price) error {
	p.mark, p.hasMark = price, true
	return p.Revalue()
}

// Revalue measures equity at the last mark, for events after which the book has no mid.
func (p *Portfolio) Revalue() error {
	equity, err := p.equity()
	if err != nil {
		return err
	}
	peak := max(p.valuation.Peak, equity)
	drawdown := peak - equity
	if drawdown < 0 {
		return fmt.Errorf("drawdown: %w", market.ErrOverflow)
	}
	p.valuation = Valuation{PnL: equity, Peak: peak, MaxDrawdown: max(p.valuation.MaxDrawdown, drawdown)}
	return nil
}

// Valuation returns the state after the last Mark or Revalue, excluding unmarked fills.
func (p *Portfolio) Valuation() Valuation {
	return p.valuation
}

func (p *Portfolio) equity() (market.Money, error) {
	value, err := market.Notional(p.mark, p.position)
	if err != nil {
		return 0, fmt.Errorf("position value: %w", err)
	}
	equity, err := market.AddMoney(p.cash, value)
	if err != nil {
		return 0, fmt.Errorf("equity: %w", err)
	}
	return equity, nil
}

func (p *Portfolio) Position() market.Qty {
	return p.position
}

func (p *Portfolio) Metrics() (Metrics, error) {
	equity, err := p.equity()
	if err != nil {
		return Metrics{}, err
	}
	return Metrics{
		PnL:         equity,
		Trades:      p.trades,
		MaxDrawdown: p.valuation.MaxDrawdown,
		Position:    p.position,
		Volume:      p.volume,
		Fees:        p.fees,
	}, nil
}
