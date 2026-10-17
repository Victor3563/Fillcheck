package report

import (
	"errors"
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/portfolio"
)

var ErrNoBaseline = errors.New("baseline model has no result")

// Run is the outcome of one model.
type Run struct {
	Model   string
	Title   string
	Metrics portfolio.Metrics
	Orders  int
}

// MoneyUnit names the unit of every money amount in the JSON form.
const MoneyUnit = "0.0001 USD"

type Report struct {
	MoneyUnit       string `json:"money_unit"`
	Baseline        string `json:"baseline"`
	Models          []Row  `json:"models"`
	DataCorrections int    `json:"data_corrections"`
}

type Row struct {
	Model      string            `json:"model"`
	Title      string            `json:"title"`
	IsBaseline bool              `json:"is_baseline"`
	Metrics    portfolio.Metrics `json:"metrics"`
	Orders     int               `json:"orders"`
	Deviation  *Deviation        `json:"deviation_from_baseline,omitempty"`
}

// Deviation is the model's metric minus the baseline's (ADR-0007).
type Deviation struct {
	PnL         Delta `json:"pnl"`
	Trades      Delta `json:"trades"`
	MaxDrawdown Delta `json:"max_drawdown"`
}

// Delta holds Abs = model − baseline and Rel = Abs / |baseline|. Rel is nil when the baseline is zero.
type Delta struct {
	Abs int64    `json:"abs"`
	Rel *float64 `json:"rel"`
}

// Build compares runs with the baseline model, keeping the order of runs.
func Build(runs []Run, baseline string, dataCorrections int) (Report, error) {
	base, ok := find(runs, baseline)
	if !ok {
		return Report{}, fmt.Errorf("%w: %s", ErrNoBaseline, baseline)
	}
	rows := make([]Row, len(runs))
	for i, r := range runs {
		rows[i] = Row{Model: r.Model, Title: r.Title, Metrics: r.Metrics, Orders: r.Orders, IsBaseline: r.Model == baseline}
		if !rows[i].IsBaseline {
			rows[i].Deviation = deviation(r.Metrics, base.Metrics)
		}
	}
	return Report{MoneyUnit: MoneyUnit, Baseline: baseline, Models: rows, DataCorrections: dataCorrections}, nil
}

func find(runs []Run, model string) (Run, bool) {
	for _, r := range runs {
		if r.Model == model {
			return r, true
		}
	}
	return Run{}, false
}

func deviation(m, base portfolio.Metrics) *Deviation {
	return &Deviation{
		PnL:         delta(int64(m.PnL), int64(base.PnL)),
		Trades:      delta(int64(m.Trades), int64(base.Trades)),
		MaxDrawdown: delta(int64(m.MaxDrawdown), int64(base.MaxDrawdown)),
	}
}

func delta(value, base int64) Delta {
	d := Delta{Abs: value - base}
	if base != 0 {
		rel := float64(d.Abs) / float64(max(base, -base))
		d.Rel = &rel
	}
	return d
}
