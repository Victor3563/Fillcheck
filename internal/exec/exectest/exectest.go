// Package exectest holds the contract every execution model must satisfy and a recording model
// for engine tests.
package exectest

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	Bid       market.Price = 1_000_000
	Ask       market.Price = 1_000_100
	Below     market.Price = 999_900
	bidVolume market.Qty   = 300
	askVolume market.Qty   = 500
)

// Contract describes the model under test.
type Contract struct {
	New func() exec.Model
	// PriceMayBeWorse is set for models whose fill price may be worse than the limit by design.
	PriceMayBeWorse bool
}

// Book returns a one-level book: bid 100.00 × 300, ask 100.01 × 500.
func Book() *book.Book {
	return book.FromDepth(market.Depth{
		Bids: []market.Level{{Price: Bid, Qty: bidVolume}},
		Asks: []market.Level{{Price: Ask, Qty: askVolume}},
	})
}

func LimitBuy(id market.OrderID, price market.Price, qty market.Qty) market.Order {
	return market.Order{ID: id, Side: market.Buy, Kind: market.Limit, Price: price, Qty: qty}
}

func LimitSell(id market.OrderID, price market.Price, qty market.Qty) market.Order {
	return market.Order{ID: id, Side: market.Sell, Kind: market.Limit, Price: price, Qty: qty}
}

// SellHitsBid is a trade where an incoming sell order executed a resting bid.
func SellHitsBid(seq int, id market.OrderID, price market.Price, qty market.Qty) market.Event {
	return market.Event{Seq: seq, Time: market.Timestamp(seq), Type: market.Execution, OrderID: id, Size: qty, Price: price, Side: market.Buy}
}

// Quiet is an event far from the top of the book that no model reacts to.
func Quiet(seq int) market.Event {
	return market.Event{Seq: seq, Time: market.Timestamp(seq), Type: market.Submission, OrderID: market.OrderID(1_000_000 + seq), Size: 1, Price: 900_000, Side: market.Buy}
}

func MustActivate(t *testing.T, m exec.Model, order market.Order, view book.View) {
	t.Helper()
	if err := m.Activate(order, view); err != nil {
		t.Fatalf("Activate(%+v) error = %v", order, err)
	}
}

func TotalQty(fills []market.Fill) market.Qty {
	var total market.Qty
	for _, f := range fills {
		total += f.Qty
	}
	return total
}

// RunContract checks the properties shared by all five models (ADR-0006).
func RunContract(t *testing.T, c Contract) {
	t.Helper()
	t.Run("rejects invalid order", rejectsInvalid(c))
	t.Run("rejects duplicate id", rejectsDuplicate(c))
	t.Run("cancel of unknown order", cancelUnknown(c))
	t.Run("never fills more than order size", noOverfill(c))
	t.Run("cancelled order never fills", cancelled(c))
	t.Run("market order expires after activation event", marketExpires(c))
	t.Run("halt and auction markers block matching", nonTradingEvents(c))
	t.Run("aggressive limit fills within limit", aggressive(c))
	t.Run("own orders do not share liquidity", independentOrders(c))
	t.Run("passive orders see the same historical trade", independentPassiveOrders(c))
	t.Run("fill carries event time and sequence", fillStamp(c))
	t.Run("does not change the book", bookUntouched(c))
}

func rejectsInvalid(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()

		// Act
		err := m.Activate(LimitBuy(1, Bid, 0), Book())

		// Assert
		if !errors.Is(err, market.ErrInvalidOrder) {
			t.Errorf("Activate(zero qty) error = %v, want ErrInvalidOrder", err)
		}
	}
}

func rejectsDuplicate(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		MustActivate(t, m, LimitBuy(1, Below, 10), Book())

		// Act
		err := m.Activate(LimitBuy(1, Below, 10), Book())

		// Assert
		if !errors.Is(err, exec.ErrDuplicateOrder) {
			t.Errorf("second Activate() error = %v, want ErrDuplicateOrder", err)
		}
	}
}

func cancelUnknown(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()

		// Act
		err := m.Cancel(42)

		// Assert
		if !errors.Is(err, exec.ErrUnknownOrder) {
			t.Errorf("Cancel(42) error = %v, want ErrUnknownOrder", err)
		}
	}
}

func noOverfill(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := Book()
		MustActivate(t, m, LimitBuy(1, Bid, 100), b)
		var fills []market.Fill

		// Act
		for seq := range 20 {
			fills = append(fills, m.OnEvent(SellHitsBid(seq, market.OrderID(seq+1), Below, 1_000), b)...)
		}

		// Assert
		if got := TotalQty(fills); got != 100 {
			t.Errorf("total filled = %d, want exactly 100", got)
		}
		for _, f := range fills {
			if f.Qty <= 0 {
				t.Errorf("fill %+v has non-positive quantity", f)
			}
			if !c.PriceMayBeWorse && f.Price > Bid {
				t.Errorf("fill %+v above limit %d", f, Bid)
			}
		}
		if open := m.OpenOrders(); len(open) != 0 {
			t.Errorf("OpenOrders() = %+v, want none after full fill", open)
		}
	}
}

func cancelled(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := Book()
		MustActivate(t, m, LimitBuy(1, Bid, 100), b)
		if err := m.Cancel(1); err != nil {
			t.Fatalf("Cancel() error = %v", err)
		}

		// Act
		fills := m.OnEvent(SellHitsBid(0, 9, Below, 1_000), b)

		// Assert
		if len(fills) != 0 {
			t.Errorf("fills after cancel = %+v, want none", fills)
		}
	}
}

func marketExpires(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := book.FromDepth(market.Depth{Bids: []market.Level{{Price: Bid, Qty: bidVolume}}})
		MustActivate(t, m, market.Order{ID: 1, Side: market.Buy, Kind: market.Market, Qty: 10}, b)

		// Act
		fills := m.OnEvent(Quiet(0), b)

		// Assert
		if len(fills) != 0 || len(m.OpenOrders()) != 0 {
			t.Errorf("fills = %+v, open = %+v; want no fills and no open orders", fills, m.OpenOrders())
		}
	}
}

func nonTradingEvents(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := Book()
		limit := LimitBuy(1, Ask, 20)
		MustActivate(t, m, limit, b)
		events := []market.Event{
			{Type: market.Halt, Price: -1},
			{Type: market.Halt, Price: 0},
			Quiet(2),
			{Type: market.Halt, Price: market.TradingResumed},
			{Type: market.Cross, Size: 10, Price: Ask, Side: market.Sell},
		}

		// Act
		for i, ev := range events {
			MustActivate(t, m, market.Order{ID: market.OrderID(i + 2), Side: market.Sell, Kind: market.Market, Qty: 10}, b)
			if err := b.Apply(ev); err != nil {
				t.Fatalf("Apply() error = %v", err)
			}
			if fills := m.OnEvent(ev, b); len(fills) != 0 {
				t.Fatalf("event %d unexpectedly filled %+v", i, fills)
			}
		}
		open := m.OpenOrders()
		fills := m.OnEvent(Quiet(5), b)

		// Assert
		if !cmp.Equal(open, []market.Order{limit}) {
			t.Errorf("open orders = %+v, want only limit %+v", open, limit)
		}
		if len(fills) != 1 || fills[0].OrderID != limit.ID || fills[0].Qty != limit.Qty {
			t.Errorf("fills after reopening = %+v, want one limit fill", fills)
		}
	}
}

func aggressive(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := Book()
		limit := Ask + market.Tick
		MustActivate(t, m, LimitBuy(1, limit, 50), b)

		// Act
		fills := m.OnEvent(Quiet(0), b)

		// Assert
		if got := TotalQty(fills); got != 50 {
			t.Fatalf("filled %d, want 50", got)
		}
		for _, f := range fills {
			if !c.PriceMayBeWorse && f.Price > limit {
				t.Errorf("fill %+v above limit %d", f, limit)
			}
		}
	}
}

func independentOrders(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := Book()
		MustActivate(t, m, LimitBuy(1, Ask, 400), b)
		MustActivate(t, m, LimitBuy(2, Ask, 400), b)

		// Act
		fills := m.OnEvent(Quiet(0), b)

		// Assert
		filled := map[market.OrderID]market.Qty{}
		for _, f := range fills {
			filled[f.OrderID] += f.Qty
		}
		if filled[1] != 400 || filled[2] != 400 {
			t.Errorf("filled %v, want 400 for each order", filled)
		}
	}
}

func independentPassiveOrders(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := Book()
		MustActivate(t, m, LimitBuy(1, Bid, 30), b)
		MustActivate(t, m, LimitBuy(2, Bid, 30), b)
		m.OnEvent(Quiet(0), b)
		trade := SellHitsBid(1, 7, Below, 30)

		// Act
		fills := m.OnEvent(trade, b)

		// Assert
		if len(fills) != 2 || fills[0].OrderID != 1 || fills[1].OrderID != 2 || TotalQty(fills) != 2*trade.Size {
			t.Errorf("fills = %+v, want both independent orders to see the same 30 shares (ADR-0006)", fills)
		}
	}
}

func fillStamp(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := Book()
		MustActivate(t, m, LimitBuy(7, Ask, 10), b)
		ev := Quiet(3)
		ev.Time = 34_200_000_000_123

		// Act
		fills := m.OnEvent(ev, b)

		// Assert
		if len(fills) == 0 {
			t.Fatal("no fills, want one")
		}
		f := fills[0]
		if f.OrderID != 7 || f.Side != market.Buy || f.Seq != 3 || f.Time != ev.Time {
			t.Errorf("fill = %+v, want order 7, buy, seq 3, time %d", f, ev.Time)
		}
	}
}

func bookUntouched(c Contract) func(*testing.T) {
	return func(t *testing.T) {
		// Arrange
		m := c.New()
		b := Book()
		before := b.Depth(0)
		MustActivate(t, m, LimitBuy(1, Ask, 50), b)

		// Act
		m.OnEvent(Quiet(0), b)

		// Assert
		if diff := cmp.Diff(before, b.Depth(0)); diff != "" {
			t.Errorf("book changed (-before +after):\n%s", diff)
		}
	}
}

// BuyLiftsAsk is a trade where an incoming buy order executed a resting ask.
func BuyLiftsAsk(seq int, id market.OrderID, price market.Price, qty market.Qty) market.Event {
	return market.Event{Seq: seq, Time: market.Timestamp(seq), Type: market.Execution, OrderID: id, Size: qty, Price: price, Side: market.Sell}
}

// Msg is an arbitrary historical event without its position in the history.
type Msg struct {
	Type  market.EventType
	ID    market.OrderID
	Side  market.Side
	Price market.Price
	Qty   market.Qty
}

// At places the message at sequence number seq, with the time equal to seq.
func (m Msg) At(seq int) market.Event {
	return market.Event{Seq: seq, Time: market.Timestamp(seq), Type: m.Type, OrderID: m.ID, Size: m.Qty, Price: m.Price, Side: m.Side}
}
