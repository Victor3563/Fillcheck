package strategies

import (
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

const IdleName = "idle"

// Idle never trades. It is the control strategy of TC-02.
type Idle struct{}

func NewIdle(*strategy.Params) (strategy.Strategy, error) {
	return Idle{}, nil
}

func (Idle) OnEvent(strategy.MarketView, market.Event, strategy.OrderSink) {}

func (Idle) OnFill(market.Fill, strategy.OrderSink) {}
