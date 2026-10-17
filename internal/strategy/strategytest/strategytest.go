// Package strategytest provides strategies for testing the engine: one that follows a script
// and one that records everything it was shown.
package strategytest

import (
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

// Action is something Scripted does when it sees the event with sequence number Seq.
type Action struct {
	Seq    int
	Side   market.Side
	Kind   market.OrderKind
	Price  market.Price
	Qty    market.Qty
	Cancel market.OrderID
}

// Scripted places and cancels orders at fixed events, which makes expected fills easy to compute.
type Scripted struct {
	Actions []Action
	Placed  []market.OrderID
	Fills   []market.Fill
	Errors  []error
}

func (s *Scripted) OnEvent(_ strategy.MarketView, ev market.Event, orders strategy.OrderSink) {
	for _, a := range s.Actions {
		if a.Seq == ev.Seq {
			s.do(a, orders)
		}
	}
}

func (s *Scripted) do(a Action, orders strategy.OrderSink) {
	if a.Cancel != 0 {
		orders.Cancel(a.Cancel)
		return
	}
	var (
		id  market.OrderID
		err error
	)
	if a.Kind == market.Market {
		id, err = orders.PlaceMarket(a.Side, a.Qty)
	} else {
		id, err = orders.PlaceLimit(a.Side, a.Price, a.Qty)
	}
	if err != nil {
		s.Errors = append(s.Errors, err)
		return
	}
	s.Placed = append(s.Placed, id)
}

func (s *Scripted) OnFill(f market.Fill, _ strategy.OrderSink) {
	s.Fills = append(s.Fills, f)
}

// Observation is what the strategy saw on one event.
type Observation struct {
	Seq      int
	Time     market.Timestamp
	BestBid  market.Level
	BestAsk  market.Level
	Position market.Qty
}

// Recorder never trades unless Inner is set, and records every observation.
type Recorder struct {
	Inner        strategy.Strategy
	Observations []Observation
}

func (r *Recorder) OnEvent(view strategy.MarketView, ev market.Event, orders strategy.OrderSink) {
	bid, _ := view.Best(market.Buy)
	ask, _ := view.Best(market.Sell)
	r.Observations = append(r.Observations, Observation{
		Seq: ev.Seq, Time: view.Time(), BestBid: bid, BestAsk: ask, Position: view.Position(),
	})
	if r.Inner != nil {
		r.Inner.OnEvent(view, ev, orders)
	}
}

func (r *Recorder) OnFill(f market.Fill, orders strategy.OrderSink) {
	if r.Inner != nil {
		r.Inner.OnFill(f, orders)
	}
}
