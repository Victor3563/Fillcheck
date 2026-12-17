package market

import (
	"errors"
	"fmt"
)

// EventType follows the LOBSTER message type codes.
type EventType int8

const (
	EventUnknown EventType = iota
	Submission
	Cancellation
	Deletion
	Execution
	HiddenExecution
	Cross
	Halt
)

// TradingResumed is the only type-7 price that reopens trading. LOBSTER uses -1 for
// a halt and 0 for the quotation-only period.
const TradingResumed Price = 1

func (t EventType) String() string {
	switch t {
	case Submission:
		return "submission"
	case Cancellation:
		return "cancellation"
	case Deletion:
		return "deletion"
	case Execution:
		return "execution"
	case HiddenExecution:
		return "hidden-execution"
	case Cross:
		return "cross"
	case Halt:
		return "halt"
	default:
		return unknownName
	}
}

// OrderID identifies an exchange order in the history, or one of our own orders.
// The two ID spaces never meet: our orders live only inside execution models.
type OrderID int64

// AnonymousOrderID marks resting volume whose orders were placed before the history begins.
const AnonymousOrderID OrderID = 0

// Event is one historical exchange message.
//
// Seq is the position in the history and the only ordering key: several events may share Time.
// For Execution and HiddenExecution, Side is the side of the resting order that was hit.
type Event struct {
	Seq     int
	Time    Timestamp
	Type    EventType
	OrderID OrderID
	Size    Qty
	Price   Price
	Side    Side
}

var ErrInvalidEvent = errors.New("invalid event")

func (e Event) IsTrade() bool {
	return e.Type == Execution || e.Type == HiddenExecution
}

func (e Event) Validate() error {
	if e.Time < 0 {
		return fmt.Errorf("%w: negative time %d", ErrInvalidEvent, e.Time)
	}
	switch e.Type {
	case Submission, Cancellation, Deletion, Execution, HiddenExecution, Cross:
		return e.validateOrderEvent()
	case Halt:
		return nil
	default:
		return fmt.Errorf("%w: unknown type %d", ErrInvalidEvent, e.Type)
	}
}

func (e Event) validateOrderEvent() error {
	if e.Size <= 0 {
		return fmt.Errorf("%w: %s with non-positive size %d", ErrInvalidEvent, e.Type, e.Size)
	}
	if e.Price <= 0 || e.Price > MaxPrice {
		return fmt.Errorf("%w: %s with price %d out of range", ErrInvalidEvent, e.Type, e.Price)
	}
	if !e.Side.IsValid() {
		return fmt.Errorf("%w: %s without side", ErrInvalidEvent, e.Type)
	}
	return nil
}
