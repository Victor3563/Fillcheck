package runstore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Victor3563/Fillcheck/internal/config"
)

const runIDLength = 12

var ErrManifest = errors.New("run manifest")

// Manifest records everything needed to run a test again and to tell which test a result belongs to.
type Manifest struct {
	RunID         string        `json:"run_id"`
	CreatedAt     string        `json:"created_at"`
	EngineVersion string        `json:"engine_version"`
	Test          config.Test   `json:"test"`
	DataFiles     []DataFile    `json:"data_files"`
	Window        Window        `json:"window"`
	Models        []ModelRecord `json:"models"`
	Baseline      string        `json:"baseline"`
}

type DataFile struct {
	Role   string `json:"role"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// Window is the resolved trading period, which may come from the data when the config leaves it open.
type Window struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type ModelRecord struct {
	Name   string           `json:"name"`
	Params map[string]int64 `json:"params,omitempty"`
}

// ComputeID hashes the manifest without RunID and CreatedAt: the same conditions give the same ID.
func ComputeID(m Manifest) (string, error) {
	m.RunID, m.CreatedAt = "", ""
	canonical, err := json.Marshal(m)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrManifest, err)
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])[:runIDLength], nil
}

func HashFile(role, path string) (DataFile, error) {
	f, err := os.Open(path) //nolint:gosec // data paths come from the user's test configuration
	if err != nil {
		return DataFile{}, fmt.Errorf("hash %s: %w", role, err)
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return DataFile{}, fmt.Errorf("hash %s: %w", role, err)
	}
	return DataFile{Role: role, Path: path, SHA256: hex.EncodeToString(h.Sum(nil)), Bytes: n}, nil
}
