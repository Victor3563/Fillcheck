// Package eventprice is model 1 of ADR-0006, the naive backtest: an order fills in full at its
// limit as soon as the market touches that price; an aggressive order fills in full at the best
// opposite price. Volume and queue are ignored.
package eventprice

import "github.com/Victor3563/Fillcheck/internal/exec"

const Name = "eventprice"

func New() exec.Model {
	return &exec.Touch{}
}
