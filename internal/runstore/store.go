package runstore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	ManifestFile = "manifest.json"
	ResultsFile  = "results.json"
	ReportFile   = "report.md"
	dirMode      = 0o755
	fileMode     = 0o644
)

// Saved is a test on disk.
type Saved struct {
	Dir      string
	Manifest Manifest
	Results  []byte
}

// Save writes the run directory under root, named by the manifest's RunID. A repeated test with
// the same conditions overwrites the same directory.
func Save(root string, m Manifest, results, reportMarkdown []byte) (string, error) {
	if m.RunID == "" {
		return "", fmt.Errorf("%w: empty run id", ErrManifest)
	}
	dir := filepath.Join(root, m.RunID)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return "", fmt.Errorf("create run directory: %w", err)
	}
	manifest, err := EncodeJSON(m)
	if err != nil {
		return "", err
	}
	files := []struct {
		name string
		data []byte
	}{
		{name: ManifestFile, data: manifest},
		{name: ResultsFile, data: results},
		{name: ReportFile, data: reportMarkdown},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.data, fileMode); err != nil {
			return "", fmt.Errorf("write %s: %w", f.name, err)
		}
	}
	return dir, nil
}

// Load reads a run directory written by Save.
func Load(dir string) (Saved, error) {
	raw, err := os.ReadFile(filepath.Join(dir, ManifestFile)) //nolint:gosec // run directory is the user's argument
	if err != nil {
		return Saved{}, fmt.Errorf("read manifest: %w", err)
	}
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Saved{}, fmt.Errorf("%w: %w", ErrManifest, err)
	}
	results, err := os.ReadFile(filepath.Join(dir, ResultsFile)) //nolint:gosec // run directory is the user's argument
	if err != nil {
		return Saved{}, fmt.Errorf("read results: %w", err)
	}
	return Saved{Dir: dir, Manifest: m, Results: results}, nil
}

// EncodeJSON is the one JSON format of the run directory: indented, keys in struct order,
// map keys sorted, trailing newline. Byte equality of two encodings means equal content.
func EncodeJSON(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode json: %w", err)
	}
	return append(data, '\n'), nil
}
