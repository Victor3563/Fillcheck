package runstore_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/config"
	"github.com/Victor3563/Fillcheck/internal/runstore"
)

func sampleManifest() runstore.Manifest {
	return runstore.Manifest{
		CreatedAt:     "2026-10-17T12:00:00Z",
		EngineVersion: "v0.1.0",
		Test: config.Test{
			Instrument: "AAPL",
			Data:       config.Data{Message: "/d/m.csv", Orderbook: "/d/o.csv"},
			Strategy:   config.Strategy{Name: "maker", Params: map[string]string{"size": "100"}},
			Costs:      config.Costs{FeePerShare: "0"},
			Models:     config.Models{SlippageTicks: 1},
		},
		DataFiles: []runstore.DataFile{{Role: "message", Path: "/d/m.csv", SHA256: "ab", Bytes: 2}},
		Window:    runstore.Window{Start: "09:30:00", End: "10:00:00"},
		Models:    []runstore.ModelRecord{{Name: "slippage", Params: map[string]int64{"slippage_ticks": 1}}, {Name: "l3queue"}},
		Baseline:  "l3queue",
	}
}

func TestComputeID_IgnoresCreationTime(t *testing.T) {
	// Arrange
	a, b := sampleManifest(), sampleManifest()
	b.CreatedAt = "2030-01-01T00:00:00Z"

	// Act
	idA, errA := runstore.ComputeID(a)
	idB, errB := runstore.ComputeID(b)

	// Assert
	if errA != nil || errB != nil {
		t.Fatalf("ComputeID() errors = %v, %v", errA, errB)
	}
	if idA != idB || len(idA) != 12 {
		t.Errorf("ids = %q, %q; want equal 12-character ids", idA, idB)
	}
}

func TestComputeID_ChangesWithConditions(t *testing.T) {
	// Arrange
	a, b := sampleManifest(), sampleManifest()
	b.Test.Strategy.Params = map[string]string{"size": "200"}

	// Act
	idA, _ := runstore.ComputeID(a)
	idB, _ := runstore.ComputeID(b)

	// Assert
	if idA == idB {
		t.Errorf("ids are equal (%s) for different strategy parameters", idA)
	}
}

func TestSaveLoad_RoundTrip_TC06(t *testing.T) {
	// Arrange
	m := sampleManifest()
	m.RunID = "0123456789ab"
	results := []byte("{\"x\": 1}\n")
	root := t.TempDir()

	// Act
	dir, err := runstore.Save(root, m, results, []byte("# report\n"))

	// Assert
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	saved, err := runstore.Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if diff := cmp.Diff(m, saved.Manifest); diff != "" {
		t.Errorf("manifest mismatch (-saved +loaded):\n%s", diff)
	}
	if !bytes.Equal(saved.Results, results) || dir != filepath.Join(root, m.RunID) {
		t.Errorf("results = %q in %s", saved.Results, dir)
	}
	if _, err := os.Stat(filepath.Join(dir, runstore.ReportFile)); err != nil {
		t.Errorf("report missing: %v", err)
	}
}

func TestSave_WithoutRunID_ReturnsError(t *testing.T) {
	// Arrange
	m := sampleManifest()

	// Act
	_, err := runstore.Save(t.TempDir(), m, nil, nil)

	// Assert
	if !errors.Is(err, runstore.ErrManifest) {
		t.Errorf("Save() error = %v, want ErrManifest", err)
	}
}

func TestHashFile(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "data.csv")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Act
	got, err := runstore.HashFile("message", path)

	// Assert
	if err != nil {
		t.Fatalf("HashFile() error = %v", err)
	}
	want := runstore.DataFile{
		Role: "message", Path: path, Bytes: 3,
		SHA256: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("DataFile mismatch (-want +got):\n%s", diff)
	}
}
