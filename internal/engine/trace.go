package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/l3queue"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

// EventStep represents exactly one message, even when timestamps repeat. ID is
// the exchange order. Frame and PnL include this event and no later decisions.
type EventStep struct {
	Frame       BookFrame      `json:"frame"`
	Seq         int            `json:"seq"`
	Type        string         `json:"type"`
	ID          market.OrderID `json:"id,string"`
	Side        string         `json:"side"`
	Price       market.Price   `json:"price"`
	Qty         market.Qty     `json:"qty"`
	PnL         market.Money   `json:"pnl"`
	Changes     []OrderChange  `json:"changes"`
	Corrections int            `json:"corrections"`
}

// OrderChange identifies one of our orders. Qty is the affected quantity and
// Remaining is the unfilled quantity still active. Before and After are visible
// shares ahead for queue changes. Unknown marks an unavailable queue boundary.
type OrderChange struct {
	ID               market.OrderID `json:"id"`
	Kind             string         `json:"kind"`
	Reason           string         `json:"reason"`
	Side             string         `json:"side"`
	Price            market.Price   `json:"price"`
	Qty              market.Qty     `json:"qty"`
	Remaining        market.Qty     `json:"remaining"`
	Before           market.Qty     `json:"before"`
	After            market.Qty     `json:"after"`
	Unknown          bool           `json:"unknown,omitempty"`
	PreviousPosition market.Qty     `json:"previousPosition,omitempty"`
	PreviousBest     market.Price   `json:"previousBest,omitempty"`
	ReplacementID    market.OrderID `json:"replacementId,omitempty"`
	ReplacementPrice market.Price   `json:"replacementPrice,omitempty"`
}

// TraceL3 runs the reference model, emitting every in-window event synchronously.
// Each step is independent and can be retained. Returning an error ends replay.
func TraceL3(ctx context.Context, in Input, algo strategy.Strategy, emit func(EventStep) error) (Result, error) {
	if emit == nil {
		return Result{}, fmt.Errorf("%w: missing trace consumer", ErrInput)
	}
	r, err := newRunner(in, l3queue.New(), algo)
	if err != nil {
		return Result{}, err
	}
	r.trace = &eventTrace{emit: emit}
	return r.run(ctx)
}

type eventTrace struct {
	emit        func(EventStep) error
	orders      []traceOrder
	changes     []OrderChange
	corrections int
}

type traceOrder struct {
	order   market.Order
	ahead   market.Qty
	total   market.Qty
	visible bool
	removed market.Qty
	taking  bool
}

func (t *eventTrace) start(r *runner, commands []command) {
	t.corrections = r.corrections
	t.changes = []OrderChange{}
	for i, c := range commands {
		if c.cancel != 0 {
			t.cancel(r, c.cancel, commands[i+1:])
			continue
		}
		t.activate(r, c.order)
	}
}

func (t *eventTrace) activate(r *runner, o market.Order) {
	entry := traceOrder{order: o}
	if o.Kind == market.Limit {
		entry.visible = true
		if len(r.in.Snapshots) > 0 {
			levels := r.book.Levels(o.Side, r.in.Levels)
			entry.visible = len(levels) < r.in.Levels || !o.Side.Improves(levels[len(levels)-1].Price, o.Price)
		}
		entry.ahead = r.book.LevelQty(o.Side, o.Price)
		entry.total = entry.ahead
	}
	t.orders = append(t.orders, entry)
	t.changes = append(t.changes, OrderChange{
		ID: o.ID, Kind: "activate", Reason: o.Kind.String(), Side: o.Side.String(), Price: o.Price,
		Qty: o.Qty, Remaining: o.Qty, Before: entry.ahead, After: entry.ahead, Unknown: !entry.visible,
	})
}

func (t *eventTrace) index(id market.OrderID) int {
	return slices.IndexFunc(t.orders, func(o traceOrder) bool { return o.order.ID == id })
}

func (t *eventTrace) cancel(r *runner, id market.OrderID, next []command) {
	i := t.index(id)
	if i < 0 {
		return
	}
	entry := t.orders[i]
	o := entry.order
	best, _ := r.book.Best(o.Side)
	change := OrderChange{
		ID: o.ID, Kind: "cancel", Reason: "strategy", Side: o.Side.String(), Price: o.Price, Qty: o.Qty,
		Before: entry.ahead, Unknown: !entry.visible, PreviousPosition: r.portfolio.Position(), PreviousBest: best.Price,
	}
	if len(next) > 0 {
		replacement := next[0].order
		if replacement.Side == o.Side && replacement.Price == best.Price && replacement.Price != o.Price && replacement.Kind == market.Limit {
			change.Reason = "reprice"
			change.ReplacementID = replacement.ID
			change.ReplacementPrice = replacement.Price
		}
	}
	t.orders = slices.Delete(t.orders, i, i+1)
	t.changes = append(t.changes, change)
}

func (t *eventTrace) message(r *runner, ev market.Event) {
	switch ev.Type {
	case market.Cancellation, market.Deletion, market.Execution:
	default:
		return
	}
	level := r.book.LevelQty(ev.Side, ev.Price)
	for i := range t.orders {
		entry := &t.orders[i]
		o := entry.order
		if entry.visible && o.Side == ev.Side && o.Price == ev.Price && !r.tape.model.IsBehind(o.ID, ev.OrderID) {
			entry.removed = min(entry.ahead, max(0, entry.total-level))
		}
	}
}

func (t *eventTrace) beforeMatch(r *runner) {
	for i := range t.orders {
		entry := &t.orders[i]
		entry.taking = r.tape.model.IsTaking(entry.order.ID, r.book)
	}
}

func (t *eventTrace) finish(r *runner, ev market.Event, fills []market.Fill) error {
	frame := r.bookFrame(ev.Time)
	for i := range frame.Orders {
		o := &frame.Orders[i]
		slot := t.index(o.ID)
		if slot < 0 {
			return fmt.Errorf("untracked resting order %d", o.ID)
		}
		entry := &t.orders[slot]
		t.queue(entry, ev, o)
		entry.ahead, entry.visible, entry.total, entry.removed = o.Ahead, o.Visible, o.Ahead+o.Behind, 0
	}
	for _, fill := range fills {
		slot := t.index(fill.OrderID)
		if slot < 0 || fill.Qty > t.orders[slot].order.Qty {
			return fmt.Errorf("unexpected fill of %d for order %d", fill.Qty, fill.OrderID)
		}
		entry := &t.orders[slot]
		entry.order.Qty -= fill.Qty
		t.changes = append(t.changes, OrderChange{
			ID: fill.OrderID, Kind: "fill", Reason: entry.matchReason(ev), Side: fill.Side.String(),
			Price: fill.Price, Qty: fill.Qty, Remaining: entry.order.Qty,
		})
	}
	t.settle()
	return t.emit(EventStep{
		Frame: frame, Seq: ev.Seq, Type: ev.Type.String(), ID: ev.OrderID,
		Side: ev.Side.String(), Price: ev.Price, Qty: ev.Size, PnL: r.portfolio.Valuation().PnL,
		Changes: t.changes, Corrections: r.corrections - t.corrections,
	})
}

func (e *traceOrder) matchReason(ev market.Event) string {
	switch {
	case e.taking:
		return "aggressive"
	case exec.CrossesUs(ev, e.order):
		return "cross"
	case exec.Against(ev, e.order) == exec.ThroughLimit:
		return "through"
	default:
		return "fifo"
	}
}

func (t *eventTrace) settle() {
	active := t.orders[:0]
	for _, entry := range t.orders {
		o := entry.order
		switch {
		case o.Qty == 0:
			continue
		case o.Kind == market.Market:
			t.changes = append(t.changes, OrderChange{
				ID: o.ID, Kind: "expire", Reason: "market", Side: o.Side.String(), Qty: o.Qty,
			})
		default:
			active = append(active, entry)
		}
	}
	t.orders = active
}

func (t *eventTrace) queue(entry *traceOrder, ev market.Event, current *BookOrder) {
	change := OrderChange{
		ID: current.ID, Kind: "adjust", Reason: "reconcile", Side: current.Side, Price: current.Price,
		Remaining: entry.order.Qty, Before: entry.ahead, After: current.Ahead,
	}
	if entry.visible != current.Visible {
		change.Unknown = true
		change.Reason = "hidden"
		if current.Visible {
			change.Reason = "visible"
		}
		t.changes = append(t.changes, change)
		return
	}
	if entry.removed > 0 {
		advance := change
		advance.Kind, advance.Reason = "advance", ev.Type.String()
		advance.Qty = entry.removed
		advance.After = entry.ahead - entry.removed
		t.changes = append(t.changes, advance)
		change.Before = advance.After
	}
	if change.Before != change.After {
		change.Qty = max(change.Before, change.After) - min(change.Before, change.After)
		t.changes = append(t.changes, change)
	}
}
