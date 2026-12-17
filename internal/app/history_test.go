package app_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/examples/strategies"
	"github.com/Victor3563/Fillcheck/internal/app"
	"github.com/Victor3563/Fillcheck/internal/config"
	"github.com/Victor3563/Fillcheck/internal/runstore"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

func sampleRun(t *testing.T) (app.Outcome, app.Options) {
	t.Helper()
	root := t.TempDir()
	path := func(role string) string {
		t.Helper()
		name := "TEST_2012-06-21_34200000_57600000_" + role + "_2.csv"
		data, err := os.ReadFile(filepath.Join("..", "lobster", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(root, name)
		if err := os.WriteFile(src, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return src
	}
	opts := app.Options{
		EngineVersion: "test",
		RunsDir:       filepath.Join(root, "runs"),
		Strategies:    strategy.NewRegistry(),
	}
	if err := strategies.Register(opts.Strategies); err != nil {
		t.Fatal(err)
	}
	test := config.Test{
		Data:       config.Data{Message: path("message"), Orderbook: path("orderbook")},
		Instrument: "TEST",
		Strategy:   config.Strategy{Name: strategies.MakerName},
		Models:     config.Models{SlippageTicks: 1},
		Costs:      config.Costs{FeePerShare: "0"},
	}
	out, err := app.Run(t.Context(), test, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out, opts
}

func TestReplay_UsesMovedArchiveWithoutOriginalCSVs_TC06_TC08(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	moved := filepath.Join(filepath.Dir(opts.RunsDir), "moved")
	if err := os.Rename(opts.RunsDir, moved); err != nil {
		t.Fatal(err)
	}
	for _, file := range out.Manifest.DataFiles {
		if err := os.Remove(file.Path); err != nil {
			t.Fatal(err)
		}
	}

	// Act
	replay, err := app.ReplayRun(t.Context(), filepath.Join(moved, out.Manifest.RunID), opts)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !replay.Identical || !bytes.Equal(replay.Repeated.Markdown, out.Markdown) {
		t.Fatal("the archived run changed the report or results")
	}
	if diff := cmp.Diff(out.Manifest, replay.Repeated.Manifest); diff != "" {
		t.Errorf("replaying from another directory changed the manifest (-want +got):\n%s", diff)
	}
}

func TestRun_ReusesArchivedInputsAcrossStrategies(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	test := out.Manifest.Test
	test.Strategy.Name = strategies.TakerName

	// Act
	second, err := app.Run(t.Context(), test, opts)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if out.Manifest.RunID == second.Manifest.RunID {
		t.Fatal("different strategies have the same ID")
	}
	entries, err := os.ReadDir(filepath.Join(opts.RunsDir, ".data"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("got %d archived files for two runs with identical inputs, want 2", len(entries))
	}
}

func TestReplay_RefusesCorruptArchiveEvenWithValidOriginals(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	file := out.Manifest.DataFiles[0]
	archive := filepath.Join(opts.RunsDir, ".data", file.SHA256+".csv")
	if err := os.WriteFile(archive, bytes.Repeat([]byte{'0'}, int(file.Bytes)), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := app.ReplayRun(t.Context(), out.Dir, opts)

	// Assert
	if !errors.Is(err, app.ErrDataChanged) {
		t.Errorf("ReplayRun() error = %v, want ErrDataChanged", err)
	}
	got, err := runstore.HashFile(file.Role, file.Path)
	if err != nil || got != file {
		t.Fatalf("changing the archived copy affected the source: %v, %v", got, err)
	}
}

func TestReplay_LegacyRunUsesOriginalsWhenArchiveIsAbsent(t *testing.T) {
	// Arrange
	out, opts := sampleRun(t)
	if err := os.Rename(filepath.Join(opts.RunsDir, ".data"), filepath.Join(opts.RunsDir, "backup")); err != nil {
		t.Fatal(err)
	}

	// Act
	replay, err := app.ReplayRun(t.Context(), out.Dir, opts)

	// Assert
	if err != nil || !replay.Identical {
		t.Fatalf("legacy replay identical = %t, error = %v", replay.Identical, err)
	}
	if err := os.Remove(out.Manifest.Test.Data.Orderbook); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ReplayRun(t.Context(), out.Dir, opts); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("replay without an original or archive: got %v, want ErrNotExist", err)
	}
}
