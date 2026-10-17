// Package l3queue is model 5 of ADR-0006 and the reference for comparison: a resting order joins
// the tail of the FIFO queue rebuilt from individual exchange orders, the orders ahead of it
// leave by their own cancellations and executions, and an execution of an order that queued
// behind ours means that volume would have filled us first.
package l3queue

import (
	"slices"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const Name = "l3queue"

type Model struct {
	orders exec.Orders[*place]
}

var _ exec.Model = (*Model)(nil)

func New() *Model {
	return &Model{}
}

func (m *Model) Activate(order market.Order, view book.View) error {
	return m.orders.Add(order, &place{
		ahead:  view.Queue(order.Side, order.Price),
		behind: make(map[market.OrderID]bool),
	})
}

func (m *Model) Cancel(id market.OrderID) error {
	return m.orders.Cancel(id)
}

func (m *Model) OpenOrders() []market.Order {
	return m.orders.Open()
}

func (m *Model) OnEvent(ev market.Event, view book.View) []market.Fill {
	var fills []market.Fill
	for _, r := range m.orders.Active() {
		if taken, ok := exec.Aggress(r, ev, view); ok {
			fills = append(fills, taken...)
			continue
		}
		if r.Order.Kind == market.Market {
			continue
		}
		fills = exec.FillAtLimit(fills, r, passiveQty(r, ev), ev)
	}
	m.orders.Settle()
	return fills
}

func passiveQty(r *exec.Resting[*place], ev market.Event) market.Qty {
	if exec.CrossesUs(ev, r.Order) {
		return ev.Size
	}
	switch exec.Against(ev, r.Order) {
	case exec.ThroughLimit:
		r.State.ahead = nil
		return ev.Size
	case exec.AtLimit:
		if ev.Type == market.Execution {
			return r.State.execute(ev)
		}
		return 0
	default:
		if ev.Side == r.Order.Side && ev.Price == r.Order.Price {
			r.State.observe(ev)
		}
		return 0
	}
}

// place is our order's position in the level queue: the orders ahead of it with what is left of
// them, and the IDs of orders that joined the level after it.
type place struct {
	ahead  []book.QueueEntry
	behind map[market.OrderID]bool
}

func (p *place) execute(ev market.Event) market.Qty {
	if p.behind[ev.OrderID] {
		return ev.Size
	}
	p.reduceAhead(ev.OrderID, ev.Size)
	return 0
}

func (p *place) observe(ev market.Event) {
	switch ev.Type {
	case market.Submission:
		p.behind[ev.OrderID] = true
	case market.Cancellation:
		p.reduceAhead(ev.OrderID, ev.Size)
	case market.Deletion:
		if p.behind[ev.OrderID] {
			delete(p.behind, ev.OrderID)
			return
		}
		p.reduceAhead(ev.OrderID, ev.Size)
	default:
	}
}

func (p *place) reduceAhead(id market.OrderID, qty market.Qty) {
	if p.behind[id] {
		return
	}
	i := slices.IndexFunc(p.ahead, func(e book.QueueEntry) bool { return e.OrderID == id })
	if i < 0 {
		i = slices.IndexFunc(p.ahead, func(e book.QueueEntry) bool { return e.OrderID == market.AnonymousOrderID })
	}
	if i < 0 {
		return
	}
	p.ahead[i].Qty -= min(qty, p.ahead[i].Qty)
	if p.ahead[i].Qty == 0 {
		p.ahead = slices.Delete(p.ahead, i, i+1)
	}
}
