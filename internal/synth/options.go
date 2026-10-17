package synth

import (
	"errors"
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	second           market.Timestamp = 1_000_000_000
	minute                            = 60 * second
	marketOpen                        = 34_200 * second
	defaultMeanGap                    = 50_000_000
	defaultStartBid  market.Price     = 1_000_000
	minLevels                         = 2
	maxLevels                         = 50
	maxDurationHours                  = 7
)

var ErrOptions = errors.New("synthetic data options")

type Options struct {
	Seed     uint64
	Ticker   string
	Date     string
	Start    market.Timestamp
	Duration market.Timestamp
	Levels   int
	// MeanGap is the average time between events.
	MeanGap market.Timestamp
}

func DefaultOptions() Options {
	return Options{
		Seed:     1,
		Ticker:   "SYNTH",
		Date:     "2012-06-21",
		Start:    marketOpen,
		Duration: 30 * minute,
		Levels:   10,
		MeanGap:  defaultMeanGap,
	}
}

func (o Options) Validate() error {
	if o.Ticker == "" || o.Date == "" {
		return fmt.Errorf("%w: ticker and date are required", ErrOptions)
	}
	if o.Levels < minLevels || o.Levels > maxLevels {
		return fmt.Errorf("%w: levels %d not in [%d, %d]", ErrOptions, o.Levels, minLevels, maxLevels)
	}
	return o.validateTiming()
}

func (o Options) validateTiming() error {
	switch {
	case o.Duration <= 0 || o.Duration > maxDurationHours*60*minute:
		return fmt.Errorf("%w: duration %d ns out of range", ErrOptions, o.Duration)
	case o.MeanGap <= 0 || o.MeanGap > o.Duration:
		return fmt.Errorf("%w: mean gap %d ns out of range", ErrOptions, o.MeanGap)
	case o.Start < 0 || o.Start%1_000_000 != 0:
		return fmt.Errorf("%w: start must be a non-negative whole millisecond", ErrOptions)
	default:
		return nil
	}
}
