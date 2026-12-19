package app

import (
	"errors"
	"fmt"
	"maps"
	"sort"

	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	traceRadius      = 64
	traceImpact      = "impact"
	traceExportLimit = 10000
)

var ErrTraceQuery = errors.New("invalid event query")

// TraceQuery addresses a zero-based event in the trading window. Time, in
// nanoseconds since midnight, overrides Index and selects the last event at or
// before it, clamped to the window. Direction ±1 excludes this starting event.
// Use -1 to search forward from the beginning or Len() to search backward from
// the end. Kind and Order filter directional searches, never direct lookup.
type TraceQuery struct {
	Index     int               `json:"index"`
	Time      *market.Timestamp `json:"time,omitempty"`
	Direction int               `json:"direction"`
	Kind      string            `json:"kind"`
	Order     market.OrderID    `json:"order"`
}

func (q TraceQuery) Validate() error {
	if q.Direction < -1 || q.Direction > 1 || q.Order < 0 {
		return ErrTraceQuery
	}
	if q.Index < 0 && (q.Index != -1 || q.Direction != 1) {
		return ErrTraceQuery
	}
	if q.Time != nil && (*q.Time < 0 || *q.Time > 86_400_000_000_000) {
		return ErrTraceQuery
	}
	return validateTraceKind(q.Kind)
}

func validateTraceKind(kind string) error {
	switch kind {
	case "", traceImpact, "activate", "advance", "fill", "cancel", "expire", "adjust":
		return nil
	default:
		return fmt.Errorf("%w: unsupported kind %q", ErrTraceQuery, kind)
	}
}

// TracePage contains unfiltered neighboring events. On a missed search Found
// is false and Index stays at the starting event, clamped to the window.
// Counts lists distinct events per kind over the entire run.
type TracePage struct {
	Start  int                `json:"start"`
	Total  int                `json:"total"`
	Index  int                `json:"index"`
	Found  bool               `json:"found"`
	Steps  []engine.EventStep `json:"steps"`
	Counts map[string]int     `json:"counts"`
}

// EventTrace is immutable once published. Pages can be read concurrently.
type EventTrace struct {
	times  []market.Timestamp
	marks  []traceMark
	blocks [][]byte
	counts map[string]int
}

type traceMark struct {
	index int
	order market.OrderID
	kind  string
}

func (t *EventTrace) Len() int { return len(t.times) }

func (t *EventTrace) Page(q TraceQuery) (TracePage, error) {
	if err := q.Validate(); err != nil {
		return TracePage{}, err
	}
	if t.Len() == 0 || q.Index > t.Len() || q.Index == t.Len() && q.Direction != -1 {
		return TracePage{}, ErrTraceQuery
	}
	target, found := t.seek(q)
	start, end := max(0, target-traceRadius), min(t.Len(), target+traceRadius+1)
	steps, err := t.readRange(start, end)
	if err != nil {
		return TracePage{}, err
	}
	return TracePage{Start: start, Total: t.Len(), Index: target, Found: found, Steps: steps, Counts: maps.Clone(t.counts)}, nil
}

func (t *EventTrace) seek(q TraceQuery) (int, bool) {
	i := q.Index
	if q.Time != nil {
		i = max(0, sort.Search(t.Len(), func(j int) bool { return t.times[j] > *q.Time })-1)
	}
	if q.Direction == 0 {
		return i, true
	}
	if q.Kind == "" && q.Order == 0 {
		next := i + q.Direction
		return min(t.Len()-1, max(0, next)), next >= 0 && next < t.Len()
	}
	if hit, ok := t.findChange(i, q); ok {
		return hit, true
	}
	return min(t.Len()-1, max(0, i)), false
}

func (t *EventTrace) findChange(anchor int, q TraceQuery) (int, bool) {
	threshold := anchor
	if q.Direction > 0 {
		threshold++
	}
	k := sort.Search(len(t.marks), func(j int) bool { return t.marks[j].index >= threshold })
	if q.Direction < 0 {
		k--
	}
	for ; k >= 0 && k < len(t.marks); k += q.Direction {
		mark := t.marks[k]
		if mark.matches(q) {
			return mark.index, true
		}
	}
	return 0, false
}

func (m traceMark) matches(q TraceQuery) bool {
	if q.Order != 0 && m.order != q.Order {
		return false
	}
	return q.Kind == "" || q.Kind == m.kind || q.Kind == traceImpact && hasImpact(m.kind)
}

func hasImpact(kind string) bool {
	return kind == "advance" || kind == "fill" || kind == "cancel" || kind == "expire"
}

// All is for short standalone reports only. Longer tests must be read with Page.
func (t *EventTrace) All() ([]engine.EventStep, error) {
	if t.Len() > traceExportLimit {
		return nil, fmt.Errorf("selected test has %d events, standalone export supports at most %d events", t.Len(), traceExportLimit)
	}
	return t.readRange(0, t.Len())
}
