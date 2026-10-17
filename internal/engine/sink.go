package engine

import (
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

type command struct {
	order  market.Order
	cancel market.OrderID
}

// sink queues the strategy's actions until the next event activates them (ADR-0004).
type sink struct {
	lastID  market.OrderID
	pending []command
	placed  int
}

var _ strategy.OrderSink = (*sink)(nil)

func (s *sink) PlaceLimit(side market.Side, price market.Price, qty market.Qty) (market.OrderID, error) {
	return s.place(market.Order{Side: side, Kind: market.Limit, Price: price, Qty: qty})
}

func (s *sink) PlaceMarket(side market.Side, qty market.Qty) (market.OrderID, error) {
	return s.place(market.Order{Side: side, Kind: market.Market, Qty: qty})
}

func (s *sink) Cancel(id market.OrderID) {
	s.pending = append(s.pending, command{cancel: id})
}

func (s *sink) place(o market.Order) (market.OrderID, error) {
	if err := o.Validate(); err != nil {
		return 0, err
	}
	s.lastID++
	o.ID = s.lastID
	s.pending = append(s.pending, command{order: o})
	s.placed++
	return o.ID, nil
}

func (s *sink) drain() []command {
	commands := s.pending
	s.pending = nil
	return commands
}
