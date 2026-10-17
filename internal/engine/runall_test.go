package engine_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/examples/strategies"
	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/exec/slippage"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

func makerFactory(t *testing.T) engine.StrategyFactory {
	t.Helper()
	r := strategy.NewRegistry()
	if err := strategies.Register(r); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return func() (strategy.Strategy, error) { return r.New(strategies.MakerName, nil) }
}

func runAll(t *testing.T, in engine.Input, newStrategy engine.StrategyFactory) []engine.Result {
	t.Helper()
	results, err := engine.RunAll(context.Background(), in, engine.StandardModels(engine.ModelParams{SlippageTicks: 1}), newStrategy)
	if err != nil {
		t.Fatalf("RunAll() error = %v", err)
	}
	return results
}

func TestRunAll_FiveLabelledResults_FR03(t *testing.T) {
	// Arrange
	in := syntheticHistory(t)

	// Act
	results := runAll(t, in, makerFactory(t))

	// Assert
	names := make([]string, 0, len(results))
	for _, r := range results {
		names = append(names, r.Model)
	}
	want := []string{"eventprice", "slippage", "levelvolume", "tradequeue", "l3queue"}
	if diff := cmp.Diff(want, names); diff != "" {
		t.Errorf("model names mismatch (-want +got):\n%s", diff)
	}
}

func TestRunAll_SameInputsSameResults_NFR02(t *testing.T) {
	// Arrange
	in := syntheticHistory(t)
	first := runAll(t, in, makerFactory(t))

	// Act
	second := runAll(t, in, makerFactory(t))

	// Assert
	if diff := cmp.Diff(first, second); diff != "" {
		t.Errorf("results differ between identical runs (-first +second):\n%s", diff)
	}
}

func TestRunAll_ModelsChangeTheResultOfAPassiveStrategy(t *testing.T) {
	// Arrange
	in := syntheticHistory(t)

	// Act
	results := runAll(t, in, makerFactory(t))

	// Assert
	naive, reference := results[0].Metrics, results[len(results)-1].Metrics
	if reference.Trades == 0 {
		t.Fatal("the maker never traded under the reference model; the history is too short")
	}
	if naive == reference {
		t.Errorf("naive and reference metrics are identical (%+v); models do not differ", naive)
	}
}

func TestRunAll_FreshStrategyPerModel_NFR01(t *testing.T) {
	// Arrange
	in := syntheticHistory(t)
	var (
		mu      sync.Mutex
		created = make(map[strategy.Strategy]bool)
	)
	base := makerFactory(t)
	factory := func() (strategy.Strategy, error) {
		s, err := base()
		mu.Lock()
		defer mu.Unlock()
		created[s] = true
		return s, err
	}

	// Act
	results := runAll(t, in, factory)

	// Assert
	if len(created) != len(results) {
		t.Errorf("created %d distinct strategies for %d models", len(created), len(results))
	}
}

func TestRunAll_ModelError_FailsTheTest(t *testing.T) {
	// Arrange
	in := tinyHistory()
	specs := engine.StandardModels(engine.ModelParams{SlippageTicks: -1})

	// Act
	_, err := engine.RunAll(context.Background(), in, specs, makerFactory(t))

	// Assert
	if !errors.Is(err, slippage.ErrTicks) {
		t.Errorf("RunAll() error = %v, want ErrTicks", err)
	}
}

func TestRunAll_InvalidInput(t *testing.T) {
	// Arrange
	in := tinyHistory()
	in.Window = engine.Window{Start: 10, End: 5}

	// Act
	_, err := engine.RunAll(context.Background(), in, nil, makerFactory(t))

	// Assert
	if !errors.Is(err, engine.ErrInput) {
		t.Errorf("RunAll() error = %v, want ErrInput", err)
	}
}
