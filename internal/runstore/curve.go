package runstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	CurveFile = "curve.json"
	BookFile  = "book.json"
)

// LoadCurve preserves the saved bytes for replay. Older runs return an error matching os.ErrNotExist.
func LoadCurve(dir string) ([]byte, error) {
	return loadSeries(dir, CurveFile)
}

// LoadBook preserves the L3 snapshots for byte-exact replay. Older runs may lack this file.
func LoadBook(dir string) ([]byte, error) {
	return loadSeries(dir, BookFile)
}

func loadSeries(dir, name string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // fixed file name in the same run directory as Load
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("invalid JSON in %s", name)
	}
	return raw, nil
}

// SaveCurve publishes the complete series without rewriting the report or manifest.
func SaveCurve(dir string, data []byte) error {
	return saveSeries(dir, CurveFile, data)
}

// SaveBook publishes the full snapshot series without rewriting the report or manifest.
func SaveBook(dir string, data []byte) error {
	return saveSeries(dir, BookFile, data)
}

func saveSeries(dir, name string, data []byte) error {
	if !json.Valid(data) {
		return fmt.Errorf("invalid JSON for %s", name)
	}
	tmp, err := os.CreateTemp(dir, "."+name+"-*")
	if err != nil {
		return fmt.Errorf("create temporary %s: %w", name, err)
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("publish %s: %w", name, err)
	}
	return nil
}
