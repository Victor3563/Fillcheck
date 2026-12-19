package app

import (
	"bytes"
	"compress/flate"
	"encoding/json"
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/engine"
)

const traceBlockSize = 128

type traceWriter struct {
	trace    *EventTrace
	block    []engine.EventStep
	buffer   bytes.Buffer
	writer   *flate.Writer
	encoder  *json.Encoder
	lastSeen map[string]int
}

func newTraceWriter() (*traceWriter, error) {
	w := &traceWriter{
		trace: &EventTrace{counts: map[string]int{
			traceImpact: 0, "activate": 0, "advance": 0, "fill": 0, "cancel": 0, "expire": 0, "adjust": 0,
		}},
		block:    make([]engine.EventStep, 0, traceBlockSize),
		lastSeen: make(map[string]int),
	}
	writer, err := flate.NewWriter(&w.buffer, flate.BestSpeed)
	if err != nil {
		return nil, fmt.Errorf("open event compressor: %w", err)
	}
	w.writer = writer
	w.encoder = json.NewEncoder(writer)
	return w, nil
}

func (w *traceWriter) emit(step engine.EventStep) error {
	t := w.trace
	index := t.Len()
	t.times = append(t.times, step.Frame.Time)
	for i := range step.Changes {
		c := &step.Changes[i]
		t.marks = append(t.marks, traceMark{index: index, order: c.ID, kind: c.Kind})
		w.count(c.Kind)
		if hasImpact(c.Kind) {
			w.count(traceImpact)
		}
	}
	w.block = append(w.block, step)
	if len(w.block) == traceBlockSize {
		return w.flush()
	}
	return nil
}

func (w *traceWriter) count(kind string) {
	if w.lastSeen[kind] != w.trace.Len() {
		w.trace.counts[kind]++
		w.lastSeen[kind] = w.trace.Len()
	}
}

func (w *traceWriter) flush() error {
	if err := w.encoder.Encode(w.block); err != nil {
		return fmt.Errorf("encode event block: %w", err)
	}
	if err := w.writer.Close(); err != nil {
		return fmt.Errorf("compress event block: %w", err)
	}
	w.trace.blocks = append(w.trace.blocks, bytes.Clone(w.buffer.Bytes()))
	w.buffer.Reset()
	w.writer.Reset(&w.buffer)
	clear(w.block)
	w.block = w.block[:0]
	return nil
}

func (w *traceWriter) finish() (*EventTrace, error) {
	if w.trace.Len() == 0 {
		return nil, ErrEmptyPeriod
	}
	if len(w.block) > 0 {
		if err := w.flush(); err != nil {
			return nil, err
		}
	}
	return w.trace, nil
}

func (t *EventTrace) readRange(start, end int) ([]engine.EventStep, error) {
	result := make([]engine.EventStep, 0, end-start)
	for n := start / traceBlockSize; n*traceBlockSize < end; n++ {
		block, err := decodeTraceBlock(t.blocks[n])
		if err != nil {
			return nil, fmt.Errorf("read event block %d: %w", n, err)
		}
		base := n * traceBlockSize
		lo, hi := max(0, start-base), min(end-base, traceBlockSize)
		if hi > len(block) {
			return nil, fmt.Errorf("truncated event block %d", n)
		}
		result = append(result, block[lo:hi]...)
	}
	return result, nil
}

func decodeTraceBlock(data []byte) ([]engine.EventStep, error) {
	r := flate.NewReader(bytes.NewReader(data))
	defer r.Close()
	steps := make([]engine.EventStep, 0, traceBlockSize)
	if err := json.NewDecoder(r).Decode(&steps); err != nil {
		return nil, err
	}
	return steps, nil
}
