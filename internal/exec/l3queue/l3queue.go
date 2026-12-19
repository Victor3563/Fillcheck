// Package l3queue is model 5 of ADR-0006 and the reference for comparison: a resting order joins
// the tail of the FIFO queue rebuilt from individual exchange orders, the orders ahead of it
// leave by their own cancellations and executions, and an execution of an order that queued
// behind ours means that volume would have filled us first.
package l3queue

import (
	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const Name = "l3queue"

type Model struct {
	orders exec.Orders[behind]
}

var _ exec.Model = (*Model)(nil)

func New() *Model {
	return &Model{}
}

func (m *Model) Activate(order market.Order, _ book.View) error {
	return m.orders.Add(order, behind{})
}

func (m *Model) Cancel(id market.OrderID) error {
	return m.orders.Cancel(id)
}

func (m *Model) OpenOrders() []market.Order {
	return m.orders.Open()
}

// IsTaking checks the aggressive branch before a matching event. Limits activated
// during a trading halt stay fresh until matching resumes.
func (m *Model) IsTaking(id market.OrderID, view book.View) bool {
	for _, r := range m.orders.Active() {
		if r.Order.ID == id {
			return r.Fresh && exec.IsAggressive(r.Order, view)
		}
	}
	return false
}

// IsBehind reports whether an exchange order on the same level arrived after
// our active order. Anonymous volume always precedes our order.
func (m *Model) IsBehind(ours, exchange market.OrderID) bool {
	for _, r := range m.orders.Active() {
		if r.Order.ID == ours {
			return r.State[exchange]
		}
	}
	return false
}

func (m *Model) OnEvent(ev market.Event, view book.View) []market.Fill {
	if m.orders.Pause(ev, view) {
		for _, r := range m.orders.Active() {
			r.State.observe(r.Order, ev)
		}
		return nil
	}
	var fills []market.Fill
	for _, r := range m.orders.Active() {
		if taken, ok := exec.Aggress(r, ev, view); ok {
			fills = append(fills, taken...)
			continue
		}
		if r.Order.Kind == market.Market {
			continue
		}
		fills = exec.FillAtLimit(fills, r, advanceQueue(r, ev), ev)
	}
	m.orders.Settle()
	return fills
}

func advanceQueue(r *exec.Resting[behind], ev market.Event) market.Qty {
	if exec.CrossesUs(ev, r.Order) {
		return ev.Size
	}
	switch exec.Against(ev, r.Order) {
	case exec.ThroughLimit:
		return ev.Size
	case exec.AtLimit:
		if ev.Type == market.Execution && r.State[ev.OrderID] {
			return ev.Size
		}
		return 0
	default:
		r.State.observe(r.Order, ev)
		return 0
	}
}

// behind holds the orders that joined our level after our order. In a FIFO queue every
// execution of such an order would have filled ours first; executions and cancellations of the
// orders ahead, the anonymous volume included, never fill us, so they need no bookkeeping.
type behind map[market.OrderID]bool

func (b behind) observe(order market.Order, ev market.Event) {
	if ev.Side != order.Side || ev.Price != order.Price {
		return
	}
	switch ev.Type {
	case market.Submission:
		b[ev.OrderID] = true
	case market.Deletion:
		delete(b, ev.OrderID)
	default:
	}
}
