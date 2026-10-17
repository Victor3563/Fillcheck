package strategy_test

import (
	"errors"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

type idle struct{}

func (idle) OnEvent(strategy.MarketView, market.Event, strategy.OrderSink) {}
func (idle) OnFill(market.Fill, strategy.OrderSink)                        {}

func newIdle(p *strategy.Params) (strategy.Strategy, error) {
	if _, err := p.Int("size", 1); err != nil {
		return nil, err
	}
	return idle{}, nil
}

func TestRegistry_New_BuildsRegisteredStrategy(t *testing.T) {
	// Arrange
	r := strategy.NewRegistry()
	if err := r.Register("idle", newIdle); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	// Act
	s, err := r.New("idle", map[string]string{"size": "5"})

	// Assert
	if err != nil || s == nil {
		t.Errorf("New() = %v, %v; want strategy and nil error", s, err)
	}
}

func TestRegistry_New_UnknownName(t *testing.T) {
	// Arrange
	r := strategy.NewRegistry()

	// Act
	_, err := r.New("absent", nil)

	// Assert
	if !errors.Is(err, strategy.ErrUnknownStrategy) {
		t.Errorf("New() error = %v, want ErrUnknownStrategy", err)
	}
}

func TestRegistry_New_UnreadParameter(t *testing.T) {
	// Arrange
	r := strategy.NewRegistry()
	if err := r.Register("idle", newIdle); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	// Act
	_, err := r.New("idle", map[string]string{"sise": "5"})

	// Assert
	if !errors.Is(err, strategy.ErrParams) {
		t.Errorf("New() error = %v, want ErrParams", err)
	}
}

func TestRegistry_Register_Duplicate(t *testing.T) {
	// Arrange
	r := strategy.NewRegistry()
	if err := r.Register("idle", newIdle); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	// Act
	err := r.Register("idle", newIdle)

	// Assert
	if err == nil {
		t.Error("second Register() error = nil, want error")
	}
}
