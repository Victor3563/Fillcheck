package main

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/portfolio"
	"github.com/Victor3563/Fillcheck/internal/report"
)

// TestWorkflow_HandCalculatedFiveModels_TC04_TC05 starts with 10 shares ahead
// of the maker's bid at $100. Another 12 join behind it. The exchange cancels
// 4 ahead, then fills 6 ahead and 8 behind. The naive models fill 10 twice,
// levelvolume fills 6+4, tradequeue fills 6+8-10=4, and L3 fills 8.
// The mid drops from $100.010 to $100.005 after both executions. Net of a
// $0.001 fee, each share earns 40 money units and loses 50 from the peak.
// Slippage adds 100 to the cost, so its peak stays at zero and it loses 60 per share.
func TestWorkflow_HandCalculatedFiveModels_TC04_TC05(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	cfg := writeControlFixture(t, dir)
	delta := func(abs int64, rel float64) report.Delta {
		return report.Delta{Abs: abs, Rel: &rel}
	}
	want := []struct {
		model     string
		metrics   portfolio.Metrics
		deviation *report.Deviation
	}{
		{
			model:     "eventprice",
			metrics:   portfolio.Metrics{PnL: 800, Trades: 2, MaxDrawdown: 1000, Position: 20, Volume: 20, Fees: 200},
			deviation: &report.Deviation{PnL: delta(480, 1.5), Trades: delta(1, 1), MaxDrawdown: delta(600, 1.5)},
		},
		{
			model:     "slippage",
			metrics:   portfolio.Metrics{PnL: -1200, Trades: 2, MaxDrawdown: 1200, Position: 20, Volume: 20, Fees: 200},
			deviation: &report.Deviation{PnL: delta(-1520, -4.75), Trades: delta(1, 1), MaxDrawdown: delta(800, 2)},
		},
		{
			model:     "levelvolume",
			metrics:   portfolio.Metrics{PnL: 400, Trades: 2, MaxDrawdown: 500, Position: 10, Volume: 10, Fees: 100},
			deviation: &report.Deviation{PnL: delta(80, 0.25), Trades: delta(1, 1), MaxDrawdown: delta(100, 0.25)},
		},
		{
			model:     "tradequeue",
			metrics:   portfolio.Metrics{PnL: 160, Trades: 1, MaxDrawdown: 200, Position: 4, Volume: 4, Fees: 40},
			deviation: &report.Deviation{PnL: delta(-160, -0.5), Trades: delta(0, 0), MaxDrawdown: delta(-200, -0.5)},
		},
		{
			model:   "l3queue",
			metrics: portfolio.Metrics{PnL: 320, Trades: 1, MaxDrawdown: 400, Position: 8, Volume: 8, Fees: 80},
		},
	}

	// Act
	stdout, stderr, code := execute(t, "run", "-out", filepath.Join(dir, "runs"), cfg)

	// Assert
	if code != exitOK {
		t.Fatalf("run exit %d: %s", code, stderr)
	}
	raw := readFile(t, filepath.Join(savedDir(t, stdout), "results.json"))
	var got report.Report
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if got.Baseline != "l3queue" || got.DataCorrections != 0 || len(got.Models) != len(want) {
		t.Fatalf("unexpected report: %s", raw)
	}
	for i, w := range want {
		row := got.Models[i]
		if row.Model != w.model || row.IsBaseline != (w.model == "l3queue") {
			t.Errorf("row %d: model %q, baseline %t, want %q with l3queue as baseline", i, row.Model, row.IsBaseline, w.model)
		}
		if diff := cmp.Diff(w.metrics, row.Metrics); diff != "" {
			t.Errorf("%s metrics mismatch (-want +got):\n%s", w.model, diff)
		}
		if diff := cmp.Diff(w.deviation, row.Deviation); diff != "" {
			t.Errorf("%s deviation mismatch (-want +got):\n%s", w.model, diff)
		}
	}
}

func writeControlFixture(t *testing.T, dir string) string {
	t.Helper()
	writeFile(t, filepath.Join(dir, "CONTROL_2012-06-21_34200000_57600000_message_1.csv"), `34200.0,1,1,10,1000000,1
34200.1,1,2,12,1000000,1
34200.2,2,1,4,1000000,1
34200.3,4,1,6,1000000,1
34200.4,4,2,8,1000000,1
34200.5,1,3,20,1000100,-1
`)
	writeFile(t, filepath.Join(dir, "CONTROL_2012-06-21_34200000_57600000_orderbook_1.csv"), `1000200,20,1000000,10
1000200,20,1000000,22
1000200,20,1000000,18
1000200,20,1000000,12
1000200,20,1000000,4
1000100,20,1000000,4
`)
	cfg := filepath.Join(dir, "control.yaml")
	writeFile(t, cfg, `instrument: CONTROL
data:
  message: CONTROL_2012-06-21_34200000_57600000_message_1.csv
  orderbook: CONTROL_2012-06-21_34200000_57600000_orderbook_1.csv
strategy:
  name: maker
  params: {size: 10, max_position: 30}
costs:
  fee_per_share: "0.0010"
models:
  slippage_ticks: 1
`)
	return cfg
}
