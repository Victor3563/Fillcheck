// Package levelvolume is model 3 of ADR-0006: an aggressive order takes the visible volume of
// the opposite levels; a resting order fills by the volume of every trade that reaches its price,
// as if it were first in the queue.
package levelvolume

import (
	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const Name = "levelvolume"

type Model struct {
	orders exec.Orders[struct{}]
}

var _ exec.Model = (*Model)(nil)

func New() *Model {
	return &Model{}
}

func (m *Model) Activate(order market.Order, _ book.View) error {
	return m.orders.Add(order, struct{}{})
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
		if exec.Against(ev, r.Order) != exec.NotAgainst || exec.CrossesUs(ev, r.Order) {
			fills = exec.FillAtLimit(fills, r, ev.Size, ev)
		}
	}
	m.orders.Settle()
	return fills
}
