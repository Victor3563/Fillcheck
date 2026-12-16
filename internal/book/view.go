package book

import "github.com/Victor3563/Fillcheck/internal/market"

// View exposes only prices within the current snapshot depth. Deeper queues are retained
// for reconstruction but cannot supply liquidity until they become visible again.
type View interface {
	Halted() bool
	Best(side market.Side) (market.Level, bool)
	LevelQty(side market.Side, price market.Price) market.Qty
	// Levels returns up to n levels of one side, best first; n <= 0 means all visible levels.
	Levels(side market.Side, n int) []market.Level
	// Queue returns the orders resting at one price in time priority. Volume placed before the
	// history began is a single entry with market.AnonymousOrderID at the front.
	Queue(side market.Side, price market.Price) []QueueEntry
}

type QueueEntry struct {
	OrderID market.OrderID
	Qty     market.Qty
}

// Mid returns the midpoint of the best bid and ask, rounded down, if both sides are present.
func Mid(v View) (market.Price, bool) {
	bid, okBid := v.Best(market.Buy)
	ask, okAsk := v.Best(market.Sell)
	if !okBid || !okAsk {
		return 0, false
	}
	return (bid.Price + ask.Price) / 2, true
}
