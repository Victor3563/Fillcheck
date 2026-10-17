package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

var ErrConfig = errors.New("test configuration")

const DefaultSlippageTicks = 1

// Test is a complete, validated description of one test. Data paths are absolute after Load.
// It serializes to the manifest unchanged, so a saved test can be run again from it.
type Test struct {
	Instrument string   `yaml:"instrument" json:"instrument"`
	Data       Data     `yaml:"data"       json:"data"`
	Period     Period   `yaml:"period"     json:"period"`
	Strategy   Strategy `yaml:"strategy"   json:"strategy"`
	Costs      Costs    `yaml:"costs"      json:"costs"`
	Models     Models   `yaml:"models"     json:"models"`
}

type Data struct {
	Message   string `yaml:"message"   json:"message"`
	Orderbook string `yaml:"orderbook" json:"orderbook"`
}

// Period bounds trading by clock time of the day, "HH:MM:SS" with optional fractional seconds.
// An empty bound means the start or the end of the data.
type Period struct {
	Start string `yaml:"start" json:"start"`
	End   string `yaml:"end"   json:"end"`
}

type Strategy struct {
	Name   string            `yaml:"name"   json:"name"`
	Params map[string]string `yaml:"params" json:"params,omitempty"`
}

// Costs apply equally to every model. FeePerShare is in dollars, e.g. "0.0030".
type Costs struct {
	FeePerShare string `yaml:"fee_per_share" json:"fee_per_share"`
}

type Models struct {
	SlippageTicks int64 `yaml:"slippage_ticks" json:"slippage_ticks"`
}

// Load reads a YAML configuration and resolves data paths relative to the file's directory.
func Load(path string) (Test, error) {
	f, err := os.Open(path) //nolint:gosec // the configuration path is the user's own argument
	if err != nil {
		return Test{}, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()
	t, err := Parse(f, filepath.Dir(path))
	if err != nil {
		return Test{}, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

func Parse(r io.Reader, baseDir string) (Test, error) {
	t := Test{Costs: Costs{FeePerShare: "0"}, Models: Models{SlippageTicks: DefaultSlippageTicks}}
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return Test{}, fmt.Errorf("%w: %w", ErrConfig, err)
	}
	t.Data.Message = absolute(baseDir, t.Data.Message)
	t.Data.Orderbook = absolute(baseDir, t.Data.Orderbook)
	if err := t.Validate(); err != nil {
		return Test{}, err
	}
	return t, nil
}

func absolute(baseDir, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	abs, err := filepath.Abs(filepath.Join(baseDir, path))
	if err != nil {
		return filepath.Join(baseDir, path)
	}
	return abs
}

func (t Test) Validate() error {
	switch {
	case t.Instrument == "":
		return fmt.Errorf("%w: instrument is required", ErrConfig)
	case t.Data.Message == "" || t.Data.Orderbook == "":
		return fmt.Errorf("%w: data.message and data.orderbook are required", ErrConfig)
	case t.Strategy.Name == "":
		return fmt.Errorf("%w: strategy.name is required", ErrConfig)
	case t.Models.SlippageTicks < 0:
		return fmt.Errorf("%w: models.slippage_ticks must not be negative", ErrConfig)
	}
	if _, err := ParseDollars(t.Costs.FeePerShare); err != nil {
		return fmt.Errorf("%w: costs.fee_per_share: %w", ErrConfig, err)
	}
	return t.Period.validate()
}

func (p Period) validate() error {
	start, errStart := parseOptionalClock(p.Start)
	end, errEnd := parseOptionalClock(p.End)
	if err := errors.Join(errStart, errEnd); err != nil {
		return fmt.Errorf("%w: period: %w", ErrConfig, err)
	}
	if p.Start != "" && p.End != "" && start >= end {
		return fmt.Errorf("%w: period starts at %s, not before its end %s", ErrConfig, p.Start, p.End)
	}
	return nil
}
