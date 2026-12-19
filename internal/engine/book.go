package engine

import (
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/l3queue"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	playbackDepth   = 10
	maxQueueEntries = 256
)

// BookFrame records the reference model at an equity sample, after all events
// through Time. Bids and Asks are historical, best first, excluding our orders.
type BookFrame struct {
	Time     market.Timestamp `json:"time"`
	Bids     []BookLevel      `json:"bids"`
	Asks     []BookLevel      `json:"asks"`
	Orders   []BookOrder      `json:"orders"`
	Halted   bool             `json:"halted"`
	Position market.Qty       `json:"position"`
	LastFill *BookFill        `json:"lastFill,omitempty"`
	Fills    int              `json:"fills"`
}

type BookLevel struct {
	Price market.Price `json:"price"`
	Qty   market.Qty   `json:"qty"`
}

// BookOrder reports remaining quantity and exchange priority for one active
// limit. When Visible is false the queue is unknown. Ahead includes Anonymous.
// Aggregated queues keep exact volumes and omit individual entries.
type BookOrder struct {
	ID         market.OrderID `json:"id"`
	Side       string         `json:"side"`
	Price      market.Price   `json:"price"`
	Qty        market.Qty     `json:"qty"`
	Ahead      market.Qty     `json:"ahead"`
	Behind     market.Qty     `json:"behind"`
	Anonymous  market.Qty     `json:"anonymous"`
	Visible    bool           `json:"visible"`
	Aggregated bool           `json:"aggregated,omitempty"`
	Entries    []BookEntry    `json:"entries,omitempty"`
}

type BookEntry struct {
	ID     market.OrderID `json:"id,string"`
	Qty    market.Qty     `json:"qty"`
	Behind bool           `json:"behind"`
}

type BookFill struct {
	ID    market.OrderID   `json:"id"`
	Side  string           `json:"side"`
	Price market.Price     `json:"price"`
	Qty   market.Qty       `json:"qty"`
	Time  market.Timestamp `json:"time"`
}

type bookTape struct {
	model  *l3queue.Model
	frames []BookFrame
	fills  int
	last   market.Fill
}

func newBookTape(model exec.Model, samples int) bookTape {
	if m, ok := model.(*l3queue.Model); ok {
		return bookTape{model: m, frames: make([]BookFrame, 0, samples)}
	}
	return bookTape{}
}

func (t *bookTape) observe(fills []market.Fill) {
	if t.model != nil && len(fills) != 0 {
		t.fills += len(fills)
		t.last = fills[len(fills)-1]
	}
}

func (r *runner) captureThrough(until market.Timestamp) {
	if r.tape.model == nil {
		return
	}
	for i := len(r.tape.frames); i < len(r.curve.points) && r.curve.points[i].Time <= until; i++ {
		r.tape.frames = append(r.tape.frames, r.bookFrame(r.curve.points[i].Time))
	}
}

func (r *runner) bookFrame(at market.Timestamp) BookFrame {
	bids := r.book.Levels(market.Buy, max(playbackDepth, r.in.Levels))
	asks := r.book.Levels(market.Sell, max(playbackDepth, r.in.Levels))
	open := r.tape.model.OpenOrders()
	f := BookFrame{
		Time: at, Bids: bookLevels(bids), Asks: bookLevels(asks),
		Halted: r.book.Halted(), Position: r.portfolio.Position(), Fills: r.tape.fills,
		Orders: make([]BookOrder, len(open)),
	}
	if f.Fills > 0 {
		last := r.tape.last
		f.LastFill = &BookFill{ID: last.OrderID, Side: last.Side.String(), Price: last.Price, Qty: last.Qty, Time: last.Time}
	}
	for i, o := range open {
		levels := bids
		if o.Side == market.Sell {
			levels = asks
		}
		f.Orders[i] = r.bookOrder(o, levels)
	}
	return f
}

func bookLevels(levels []market.Level) []BookLevel {
	out := make([]BookLevel, min(len(levels), playbackDepth))
	for i := range out {
		out[i] = BookLevel{Price: levels[i].Price, Qty: levels[i].Qty}
	}
	return out
}

func (r *runner) bookOrder(o market.Order, levels []market.Level) BookOrder {
	result := BookOrder{ID: o.ID, Side: o.Side.String(), Price: o.Price, Qty: o.Qty}
	if len(r.in.Snapshots) > 0 && len(levels) == r.in.Levels && o.Side.Improves(levels[len(levels)-1].Price, o.Price) {
		return result
	}
	result.Visible = true
	queue := r.book.Queue(o.Side, o.Price)
	result.Aggregated = len(queue) > maxQueueEntries
	if !result.Aggregated && len(queue) > 0 {
		result.Entries = make([]BookEntry, 0, len(queue))
	}
	for _, e := range queue {
		result.recordEntry(BookEntry{ID: e.OrderID, Qty: e.Qty, Behind: r.tape.model.IsBehind(o.ID, e.OrderID)})
	}
	return result
}

func (o *BookOrder) recordEntry(e BookEntry) {
	if !o.Aggregated {
		o.Entries = append(o.Entries, e)
	}
	if e.Behind {
		o.Behind += e.Qty
	} else {
		o.Ahead += e.Qty
	}
	if e.ID == market.AnonymousOrderID {
		o.Anonymous += e.Qty
	}
}
