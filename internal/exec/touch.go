package exec

import (
	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/market"
)

// Touch is the naive model behind eventprice and slippage: an order fills in full as soon as the
// market touches its price, ignoring volume and queue, and the fill price is worse by Slippage.
type Touch struct {
	Slippage market.Price
	orders   Orders[struct{}]
}

var _ Model = (*Touch)(nil)

func (m *Touch) Activate(order market.Order, _ book.View) error {
	return m.orders.Add(order, struct{}{})
}

func (m *Touch) Cancel(id market.OrderID) error {
	return m.orders.Cancel(id)
}

func (m *Touch) OpenOrders() []market.Order {
	return m.orders.Open()
}

func (m *Touch) OnEvent(ev market.Event, view book.View) []market.Fill {
	if m.orders.Pause(ev, view) {
		return nil
	}
	var fills []market.Fill
	for _, r := range m.orders.Active() {
		price, ok := m.touchPrice(r, ev, view)
		if !ok {
			continue
		}
		if f, filled := r.Fill(m.worsen(r.Order.Side, price), r.Remaining, ev); filled {
			fills = append(fills, f)
		}
	}
	m.orders.Settle()
	return fills
}

func (m *Touch) touchPrice(r *Resting[struct{}], ev market.Event, view book.View) (market.Price, bool) {
	best, hasOpposite := view.Best(r.Order.Side.Opposite())
	if r.Fresh && hasOpposite && r.Order.Reaches(best.Price) {
		return best.Price, true
	}
	if r.Order.Kind == market.Market {
		return 0, false
	}
	touched := (hasOpposite && r.Order.Reaches(best.Price)) ||
		Against(ev, r.Order) != NotAgainst ||
		CrossesUs(ev, r.Order)
	return r.Order.Price, touched
}

func (m *Touch) worsen(side market.Side, price market.Price) market.Price {
	if side == market.Buy {
		return price + m.Slippage
	}
	return max(price-m.Slippage, 1)
}
