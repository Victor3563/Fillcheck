package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/portfolio"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

const cancellationCheckInterval = 1 << 14

// ErrStrategyPanic reports a panic in user code; the test fails instead of the whole program.
var ErrStrategyPanic = errors.New("strategy panicked")

// Result is the outcome of one run. Corrections counts book levels reconciled with snapshots.
type Result struct {
	Model       string
	Title       string
	Metrics     portfolio.Metrics
	Orders      int
	Corrections int
}

type marketView struct {
	book.View
	now       market.Timestamp
	portfolio *portfolio.Portfolio
	model     exec.Model
}

func (v *marketView) Time() market.Timestamp     { return v.now }
func (v *marketView) Position() market.Qty       { return v.portfolio.Position() }
func (v *marketView) OpenOrders() []market.Order { return v.model.OpenOrders() }

type runner struct {
	in          Input
	book        *book.Book
	model       exec.Model
	strategy    strategy.Strategy
	portfolio   *portfolio.Portfolio
	view        *marketView
	sink        sink
	corrections int
}

// Run replays the input once with the given model and strategy.
func Run(ctx context.Context, in Input, model exec.Model, algo strategy.Strategy) (Result, error) {
	if err := in.Validate(); err != nil {
		return Result{}, err
	}
	b := book.FromDepth(in.Initial)
	p := portfolio.New(in.Settings.FeePerShare)
	r := &runner{
		in: in, book: b, model: model, strategy: algo, portfolio: p,
		view: &marketView{View: b, portfolio: p, model: model},
	}
	if err := r.replay(ctx); err != nil {
		return Result{}, err
	}
	metrics, err := p.Metrics()
	if err != nil {
		return Result{}, err
	}
	return Result{Metrics: metrics, Orders: r.sink.placed, Corrections: r.corrections}, nil
}

func (r *runner) replay(ctx context.Context) error {
	for i, ev := range r.in.Events {
		if ev.Time > r.in.Window.End {
			return nil
		}
		if i%cancellationCheckInterval == 0 && ctx.Err() != nil {
			return fmt.Errorf("run stopped at event %d: %w", ev.Seq, ctx.Err())
		}
		if err := r.step(i, ev); err != nil {
			return fmt.Errorf("event %d: %w", ev.Seq, err)
		}
	}
	return nil
}

func (r *runner) step(i int, ev market.Event) error {
	isTrading := ev.Time >= r.in.Window.Start
	if isTrading {
		if err := r.activatePending(); err != nil {
			return err
		}
	}
	if err := r.applyToBook(i, ev); err != nil {
		return err
	}
	if !isTrading {
		return nil
	}
	return r.trade(ev)
}

func (r *runner) activatePending() error {
	for _, c := range r.sink.drain() {
		if c.cancel != 0 {
			if err := r.model.Cancel(c.cancel); err != nil && !errors.Is(err, exec.ErrUnknownOrder) {
				return fmt.Errorf("cancel order %d: %w", c.cancel, err)
			}
			continue
		}
		if err := r.model.Activate(c.order, r.book); err != nil {
			return fmt.Errorf("activate order %d: %w", c.order.ID, err)
		}
	}
	return nil
}

func (r *runner) applyToBook(i int, ev market.Event) error {
	if err := r.book.Apply(ev); err != nil {
		return err
	}
	if len(r.in.Snapshots) > 0 {
		r.corrections += r.book.Reconcile(r.in.Snapshots[i], r.in.Levels)
	}
	return nil
}

func (r *runner) trade(ev market.Event) error {
	fills := r.model.OnEvent(ev, r.book)
	for _, f := range fills {
		if err := r.portfolio.Apply(f); err != nil {
			return err
		}
	}
	if err := r.revalue(); err != nil {
		return err
	}
	r.view.now = ev.Time
	return r.callStrategy(ev, fills)
}

func (r *runner) revalue() error {
	if mid, ok := book.Mid(r.book); ok {
		return r.portfolio.Mark(mid)
	}
	return r.portfolio.Revalue()
}

func (r *runner) callStrategy(ev market.Event, fills []market.Fill) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w at event %d: %v", ErrStrategyPanic, ev.Seq, p)
		}
	}()
	for _, f := range fills {
		r.strategy.OnFill(f, &r.sink)
	}
	r.strategy.OnEvent(r.view, ev, &r.sink)
	return nil
}
