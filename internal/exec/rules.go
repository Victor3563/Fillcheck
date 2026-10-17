package exec

import (
	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/market"
)

// IsAggressive reports whether the order would trade against the opposite side of the book.
func IsAggressive(order market.Order, view book.View) bool {
	best, ok := view.Best(order.Side.Opposite())
	return ok && order.Reaches(best.Price)
}

// TakeLiquidity fills the order against the opposite side of the book, best level first, taking
// each level's visible volume at its price until the order is filled or no level reaches its limit.
func TakeLiquidity[S any](r *Resting[S], ev market.Event, view book.View) []market.Fill {
	var fills []market.Fill
	for _, l := range view.Levels(r.Order.Side.Opposite(), 0) {
		if r.Remaining == 0 || !r.Order.Reaches(l.Price) {
			break
		}
		if f, ok := r.Fill(l.Price, l.Qty, ev); ok {
			fills = append(fills, f)
		}
	}
	return fills
}

// TradeAgainst describes how a market trade relates to our resting order.
type TradeAgainst int8

const (
	NotAgainst TradeAgainst = iota
	AtLimit
	ThroughLimit
)

// Against classifies a trade relative to our resting limit order. Only trades that hit resting
// orders on our side count: a trade at our price consumes our level, a trade at a worse price
// for that side means our level was swept.
func Against(ev market.Event, order market.Order) TradeAgainst {
	if !ev.IsTrade() || ev.Side != order.Side {
		return NotAgainst
	}
	switch {
	case ev.Price == order.Price:
		return AtLimit
	case order.Side.Improves(order.Price, ev.Price):
		return ThroughLimit
	default:
		return NotAgainst
	}
}

// CrossesUs reports whether ev is a new opposite order priced through our limit. In history it
// rested because our order did not exist; with our order in the book it would have traded with us.
func CrossesUs(ev market.Event, order market.Order) bool {
	return ev.Type == market.Submission && ev.Side == order.Side.Opposite() && order.Reaches(ev.Price)
}

// Aggress executes a fresh order that crosses the book against the visible levels, the way
// models 3–5 treat the aggressive part of an order. It reports false when the order is not
// aggressive on this event.
func Aggress[S any](r *Resting[S], ev market.Event, view book.View) ([]market.Fill, bool) {
	if !r.Fresh || !IsAggressive(r.Order, view) {
		return nil, false
	}
	return TakeLiquidity(r, ev, view), true
}

// FillAtLimit executes up to qty of a resting order at its own limit price.
func FillAtLimit[S any](fills []market.Fill, r *Resting[S], qty market.Qty, ev market.Event) []market.Fill {
	if f, ok := r.Fill(r.Order.Price, qty, ev); ok {
		return append(fills, f)
	}
	return fills
}
