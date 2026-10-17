package strategy

import (
	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/market"
)

// MarketView shows the book after the current event, never later ones (NFR-04).
type MarketView interface {
	book.View
	Time() market.Timestamp
	Position() market.Qty
	// OpenOrders lists our active orders with their remaining quantity, oldest first.
	OpenOrders() []market.Order
}

// OrderSink collects the strategy's actions. They take effect from the next event (ADR-0004).
type OrderSink interface {
	PlaceLimit(side market.Side, price market.Price, qty market.Qty) (market.OrderID, error)
	PlaceMarket(side market.Side, qty market.Qty) (market.OrderID, error)
	// Cancel withdraws an order; cancelling an order that is already filled or unknown does nothing.
	Cancel(id market.OrderID)
}

// Strategy is a user's trading algorithm. A fresh instance is created for every run.
type Strategy interface {
	OnEvent(view MarketView, ev market.Event, orders OrderSink)
	OnFill(fill market.Fill, orders OrderSink)
}

type Factory func(params *Params) (Strategy, error)
