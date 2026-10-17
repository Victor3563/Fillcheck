// Package slippage is model 2 of ADR-0006: model 1 with every fill price worse by a fixed number
// of ticks, higher for buys and lower for sells.
package slippage

import (
	"errors"
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	Name         = "slippage"
	DefaultTicks = 1
	maxTicks     = 10_000
)

var ErrTicks = errors.New("slippage ticks out of range")

func New(ticks int64) (exec.Model, error) {
	if ticks < 0 || ticks > maxTicks {
		return nil, fmt.Errorf("%w: %d not in [0, %d]", ErrTicks, ticks, maxTicks)
	}
	return &exec.Touch{Slippage: market.Price(ticks) * market.Tick}, nil
}
