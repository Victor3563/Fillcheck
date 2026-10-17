package engine

import (
	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/exec/eventprice"
	"github.com/Victor3563/Fillcheck/internal/exec/l3queue"
	"github.com/Victor3563/Fillcheck/internal/exec/levelvolume"
	"github.com/Victor3563/Fillcheck/internal/exec/slippage"
	"github.com/Victor3563/Fillcheck/internal/exec/tradequeue"
)

// Baseline is the reference model every other model is compared with (FR-05).
const Baseline = l3queue.Name

// ModelParams are the models' own parameters; everything else is shared (NFR-01).
type ModelParams struct {
	SlippageTicks int64
}

// StandardModels returns the five models of ADR-0006 from the most naive to the reference.
func StandardModels(p ModelParams) []ModelSpec {
	return []ModelSpec{
		{Name: eventprice.Name, Title: "По цене события", New: infallible(eventprice.New)},
		{
			Name:   slippage.Name,
			Title:  "С проскальзыванием",
			Params: map[string]int64{"slippage_ticks": p.SlippageTicks},
			New:    func() (exec.Model, error) { return slippage.New(p.SlippageTicks) },
		},
		{Name: levelvolume.Name, Title: "По объёму на уровне", New: infallible(func() exec.Model { return levelvolume.New() })},
		{Name: tradequeue.Name, Title: "Очередь по ленте сделок", New: infallible(func() exec.Model { return tradequeue.New() })},
		{Name: l3queue.Name, Title: "Очередь по событиям заявок L3", New: infallible(func() exec.Model { return l3queue.New() })},
	}
}

func infallible(newModel func() exec.Model) func() (exec.Model, error) {
	return func() (exec.Model, error) { return newModel(), nil }
}
