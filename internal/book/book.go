package book

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/Victor3563/Fillcheck/internal/market"
)

var ErrDuplicateOrder = errors.New("duplicate order id")

const wholeOrder market.Qty = math.MaxInt64

// Book is the historical order book. It is not safe for concurrent use.
type Book struct {
	bids          *ladder
	asks          *ladder
	index         map[market.OrderID]locator
	visibleLevels int
	halted        bool
}

type locator struct {
	side  market.Side
	price market.Price
}

var _ View = (*Book)(nil)

func New() *Book {
	return &Book{
		bids:  newLadder(market.Buy),
		asks:  newLadder(market.Sell),
		index: make(map[market.OrderID]locator),
	}
}

// FromDepth starts a book whose levels hold only anonymous volume placed before the history began.
func FromDepth(d market.Depth) *Book {
	b := New()
	for _, side := range []market.Side{market.Buy, market.Sell} {
		for _, l := range d.Side(side) {
			if l.Qty > 0 {
				b.ladder(side).ensure(l.Price).pushFront(l.Qty)
			}
		}
	}
	return b
}

// Apply updates the book with one historical event. Events about orders the book has never seen
// consume anonymous volume on their level, because such orders were placed before the history began.
func (b *Book) Apply(ev market.Event) error {
	switch ev.Type {
	case market.Submission:
		return b.submit(ev)
	case market.Cancellation, market.Deletion, market.Execution:
		b.reduce(ev)
	case market.Halt:
		b.halted = ev.Price != market.TradingResumed
	default:
	}
	return nil
}

func (b *Book) submit(ev market.Event) error {
	if _, exists := b.index[ev.OrderID]; exists || ev.OrderID == market.AnonymousOrderID {
		return fmt.Errorf("%w: %d at event %d", ErrDuplicateOrder, ev.OrderID, ev.Seq)
	}
	b.ladder(ev.Side).ensure(ev.Price).push(QueueEntry{OrderID: ev.OrderID, Qty: ev.Size})
	b.index[ev.OrderID] = locator{side: ev.Side, price: ev.Price}
	return nil
}

func (b *Book) reduce(ev market.Event) {
	loc, known := b.index[ev.OrderID]
	id := ev.OrderID
	if !known {
		loc = locator{side: ev.Side, price: ev.Price}
		id = market.AnonymousOrderID
	}
	d := b.ladder(loc.side)
	l := d.at(loc.price)
	if l == nil {
		return
	}
	qty := ev.Size
	if ev.Type == market.Deletion && known {
		qty = wholeOrder
	}
	if l.reduce(id, qty) && known {
		delete(b.index, id)
	}
	d.dropIfEmpty(loc.price)
}

func (b *Book) Best(side market.Side) (market.Level, bool) {
	return b.ladder(side).best()
}

func (b *Book) Halted() bool {
	return b.halted
}

func (b *Book) visibleLevel(side market.Side, price market.Price) *level {
	d := b.ladder(side)
	n := b.visibleLevels
	if n > 0 && len(d.prices) >= n && side.Improves(d.prices[n-1], price) {
		return nil
	}
	return d.at(price)
}

func (b *Book) LevelQty(side market.Side, price market.Price) market.Qty {
	if l := b.visibleLevel(side, price); l != nil {
		return l.total
	}
	return 0
}

func (b *Book) Levels(side market.Side, n int) []market.Level {
	if b.visibleLevels > 0 && (n <= 0 || n > b.visibleLevels) {
		n = b.visibleLevels
	}
	return b.ladder(side).depth(n)
}

func (b *Book) Queue(side market.Side, price market.Price) []QueueEntry {
	if l := b.visibleLevel(side, price); l != nil {
		return slices.Clone(l.queue)
	}
	return nil
}

func (b *Book) Depth(n int) market.Depth {
	return market.Depth{Bids: b.Levels(market.Buy, n), Asks: b.Levels(market.Sell, n)}
}

func (b *Book) ladder(side market.Side) *ladder {
	if side == market.Buy {
		return b.bids
	}
	return b.asks
}
