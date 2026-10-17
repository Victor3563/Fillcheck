package strategy_test

import (
	"errors"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/strategy"
)

func TestParams_Int(t *testing.T) {
	tests := []struct {
		name    string
		values  map[string]string
		want    int64
		wantErr error
	}{
		{name: "fallback", values: nil, want: 7},
		{name: "given", values: map[string]string{"size": " 100 "}, want: 100},
		{name: "not a number", values: map[string]string{"size": "lots"}, wantErr: strategy.ErrParams},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := strategy.NewParams(tt.values)

			// Act
			got, err := p.Int("size", 7)

			// Assert
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Int() error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("Int() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestParams_PositiveInt_RejectsZero(t *testing.T) {
	// Arrange
	p := strategy.NewParams(map[string]string{"size": "0"})

	// Act
	_, err := p.PositiveInt("size", 1)

	// Assert
	if !errors.Is(err, strategy.ErrParams) {
		t.Errorf("PositiveInt() error = %v, want ErrParams", err)
	}
}

func TestParams_Unknown_ListsUnreadNamesSorted(t *testing.T) {
	// Arrange
	p := strategy.NewParams(map[string]string{"size": "1", "zeta": "2", "alpha": "3"})
	if _, err := p.Int("size", 0); err != nil {
		t.Fatalf("Int() error = %v", err)
	}

	// Act
	err := p.Unknown()

	// Assert
	if err == nil || err.Error() != "strategy parameters: unknown alpha, zeta" {
		t.Errorf("Unknown() = %v, want unknown alpha, zeta", err)
	}
}
