package synth

import (
	"math/rand/v2"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	lot             market.Qty     = 100
	hiddenIDBase    market.OrderID = 1 << 40
	minLevelsOnSide                = 3
	percent                        = 100
	submitShare                    = 45
	cancelShare                    = 80
	marketShare                    = 97
	streamSalt                     = 0x9e3779b97f4a7c15
)

type resting struct {
	id    market.OrderID
	side  market.Side
	price market.Price
	qty   market.Qty
}

type generator struct {
	opts      Options
	rng       *rand.Rand
	book      *book.Book
	live      []resting
	lastID    market.OrderID
	hiddenID  market.OrderID
	now       market.Timestamp
	events    []market.Event
	snapshots []market.Depth
}

// Generate builds a trading day. Orders resting before the first event never appear in the
// message file, exactly like orders placed before a real LOBSTER window.
func Generate(opts Options) (lobster.Dataset, lobster.FileName, error) {
	if err := opts.Validate(); err != nil {
		return lobster.Dataset{}, lobster.FileName{}, err
	}
	g := &generator{
		opts:     opts,
		rng:      rand.New(rand.NewPCG(opts.Seed, opts.Seed^streamSalt)),
		book:     book.New(),
		hiddenID: hiddenIDBase,
		now:      opts.Start,
	}
	if err := g.seedBook(); err != nil {
		return lobster.Dataset{}, lobster.FileName{}, err
	}
	if err := g.simulate(); err != nil {
		return lobster.Dataset{}, lobster.FileName{}, err
	}
	name := lobster.FileName{
		Ticker: opts.Ticker, Date: opts.Date, Start: opts.Start, End: opts.Start + opts.Duration,
		Kind: lobster.KindMessage, Levels: opts.Levels,
	}
	return lobster.Dataset{Events: g.events, Snapshots: g.snapshots, Levels: opts.Levels}, name, nil
}

func (g *generator) seedBook() error {
	for k := range g.opts.Levels {
		offset := market.Price(k) * market.Tick
		for range 1 + g.rng.IntN(4) {
			if err := g.rest(market.Buy, defaultStartBid-offset, g.size()); err != nil {
				return err
			}
			if err := g.rest(market.Sell, defaultStartBid+market.Tick+offset, g.size()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (g *generator) rest(side market.Side, price market.Price, qty market.Qty) error {
	g.lastID++
	o := resting{id: g.lastID, side: side, price: price, qty: qty}
	g.live = append(g.live, o)
	return g.book.Apply(market.Event{Type: market.Submission, OrderID: o.id, Size: qty, Price: price, Side: side})
}

func (g *generator) simulate() error {
	end := g.opts.Start + g.opts.Duration
	for {
		g.now += 1 + market.Timestamp(g.rng.Int64N(int64(2*g.opts.MeanGap)))
		if g.now >= end {
			return nil
		}
		if err := g.act(); err != nil {
			return err
		}
	}
}

func (g *generator) act() error {
	if side, thin := g.thinSide(); thin {
		return g.submit(side)
	}
	switch roll := g.rng.IntN(percent); {
	case roll < submitShare:
		return g.submit(g.randomSide())
	case roll < cancelShare:
		return g.cancel()
	case roll < marketShare:
		return g.marketOrder(g.randomSide())
	default:
		return g.hidden(g.randomSide())
	}
}

func (g *generator) thinSide() (market.Side, bool) {
	for _, side := range []market.Side{market.Buy, market.Sell} {
		if len(g.book.Levels(side, minLevelsOnSide)) < minLevelsOnSide {
			return side, true
		}
	}
	return market.SideUnknown, false
}

func (g *generator) randomSide() market.Side {
	if g.rng.IntN(2) == 0 {
		return market.Buy
	}
	return market.Sell
}

func (g *generator) size() market.Qty {
	if g.rng.IntN(5) == 0 {
		return market.Qty(1 + g.rng.IntN(int(lot)-1))
	}
	return lot * market.Qty(1+g.rng.IntN(5))
}

func (g *generator) record(ev market.Event) error {
	ev.Seq = len(g.events)
	ev.Time = g.now
	if err := g.book.Apply(ev); err != nil {
		return err
	}
	g.events = append(g.events, ev)
	g.snapshots = append(g.snapshots, g.book.Depth(g.opts.Levels))
	return nil
}
