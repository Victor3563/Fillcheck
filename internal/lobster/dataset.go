package lobster

import (
	"fmt"
	"io"
	"os"

	"github.com/Victor3563/Fillcheck/internal/market"
)

// Dataset is one instrument-day: the events and the book after each of them.
type Dataset struct {
	Events    []market.Event
	Snapshots []market.Depth
	Levels    int
}

// Load reads a message file and its orderbook file and checks that they describe the same events.
func Load(messagePath, orderbookPath string) (Dataset, error) {
	events, err := readFile(messagePath, ParseMessages)
	if err != nil {
		return Dataset{}, err
	}
	var levels int
	snapshots, err := readFile(orderbookPath, func(r io.Reader) ([]market.Depth, error) {
		s, n, err := ParseOrderbook(r)
		levels = n
		return s, err
	})
	if err != nil {
		return Dataset{}, err
	}
	if len(events) != len(snapshots) {
		return Dataset{}, fmt.Errorf("%w: %d messages but %d orderbook rows", ErrFormat, len(events), len(snapshots))
	}
	if len(events) == 0 {
		return Dataset{}, fmt.Errorf("%w: %s has no events", ErrFormat, messagePath)
	}
	return Dataset{Events: events, Snapshots: snapshots, Levels: levels}, nil
}

func readFile[T any](path string, parse func(io.Reader) (T, error)) (T, error) {
	var zero T
	f, err := os.Open(path) //nolint:gosec // data paths come from the user's own test configuration
	if err != nil {
		return zero, fmt.Errorf("open data: %w", err)
	}
	defer f.Close()
	v, err := parse(f)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

// InitialDepth reconstructs the book before the first event from the snapshot taken after it.
func (d Dataset) InitialDepth() market.Depth {
	return undo(d.Snapshots[0], d.Events[0])
}

func undo(after market.Depth, ev market.Event) market.Depth {
	var delta market.Qty
	switch ev.Type {
	case market.Submission:
		delta = -ev.Size
	case market.Cancellation, market.Deletion, market.Execution:
		delta = ev.Size
	default:
		return after
	}
	before := market.Depth{Bids: cloneLevels(after.Bids), Asks: cloneLevels(after.Asks)}
	if ev.Side == market.Buy {
		before.Bids = adjust(before.Bids, ev.Price, delta, market.Buy)
	} else {
		before.Asks = adjust(before.Asks, ev.Price, delta, market.Sell)
	}
	return before
}

func cloneLevels(levels []market.Level) []market.Level {
	return append([]market.Level(nil), levels...)
}

func adjust(levels []market.Level, price market.Price, delta market.Qty, side market.Side) []market.Level {
	for i, l := range levels {
		if l.Price == price {
			levels[i].Qty += delta
			if levels[i].Qty <= 0 {
				return append(levels[:i], levels[i+1:]...)
			}
			return levels
		}
		if side.Improves(price, l.Price) {
			return insertLevel(levels, i, market.Level{Price: price, Qty: delta})
		}
	}
	return insertLevel(levels, len(levels), market.Level{Price: price, Qty: delta})
}

func insertLevel(levels []market.Level, i int, l market.Level) []market.Level {
	if l.Qty <= 0 {
		return levels
	}
	levels = append(levels, market.Level{})
	copy(levels[i+1:], levels[i:])
	levels[i] = l
	return levels
}
