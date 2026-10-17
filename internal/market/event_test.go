package market_test

import (
	"errors"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/market"
)

func TestEvent_Validate(t *testing.T) {
	valid := market.Event{Type: market.Submission, OrderID: 1, Size: 100, Price: 1_000_000, Side: market.Buy}
	tests := []struct {
		name    string
		mutate  func(*market.Event)
		wantErr error
	}{
		{name: "valid submission", mutate: func(*market.Event) {}},
		{name: "halt without order fields", mutate: func(e *market.Event) { *e = market.Event{Type: market.Halt, Price: -1} }},
		{name: "zero size", mutate: func(e *market.Event) { e.Size = 0 }, wantErr: market.ErrInvalidEvent},
		{name: "negative price", mutate: func(e *market.Event) { e.Price = -1 }, wantErr: market.ErrInvalidEvent},
		{name: "missing side", mutate: func(e *market.Event) { e.Side = market.SideUnknown }, wantErr: market.ErrInvalidEvent},
		{name: "unknown type", mutate: func(e *market.Event) { e.Type = market.EventUnknown }, wantErr: market.ErrInvalidEvent},
		{name: "negative time", mutate: func(e *market.Event) { e.Time = -1 }, wantErr: market.ErrInvalidEvent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ev := valid
			tt.mutate(&ev)

			// Act
			err := ev.Validate()

			// Assert
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestEvent_IsTrade(t *testing.T) {
	tests := []struct {
		typ  market.EventType
		want bool
	}{
		{typ: market.Submission, want: false},
		{typ: market.Cancellation, want: false},
		{typ: market.Deletion, want: false},
		{typ: market.Execution, want: true},
		{typ: market.HiddenExecution, want: true},
		{typ: market.Cross, want: false},
		{typ: market.Halt, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.typ.String(), func(t *testing.T) {
			// Arrange
			ev := market.Event{Type: tt.typ}

			// Act
			got := ev.IsTrade()

			// Assert
			if got != tt.want {
				t.Errorf("IsTrade() = %t, want %t", got, tt.want)
			}
		})
	}
}
