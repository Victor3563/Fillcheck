// Package tradequeue is model 4 of ADR-0006: a resting order waits behind the volume that was on
// its level when it arrived, and only trades on the tape reduce that queue. Cancellations by
// others are invisible on the tape, so the model is conservative.
package tradequeue

import (
	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const Name = "tradequeue"

type Model struct {
	orders exec.Orders[market.Qty]
}

var _ exec.Model = (*Model)(nil)

func New() *Model {
	return &Model{}
}

func (m *Model) Activate(order market.Order, view book.View) error {
	return m.orders.Add(order, view.LevelQty(order.Side, order.Price))
}

func (m *Model) Cancel(id market.OrderID) error {
	return m.orders.Cancel(id)
}

func (m *Model) OpenOrders() []market.Order {
	return m.orders.Open()
}

func (m *Model) OnEvent(ev market.Event, view book.View) []market.Fill {
	if m.orders.Pause(ev, view) {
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

func advanceQueue(r *exec.Resting[market.Qty], ev market.Event) market.Qty {
	if exec.CrossesUs(ev, r.Order) {
		return ev.Size
	}
	switch exec.Against(ev, r.Order) {
	case exec.AtLimit:
		consumed := min(r.State, ev.Size)
		r.State -= consumed
		return ev.Size - consumed
	case exec.ThroughLimit:
		r.State = 0
		return ev.Size
	default:
		return 0
	}
}
