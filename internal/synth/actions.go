package synth

import (
	"slices"

	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	insideSpreadOdds = 8
	nearTouchOdds    = 3
	partialOdds      = 4
)

func (g *generator) submit(side market.Side) error {
	price := g.quotePrice(side)
	g.lastID++
	o := resting{id: g.lastID, side: side, price: price, qty: g.size()}
	g.live = append(g.live, o)
	return g.record(market.Event{Type: market.Submission, OrderID: o.id, Size: o.qty, Price: price, Side: side})
}

func (g *generator) quotePrice(side market.Side) market.Price {
	bid, hasBid := g.book.Best(market.Buy)
	ask, hasAsk := g.book.Best(market.Sell)
	if !hasBid || !hasAsk {
		return defaultStartBid + g.sideOffset(side, 0)
	}
	if ask.Price-bid.Price > market.Tick && g.rng.IntN(insideSpreadOdds) == 0 {
		if side == market.Buy {
			return bid.Price + market.Tick
		}
		return ask.Price - market.Tick
	}
	depth := g.rng.IntN(g.opts.Levels + 2)
	if g.rng.IntN(nearTouchOdds) > 0 {
		depth = g.rng.IntN(nearTouchOdds)
	}
	if side == market.Buy {
		return bid.Price - market.Price(depth)*market.Tick
	}
	return ask.Price + market.Price(depth)*market.Tick
}

func (g *generator) sideOffset(side market.Side, ticks int) market.Price {
	if side == market.Buy {
		return -market.Price(ticks) * market.Tick
	}
	return market.Tick + market.Price(ticks)*market.Tick
}

func (g *generator) cancel() error {
	i := g.rng.IntN(len(g.live))
	o := g.live[i]
	if o.qty > 1 && g.rng.IntN(partialOdds) == 0 {
		cut := market.Qty(1 + g.rng.Int64N(int64(o.qty-1)))
		g.live[i].qty -= cut
		return g.record(market.Event{Type: market.Cancellation, OrderID: o.id, Size: cut, Price: o.price, Side: o.side})
	}
	g.live = slices.Delete(g.live, i, i+1)
	return g.record(market.Event{Type: market.Deletion, OrderID: o.id, Size: o.qty, Price: o.price, Side: o.side})
}

func (g *generator) marketOrder(aggressor market.Side) error {
	passive := aggressor.Opposite()
	remaining := g.marketSize(passive)
	for remaining > 0 {
		best, ok := g.book.Best(passive)
		if !ok {
			return nil
		}
		head := g.book.Queue(passive, best.Price)[0]
		qty := min(head.Qty, remaining)
		if err := g.execute(head.OrderID, passive, best.Price, qty); err != nil {
			return err
		}
		remaining -= qty
	}
	return nil
}

func (g *generator) marketSize(passive market.Side) market.Qty {
	levels := g.book.Levels(passive, 2)
	available := levels[0].Qty
	if len(levels) > 1 && g.rng.IntN(nearTouchOdds) == 0 {
		available += levels[1].Qty
	}
	return min(g.size(), available)
}

func (g *generator) execute(id market.OrderID, side market.Side, price market.Price, qty market.Qty) error {
	i := slices.IndexFunc(g.live, func(o resting) bool { return o.id == id })
	g.live[i].qty -= qty
	if g.live[i].qty == 0 {
		g.live = slices.Delete(g.live, i, i+1)
	}
	return g.record(market.Event{Type: market.Execution, OrderID: id, Size: qty, Price: price, Side: side})
}

func (g *generator) hidden(passive market.Side) error {
	best, ok := g.book.Best(passive)
	if !ok {
		return nil
	}
	g.hiddenID++
	return g.record(market.Event{
		Type: market.HiddenExecution, OrderID: g.hiddenID, Size: g.size(), Price: best.Price, Side: passive,
	})
}
