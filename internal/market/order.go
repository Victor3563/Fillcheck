package market

import (
	"errors"
	"fmt"
)

type OrderKind int8

const (
	OrderKindUnknown OrderKind = iota
	Limit
	// Market orders take liquidity on activation; whatever is not filled then expires.
	Market
)

func (k OrderKind) String() string {
	switch k {
	case Limit:
		return "limit"
	case Market:
		return "market"
	default:
		return unknownName
	}
}

// Order is one of our own orders. Price is ignored for Market orders.
type Order struct {
	ID    OrderID
	Side  Side
	Kind  OrderKind
	Price Price
	Qty   Qty
}

var ErrInvalidOrder = errors.New("invalid order")

func (o Order) Validate() error {
	if !o.Side.IsValid() {
		return fmt.Errorf("%w: side %s", ErrInvalidOrder, o.Side)
	}
	if o.Qty <= 0 {
		return fmt.Errorf("%w: non-positive quantity %d", ErrInvalidOrder, o.Qty)
	}
	switch o.Kind {
	case Limit:
		if o.Price <= 0 || o.Price > MaxPrice {
			return fmt.Errorf("%w: limit price %d out of range", ErrInvalidOrder, o.Price)
		}
		return nil
	case Market:
		return nil
	default:
		return fmt.Errorf("%w: kind %s", ErrInvalidOrder, o.Kind)
	}
}

// Reaches reports whether the order would trade at price p.
func (o Order) Reaches(p Price) bool {
	return o.Kind == Market || o.Side.Reaches(o.Price, p)
}

// Fill is an execution of our order produced by an execution model on event Seq.
type Fill struct {
	OrderID OrderID
	Side    Side
	Price   Price
	Qty     Qty
	Time    Timestamp
	Seq     int
}

// Level is one price level of an L2 order book.
type Level struct {
	Price Price
	Qty   Qty
}

// Depth is an L2 snapshot: Bids from the highest price down, Asks from the lowest price up.
// Empty levels are omitted.
type Depth struct {
	Bids []Level
	Asks []Level
}

func (d Depth) Side(s Side) []Level {
	if s == Buy {
		return d.Bids
	}
	return d.Asks
}
