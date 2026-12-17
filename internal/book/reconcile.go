package book

import (
	"slices"

	"github.com/Victor3563/Fillcheck/internal/market"
)

// Reconcile makes the visible part of the book equal to an L2 snapshot recorded with the given
// number of levels per side, and returns how many levels it had to correct.
//
// Real files contain orders placed before the history began on levels deeper than the first
// snapshot shows. When such a level moves into view, its missing volume is added as anonymous
// volume at the front of the queue, which is where orders older than the history belong.
func (b *Book) Reconcile(snapshot market.Depth, levels int) int {
	b.visibleLevels = levels
	corrected := 0
	for _, side := range []market.Side{market.Buy, market.Sell} {
		corrected += b.ladder(side).reconcile(snapshot.Side(side), levels, b.index)
	}
	return corrected
}

func (d *ladder) reconcile(want []market.Level, levels int, index map[market.OrderID]locator) int {
	corrected := 0
	for i := 0; i < len(d.prices); {
		p := d.prices[i]
		if !d.isVisible(p, want, levels) {
			break
		}
		if containsPrice(want, p) {
			i++
			continue
		}
		d.clear(p, index)
		corrected++
	}
	for _, w := range want {
		if d.levelTotal(w.Price) != w.Qty {
			d.resize(w.Price, w.Qty, index)
			corrected++
		}
	}
	return corrected
}

func (d *ladder) isVisible(p market.Price, want []market.Level, levels int) bool {
	if len(want) < levels {
		return true
	}
	worst := want[len(want)-1].Price
	return !d.side.Improves(worst, p)
}

func (d *ladder) levelTotal(p market.Price) market.Qty {
	if l := d.at(p); l != nil {
		return l.total
	}
	return 0
}

func (d *ladder) clear(p market.Price, index map[market.OrderID]locator) {
	for _, e := range d.at(p).queue {
		delete(index, e.OrderID)
	}
	delete(d.levels, p)
	if i, found := slices.BinarySearchFunc(d.prices, p, d.compare); found {
		d.prices = slices.Delete(d.prices, i, i+1)
	}
}

func (d *ladder) resize(p market.Price, want market.Qty, index map[market.OrderID]locator) {
	l := d.ensure(p)
	if l.total < want {
		l.pushFront(want - l.total)
		return
	}
	for l.total > want {
		id := l.queue[0].OrderID
		if l.reduceAt(0, l.total-want) {
			delete(index, id)
		}
	}
}

func containsPrice(levels []market.Level, p market.Price) bool {
	return slices.ContainsFunc(levels, func(l market.Level) bool { return l.Price == p })
}
