package exec

import (
	"errors"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/market"
)

var (
	ErrUnknownOrder   = errors.New("unknown order")
	ErrDuplicateOrder = errors.New("duplicate order id")
)

// Model emulates the exchange for our orders. The engine calls it in this order for every event:
// Activate and Cancel for actions the strategy took on the previous event, with the book as the
// strategy saw it; then OnEvent with the event and the book after it. A model never changes the book.
type Model interface {
	Activate(order market.Order, view book.View) error
	Cancel(id market.OrderID) error
	OnEvent(ev market.Event, view book.View) []market.Fill
	OpenOrders() []market.Order
}
