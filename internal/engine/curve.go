package engine

import (
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/portfolio"
)

const maxCurveIntervals = 1800

// Point includes all events at or before Time. Drawdown is the current distance from
// the event-level running peak, including peaks between samples.
type Point struct {
	Time     market.Timestamp
	PnL      market.Money
	Drawdown market.Money
}

type curve struct {
	points     []Point
	next       int
	last       portfolio.Valuation
	highTime   market.Timestamp
	peakTime   market.Timestamp
	troughTime market.Timestamp
}

func newCurve(w Window, eventCount int) curve {
	span := w.End - w.Start
	steps := min(span, market.Timestamp(min(eventCount, maxCurveIntervals)))
	c := curve{
		points:   make([]Point, steps+1),
		highTime: w.Start, peakTime: w.Start, troughTime: w.Start,
	}
	c.points[0].Time = w.Start
	for i := market.Timestamp(1); i <= steps; i++ {
		c.points[i].Time = w.Start + (span/steps)*i + (span%steps)*i/steps
	}
	return c
}

func (c *curve) observe(at market.Timestamp, value portfolio.Valuation) {
	for c.next < len(c.points) && c.points[c.next].Time < at {
		c.sample()
	}
	if value.Peak > c.last.Peak {
		c.highTime = at
	}
	if value.MaxDrawdown > c.last.MaxDrawdown {
		c.peakTime, c.troughTime = c.highTime, at
	}
	c.last = value
}

func (c *curve) sample() {
	c.points[c.next].PnL = c.last.PnL
	c.points[c.next].Drawdown = c.last.Peak - c.last.PnL
	c.next++
}

func (c *curve) finish() []Point {
	for c.next < len(c.points) {
		c.sample()
	}
	return c.points
}
