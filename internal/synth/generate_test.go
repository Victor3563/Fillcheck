package synth_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/book"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/synth"
)

func shortDay() synth.Options {
	opts := synth.DefaultOptions()
	opts.Duration = 2 * 60 * 1_000_000_000
	return opts
}

func generate(t *testing.T, opts synth.Options) lobster.Dataset {
	t.Helper()
	ds, _, err := synth.Generate(opts)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	return ds
}

func TestGenerate_SameSeedSameDay(t *testing.T) {
	// Arrange
	opts := shortDay()
	first := generate(t, opts)

	// Act
	second := generate(t, opts)

	// Assert
	if diff := cmp.Diff(first, second); diff != "" {
		t.Errorf("datasets differ for the same seed (-first +second):\n%s", diff)
	}
}

func TestGenerate_DifferentSeedDifferentDay(t *testing.T) {
	// Arrange
	opts := shortDay()
	first := generate(t, opts)
	opts.Seed++

	// Act
	second := generate(t, opts)

	// Assert
	if cmp.Equal(first.Events, second.Events) {
		t.Error("datasets are equal for different seeds")
	}
}

func TestGenerate_SnapshotsMatchBookRebuiltFromMessages(t *testing.T) {
	// Arrange
	ds := generate(t, shortDay())
	b := book.FromDepth(ds.InitialDepth())

	for i, ev := range ds.Events {
		// Act
		err := b.Apply(ev)

		// Assert
		if err != nil {
			t.Fatalf("Apply(event %d) error = %v", i, err)
		}
		if diff := cmp.Diff(ds.Snapshots[i], b.Depth(ds.Levels)); diff != "" {
			t.Fatalf("book after event %d (%s) differs (-snapshot +rebuilt):\n%s", i, ev.Type, diff)
		}
	}
}

func TestGenerate_CoversEventTypesAndPreWindowOrders(t *testing.T) {
	// Arrange
	opts := shortDay()

	// Act
	ds := generate(t, opts)

	// Assert
	seen := make(map[market.EventType]int)
	submitted := make(map[market.OrderID]bool)
	preWindow := 0
	for _, ev := range ds.Events {
		seen[ev.Type]++
		if ev.Type == market.Submission {
			submitted[ev.OrderID] = true
		}
		if ev.Type != market.Submission && ev.Type != market.HiddenExecution && !submitted[ev.OrderID] {
			preWindow++
		}
	}
	for _, typ := range []market.EventType{market.Submission, market.Cancellation, market.Deletion, market.Execution, market.HiddenExecution} {
		if seen[typ] == 0 {
			t.Errorf("no %s events", typ)
		}
	}
	if preWindow == 0 {
		t.Error("no events for orders placed before the window")
	}
}

func TestGenerate_InvalidOptions(t *testing.T) {
	// Arrange
	opts := synth.DefaultOptions()
	opts.Levels = 1

	// Act
	_, _, err := synth.Generate(opts)

	// Assert
	if !errors.Is(err, synth.ErrOptions) {
		t.Errorf("Generate() error = %v, want ErrOptions", err)
	}
}

func TestGenerate_SavedFilesLoadBack(t *testing.T) {
	// Arrange
	ds, name, err := synth.Generate(shortDay())
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	msg, ob, err := lobster.Save(t.TempDir(), name, ds)
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	// Act
	loaded, err := lobster.Load(msg, ob)

	// Assert
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if diff := cmp.Diff(ds, loaded); diff != "" {
		t.Errorf("loaded dataset differs (-saved +loaded):\n%s", diff)
	}
}
