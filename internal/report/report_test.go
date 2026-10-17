package report_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/portfolio"
	"github.com/Victor3563/Fillcheck/internal/report"
)

var update = flag.Bool("update", false, "update golden files")

func ptr(v float64) *float64 { return &v }

func sampleRuns() []report.Run {
	return []report.Run{
		{Model: "eventprice", Title: "По цене события", Orders: 40, Metrics: portfolio.Metrics{PnL: 150_000, Trades: 20, MaxDrawdown: 20_000, Volume: 2_000}},
		{Model: "tradequeue", Title: "Очередь по ленте сделок", Orders: 40, Metrics: portfolio.Metrics{PnL: -25_000, Trades: 5, MaxDrawdown: 0, Position: 100, Volume: 500}},
		{Model: "l3queue", Title: "Очередь по событиям заявок L3", Orders: 40, Metrics: portfolio.Metrics{PnL: -50_000, Trades: 8, MaxDrawdown: 0, Volume: 800}},
	}
}

func TestBuild_DeviationFromBaseline_TC05(t *testing.T) {
	// Arrange
	runs := sampleRuns()

	// Act
	got, err := report.Build(runs, "l3queue", 0)

	// Assert
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	wantEventPrice := &report.Deviation{
		PnL:         report.Delta{Abs: 200_000, Rel: ptr(4)},
		Trades:      report.Delta{Abs: 12, Rel: ptr(1.5)},
		MaxDrawdown: report.Delta{Abs: 20_000},
	}
	if diff := cmp.Diff(wantEventPrice, got.Models[0].Deviation); diff != "" {
		t.Errorf("eventprice deviation mismatch (-want +got):\n%s", diff)
	}
	if !got.Models[2].IsBaseline || got.Models[2].Deviation != nil {
		t.Errorf("baseline row = %+v, want marked baseline without deviation", got.Models[2])
	}
}

func TestBuild_MissingBaseline_ReturnsError(t *testing.T) {
	// Arrange
	runs := sampleRuns()[:2]

	// Act
	_, err := report.Build(runs, "l3queue", 0)

	// Assert
	if !errors.Is(err, report.ErrNoBaseline) {
		t.Errorf("Build() error = %v, want ErrNoBaseline", err)
	}
}

func TestReport_Markdown_Golden(t *testing.T) {
	// Arrange
	r, err := report.Build(sampleRuns(), "l3queue", 3)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	h := report.Header{
		RunID: "0123456789ab", EngineVersion: "v0.1.0", Instrument: "AAPL", Date: "2012-06-21",
		Period: "09:30:00 – 10:00:00", Strategy: "maker (size=100)", FeePerShare: "0.0000",
		Data: []string{"AAPL_2012-06-21_34200000_57600000_message_10.csv · sha256 abc"},
	}
	var buf bytes.Buffer

	// Act
	err = r.WriteMarkdown(&buf, h)

	// Assert
	if err != nil {
		t.Fatalf("WriteMarkdown() error = %v", err)
	}
	assertGolden(t, "report.md.golden", buf.Bytes())
}

func TestReport_JSON_Golden(t *testing.T) {
	// Arrange
	r, err := report.Build(sampleRuns(), "l3queue", 0)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	// Act
	got, err := json.MarshalIndent(r, "", "  ")

	// Assert
	if err != nil {
		t.Fatalf("MarshalIndent() error = %v", err)
	}
	assertGolden(t, "results.json.golden", got)
}

func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatalf("update golden: %v", err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if diff := cmp.Diff(string(want), string(got)); diff != "" {
		t.Errorf("%s mismatch (-want +got):\n%s", name, diff)
	}
}
