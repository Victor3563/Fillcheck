package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/Victor3563/Fillcheck/internal/exec"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

// ModelSpec names a model for configs and reports, records its own parameters and builds a fresh
// instance per run.
type ModelSpec struct {
	Name   string
	Title  string
	Params map[string]int64
	New    func() (exec.Model, error)
}

type StrategyFactory func() (strategy.Strategy, error)

// RunAll runs every model on the same input with a fresh strategy each (NFR-01). Runs share no
// mutable state, so running them in parallel keeps results deterministic (NFR-02). Results come
// back in the order of specs.
func RunAll(ctx context.Context, in Input, specs []ModelSpec, newStrategy StrategyFactory) ([]Result, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make([]Result, len(specs))
	errs := make([]error, len(specs))
	var wg sync.WaitGroup
	for i, spec := range specs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = runModel(ctx, in, spec, newStrategy)
			if errs[i] != nil {
				cancel()
			}
		}()
	}
	wg.Wait()
	if err := firstCause(errs); err != nil {
		return nil, err
	}
	return results, nil
}

func firstCause(errs []error) error {
	var cancelled error
	for _, err := range errs {
		switch {
		case err == nil:
		case errors.Is(err, context.Canceled):
			cancelled = err
		default:
			return err
		}
	}
	return cancelled
}

func runModel(ctx context.Context, in Input, spec ModelSpec, newStrategy StrategyFactory) (Result, error) {
	algo, err := newStrategy()
	if err != nil {
		return Result{}, fmt.Errorf("model %s: %w", spec.Name, err)
	}
	model, err := spec.New()
	if err != nil {
		return Result{}, fmt.Errorf("model %s: %w", spec.Name, err)
	}
	result, err := Run(ctx, in, model, algo)
	if err != nil {
		return Result{}, fmt.Errorf("model %s: %w", spec.Name, err)
	}
	result.Model, result.Title = spec.Name, spec.Title
	return result, nil
}
