package engine

import (
	"errors"
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/market"
)

var ErrInput = errors.New("invalid run input")

// Window is the trading period, both ends inclusive. Events before Start only build the book.
type Window struct {
	Start market.Timestamp
	End   market.Timestamp
}

// Input is the history shared by all runs of a test. Runs only read it.
type Input struct {
	Events []market.Event
	// Snapshots, when present, hold the recorded book after each event; the rebuilt book is
	// reconciled with them so that its visible levels always match the data.
	Snapshots []market.Depth
	Levels    int
	Initial   market.Depth
	Window    Window
	Settings  Settings
}

// Settings are shared by every model of a test (NFR-01).
type Settings struct {
	FeePerShare market.Money
}

func (in Input) Validate() error {
	if len(in.Events) == 0 {
		return fmt.Errorf("%w: no events", ErrInput)
	}
	if len(in.Snapshots) != 0 && len(in.Snapshots) != len(in.Events) {
		return fmt.Errorf("%w: %d snapshots for %d events", ErrInput, len(in.Snapshots), len(in.Events))
	}
	if len(in.Snapshots) != 0 && in.Levels <= 0 {
		return fmt.Errorf("%w: snapshots without a level count", ErrInput)
	}
	if in.Window.Start < 0 {
		return fmt.Errorf("%w: negative window start %d", ErrInput, in.Window.Start)
	}
	if in.Window.Start > in.Window.End {
		return fmt.Errorf("%w: window starts at %s after it ends at %s", ErrInput, in.Window.Start, in.Window.End)
	}
	return nil
}
