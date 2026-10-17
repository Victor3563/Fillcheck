package strategy

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

var ErrUnknownStrategy = errors.New("unknown strategy")

type Registry struct {
	factories map[string]Factory
}

func NewRegistry() *Registry {
	return &Registry{factories: make(map[string]Factory)}
}

func (r *Registry) Register(name string, f Factory) error {
	if name == "" || f == nil {
		return fmt.Errorf("register strategy %q: empty name or factory", name)
	}
	if _, exists := r.factories[name]; exists {
		return fmt.Errorf("register strategy %q: already registered", name)
	}
	r.factories[name] = f
	return nil
}

// New builds a fresh strategy and fails on parameters the strategy did not read.
func (r *Registry) New(name string, values map[string]string) (Strategy, error) {
	f, ok := r.factories[name]
	if !ok {
		return nil, fmt.Errorf("%w %q, available: %v", ErrUnknownStrategy, name, r.Names())
	}
	params := NewParams(values)
	s, err := f(params)
	if err != nil {
		return nil, fmt.Errorf("strategy %s: %w", name, err)
	}
	if err := params.Unknown(); err != nil {
		return nil, fmt.Errorf("strategy %s: %w", name, err)
	}
	return s, nil
}

func (r *Registry) Names() []string {
	return slices.Sorted(maps.Keys(r.factories))
}
