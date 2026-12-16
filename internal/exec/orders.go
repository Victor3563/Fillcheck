package exec

import (
	"fmt"
	"slices"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/market"
)

// Resting is one of our active orders together with the model's own state S for it.
type Resting[S any] struct {
	Order     market.Order
	Remaining market.Qty
	// Fresh stays true until the first event that permits matching.
	Fresh bool
	State S
}

// Orders keeps a model's active orders in activation order, which keeps fills deterministic.
type Orders[S any] struct {
	active []*Resting[S]
}

func (o *Orders[S]) Add(order market.Order, state S) error {
	if err := order.Validate(); err != nil {
		return err
	}
	if o.find(order.ID) >= 0 {
		return fmt.Errorf("%w: %d", ErrDuplicateOrder, order.ID)
	}
	o.active = append(o.active, &Resting[S]{Order: order, Remaining: order.Qty, Fresh: true, State: state})
	return nil
}

func (o *Orders[S]) Cancel(id market.OrderID) error {
	i := o.find(id)
	if i < 0 {
		return fmt.Errorf("%w: %d", ErrUnknownOrder, id)
	}
	o.active = slices.Delete(o.active, i, i+1)
	return nil
}

func (o *Orders[S]) Active() []*Resting[S] {
	return o.active
}

// Pause suppresses matching on auction and halt markers and throughout a trading halt.
// Market orders expire on the activation event. Limit orders retain their priority.
func (o *Orders[S]) Pause(ev market.Event, view book.View) bool {
	if ev.Type != market.Cross && ev.Type != market.Halt && !view.Halted() {
		return false
	}
	o.removeClosed()
	return true
}

func (o *Orders[S]) removeClosed() {
	o.active = slices.DeleteFunc(o.active, func(r *Resting[S]) bool {
		return r.Remaining == 0 || r.Order.Kind == market.Market
	})
}

// Settle ends a matching event: filled orders leave, unfilled market orders expire, fresh orders age.
func (o *Orders[S]) Settle() {
	o.removeClosed()
	for _, r := range o.active {
		r.Fresh = false
	}
}

func (o *Orders[S]) Open() []market.Order {
	open := make([]market.Order, len(o.active))
	for i, r := range o.active {
		open[i] = r.Order
		open[i].Qty = r.Remaining
	}
	return open
}

func (o *Orders[S]) find(id market.OrderID) int {
	return slices.IndexFunc(o.active, func(r *Resting[S]) bool { return r.Order.ID == id })
}

// Fill executes up to qty of the order at price on event ev and returns the fill, or false
// if nothing is left to fill.
func (r *Resting[S]) Fill(price market.Price, qty market.Qty, ev market.Event) (market.Fill, bool) {
	qty = min(qty, r.Remaining)
	if qty <= 0 {
		return market.Fill{}, false
	}
	r.Remaining -= qty
	return market.Fill{
		OrderID: r.Order.ID, Side: r.Order.Side, Price: price, Qty: qty, Time: ev.Time, Seq: ev.Seq,
	}, true
}
