package strategies

import (
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

const TakerName = "taker"

const percent = 100

// Taker crosses the spread with market orders in the direction of the top-of-book imbalance:
// it buys when the best bid holds at least imbalance_pct percent of the best ask volume, and sells
// in the opposite case. It waits cooldown events between orders and keeps |position| <= max_position.
type Taker struct {
	size         market.Qty
	maxPosition  market.Qty
	imbalancePct market.Qty
	cooldown     int64
	wait         int64
}

func NewTaker(p *strategy.Params) (strategy.Strategy, error) {
	size, err := p.PositiveInt("size", 100)
	if err != nil {
		return nil, err
	}
	maxPosition, err := p.PositiveInt("max_position", 300)
	if err != nil {
		return nil, err
	}
	imbalance, err := p.PositiveInt("imbalance_pct", 300)
	if err != nil {
		return nil, err
	}
	cooldown, err := p.PositiveInt("cooldown", 50)
	if err != nil {
		return nil, err
	}
	return &Taker{
		size: market.Qty(size), maxPosition: market.Qty(maxPosition),
		imbalancePct: market.Qty(imbalance), cooldown: cooldown,
	}, nil
}

func (t *Taker) OnEvent(view strategy.MarketView, _ market.Event, orders strategy.OrderSink) {
	if t.wait > 0 {
		t.wait--
		return
	}
	side, ok := t.signal(view)
	if !ok || !t.hasRoom(side, view.Position()) {
		return
	}
	if _, err := orders.PlaceMarket(side, t.size); err == nil {
		t.wait = t.cooldown
	}
}

func (t *Taker) OnFill(market.Fill, strategy.OrderSink) {}

func (t *Taker) signal(view strategy.MarketView) (market.Side, bool) {
	bid, hasBid := view.Best(market.Buy)
	ask, hasAsk := view.Best(market.Sell)
	switch {
	case !hasBid || !hasAsk:
		return market.SideUnknown, false
	case bid.Qty*percent >= ask.Qty*t.imbalancePct:
		return market.Buy, true
	case ask.Qty*percent >= bid.Qty*t.imbalancePct:
		return market.Sell, true
	default:
		return market.SideUnknown, false
	}
}

func (t *Taker) hasRoom(side market.Side, position market.Qty) bool {
	if side == market.Buy {
		return position+t.size <= t.maxPosition
	}
	return position-t.size >= -t.maxPosition
}
