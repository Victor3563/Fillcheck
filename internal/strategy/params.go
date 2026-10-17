package strategy

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

var ErrParams = errors.New("strategy parameters")

// Params are the strategy settings from the test configuration. Every parameter must be read
// by the factory: an unread one is reported as unknown, which catches typos in the config.
type Params struct {
	values map[string]string
	read   map[string]bool
}

func NewParams(values map[string]string) *Params {
	return &Params{values: maps.Clone(values), read: make(map[string]bool)}
}

func (p *Params) Int(name string, fallback int64) (int64, error) {
	p.read[name] = true
	raw, ok := p.values[name]
	if !ok {
		return fallback, nil
	}
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s = %q is not an integer", ErrParams, name, raw)
	}
	return v, nil
}

func (p *Params) PositiveInt(name string, fallback int64) (int64, error) {
	v, err := p.Int(name, fallback)
	if err != nil {
		return 0, err
	}
	if v <= 0 {
		return 0, fmt.Errorf("%w: %s = %d must be positive", ErrParams, name, v)
	}
	return v, nil
}

func (p *Params) Unknown() error {
	var unknown []string
	for _, name := range slices.Sorted(maps.Keys(p.values)) {
		if !p.read[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("%w: unknown %s", ErrParams, strings.Join(unknown, ", "))
	}
	return nil
}
