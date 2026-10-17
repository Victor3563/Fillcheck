package strategies

import (
	"slices"

	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

const MakerName = "maker"

// Maker is a passive market maker: it keeps one bid at the best bid and one ask at the best ask,
// moves them when the touch moves, and stops quoting the side that would grow its inventory past
// max_position. Its result depends heavily on the queue, which makes it the showcase for Fillcheck.
type Maker struct {
	size        market.Qty
	maxPosition market.Qty
	bid         quote
	ask         quote
}

type quote struct {
	id    market.OrderID
	price market.Price
}

func NewMaker(p *strategy.Params) (strategy.Strategy, error) {
	size, err := p.PositiveInt("size", 100)
	if err != nil {
		return nil, err
	}
	maxPosition, err := p.PositiveInt("max_position", 500)
	if err != nil {
		return nil, err
	}
	return &Maker{size: market.Qty(size), maxPosition: market.Qty(maxPosition)}, nil
}

func (m *Maker) OnEvent(view strategy.MarketView, _ market.Event, orders strategy.OrderSink) {
	m.bid = m.requote(market.Buy, m.bid, view, orders)
	m.ask = m.requote(market.Sell, m.ask, view, orders)
}

func (m *Maker) OnFill(market.Fill, strategy.OrderSink) {}

func (m *Maker) requote(side market.Side, q quote, view strategy.MarketView, orders strategy.OrderSink) quote {
	isOpen := slices.ContainsFunc(view.OpenOrders(), func(o market.Order) bool { return o.ID == q.id })
	best, hasBest := view.Best(side)
	wantQuote := hasBest && m.hasRoom(side, view.Position())
	if isOpen && wantQuote && q.price == best.Price {
		return q
	}
	if isOpen {
		orders.Cancel(q.id)
	}
	if !wantQuote {
		return quote{}
	}
	id, err := orders.PlaceLimit(side, best.Price, m.size)
	if err != nil {
		return quote{}
	}
	return quote{id: id, price: best.Price}
}

func (m *Maker) hasRoom(side market.Side, position market.Qty) bool {
	if side == market.Buy {
		return position+m.size <= m.maxPosition
	}
	return position-m.size >= -m.maxPosition
}
