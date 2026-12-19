package runstore_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/runstore"
)

func TestSaveSeries_InvalidJSONKeepsPreviousData(t *testing.T) {
	tests := []struct {
		name string
		save func(string, []byte) error
		load func(string) ([]byte, error)
		data string
	}{
		{
			name: runstore.CurveFile, save: runstore.SaveCurve, load: runstore.LoadCurve,
			data: `{"times":[1],"models":{"l3queue":{"pnl":[0],"drawdown":[0],"peak":1,"trough":1}}}`,
		},
		{
			name: runstore.BookFile, save: runstore.SaveBook, load: runstore.LoadBook,
			data: `[{"time":1,"bids":[],"asks":[],"orders":[]}]`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			data := []byte(tt.data)
			if err := tt.save(dir, data); err != nil {
				t.Fatal(err)
			}

			// Act
			saveErr := tt.save(dir, data[:len(data)-1])

			// Assert
			if saveErr == nil {
				t.Error("accepted truncated JSON")
			}
			got, err := tt.load(dir)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("previous data changed: %q, err = %v", got, err)
			}
		})
	}
}

func TestLoadBook_DistinguishesLegacyRunsFromDamagedSnapshots(t *testing.T) {
	tests := []struct {
		name    string
		missing bool
	}{
		{name: "legacy", missing: true},
		{name: "truncated"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			if !tt.missing {
				if err := os.WriteFile(filepath.Join(dir, "book.json"), []byte(`[{"time":`), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			// Act
			data, err := runstore.LoadBook(dir)

			// Assert
			if err == nil || errors.Is(err, os.ErrNotExist) != tt.missing || data != nil {
				t.Fatalf("LoadBook() = %q, %v, want no data, missing = %t", data, err, tt.missing)
			}
		})
	}
}

func TestSaveBook_FailedPublishLeavesNoPartialFiles(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "book.json"), 0o700); err != nil {
		t.Fatal(err)
	}

	// Act
	saveErr := runstore.SaveBook(dir, []byte(`[{"time":1}]`))

	// Assert
	if saveErr == nil {
		t.Error("overwrote a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() || entries[0].Name() != "book.json" {
		t.Fatalf("run directory after failed save = %v, %v", entries, err)
	}
}
