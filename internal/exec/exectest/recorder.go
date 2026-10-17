package exectest

import (
	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/market"
)

// Activation is an order the recorder received and the sequence number of the event that followed.
type Activation struct {
	Order    market.Order
	FirstSeq int
}

// Recorder is a model that never fills and remembers which orders reached it and when.
type Recorder struct {
	Activations []Activation
	Cancels     []market.OrderID
	pending     []market.Order
	open        []market.Order
}

var _ exec.Model = (*Recorder)(nil)

func (r *Recorder) Activate(order market.Order, _ book.View) error {
	r.pending = append(r.pending, order)
	r.open = append(r.open, order)
	return nil
}

func (r *Recorder) Cancel(id market.OrderID) error {
	r.Cancels = append(r.Cancels, id)
	return nil
}

func (r *Recorder) OnEvent(ev market.Event, _ book.View) []market.Fill {
	for _, o := range r.pending {
		r.Activations = append(r.Activations, Activation{Order: o, FirstSeq: ev.Seq})
	}
	r.pending = nil
	return nil
}

func (r *Recorder) OpenOrders() []market.Order {
	return r.open
}
