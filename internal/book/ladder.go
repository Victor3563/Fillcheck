package book

import (
	"slices"

	"github.com/Victor3563/Fillcheck/internal/market"
)

type level struct {
	queue []QueueEntry
	total market.Qty
}

func (l *level) push(e QueueEntry) {
	l.queue = append(l.queue, e)
	l.total += e.Qty
}

func (l *level) pushFront(qty market.Qty) {
	l.total += qty
	if len(l.queue) > 0 && l.queue[0].OrderID == market.AnonymousOrderID {
		l.queue[0].Qty += qty
		return
	}
	l.queue = slices.Insert(l.queue, 0, QueueEntry{OrderID: market.AnonymousOrderID, Qty: qty})
}

func (l *level) reduce(id market.OrderID, qty market.Qty) (removed bool) {
	i := slices.IndexFunc(l.queue, func(e QueueEntry) bool { return e.OrderID == id })
	if i < 0 {
		return false
	}
	return l.reduceAt(i, qty)
}

func (l *level) reduceAt(i int, qty market.Qty) (removed bool) {
	qty = min(qty, l.queue[i].Qty)
	l.queue[i].Qty -= qty
	l.total -= qty
	if l.queue[i].Qty > 0 {
		return false
	}
	l.queue = slices.Delete(l.queue, i, i+1)
	return true
}

type ladder struct {
	side   market.Side
	prices []market.Price
	levels map[market.Price]*level
}

func newLadder(side market.Side) *ladder {
	return &ladder{side: side, levels: make(map[market.Price]*level)}
}

func (d *ladder) at(price market.Price) *level {
	return d.levels[price]
}

func (d *ladder) ensure(price market.Price) *level {
	if l, ok := d.levels[price]; ok {
		return l
	}
	l := &level{}
	d.levels[price] = l
	i, _ := slices.BinarySearchFunc(d.prices, price, d.compare)
	d.prices = slices.Insert(d.prices, i, price)
	return l
}

func (d *ladder) dropIfEmpty(price market.Price) {
	l, ok := d.levels[price]
	if !ok || l.total > 0 {
		return
	}
	delete(d.levels, price)
	if i, found := slices.BinarySearchFunc(d.prices, price, d.compare); found {
		d.prices = slices.Delete(d.prices, i, i+1)
	}
}

func (d *ladder) compare(a, b market.Price) int {
	switch {
	case a == b:
		return 0
	case d.side.Improves(a, b):
		return -1
	default:
		return 1
	}
}

func (d *ladder) best() (market.Level, bool) {
	if len(d.prices) == 0 {
		return market.Level{}, false
	}
	p := d.prices[0]
	return market.Level{Price: p, Qty: d.levels[p].total}, true
}

func (d *ladder) depth(n int) []market.Level {
	if n <= 0 || n > len(d.prices) {
		n = len(d.prices)
	}
	out := make([]market.Level, n)
	for i, p := range d.prices[:n] {
		out[i] = market.Level{Price: p, Qty: d.levels[p].total}
	}
	return out
}
