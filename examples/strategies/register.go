package strategies

import "github.com/Victor3563/Fillcheck/internal/strategy"

// Register adds every example strategy to r under its configuration name.
func Register(r *strategy.Registry) error {
	examples := []struct {
		name    string
		factory strategy.Factory
	}{
		{name: IdleName, factory: NewIdle},
		{name: MakerName, factory: NewMaker},
		{name: TakerName, factory: NewTaker},
	}
	for _, e := range examples {
		if err := r.Register(e.name, e.factory); err != nil {
			return err
		}
	}
	return nil
}
