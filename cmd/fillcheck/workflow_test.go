package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Victor3563/Fillcheck/internal/config"
	"github.com/Victor3563/Fillcheck/internal/report"
	"github.com/Victor3563/Fillcheck/internal/runstore"
)

type workspace struct {
	dir       string
	message   string
	orderbook string
}

func newWorkspace(t *testing.T) workspace {
	t.Helper()
	dir := t.TempDir()
	stdout, stderr, code := execute(t, "synth", "-out", filepath.Join(dir, "data"), "-minutes", "3", "-seed", "7")
	if code != exitOK {
		t.Fatalf("synth exit %d: %s", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	return workspace{dir: dir, message: lines[1], orderbook: lines[2]}
}

func (w workspace) config(t *testing.T, strategyBlock string) string {
	t.Helper()
	path := filepath.Join(w.dir, "test.yaml")
	content := fmt.Sprintf(`instrument: SYNTH
data:
  message: %q
  orderbook: %q
period:
  start: "09:30:30"
  end: "09:32:30"
%s
costs:
  fee_per_share: "0.0010"
models:
  slippage_ticks: 1
`, w.message, w.orderbook, strategyBlock)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

const makerBlock = "strategy:\n  name: maker\n  params:\n    size: 100\n    max_position: 300"

func execute(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, &out, &errOut)
	return out.String(), errOut.String(), code
}

func savedDir(t *testing.T, stdout string) string {
	t.Helper()
	const marker = "Saved to "
	i := strings.LastIndex(stdout, marker)
	if i < 0 {
		t.Fatalf("no %q in output:\n%s", marker, stdout)
	}
	return strings.TrimSpace(stdout[i+len(marker):])
}

func TestWorkflow_RunSavesConditionsAndFiveResults_TC01_TC03_TC06(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	cfg := w.config(t, makerBlock)
	runs := filepath.Join(w.dir, "runs")
	want := config.Test{
		Instrument: "SYNTH",
		Data:       config.Data{Message: w.message, Orderbook: w.orderbook},
		Period:     config.Period{Start: "09:30:30", End: "09:32:30"},
		Strategy:   config.Strategy{Name: "maker", Params: map[string]string{"size": "100", "max_position": "300"}},
		Costs:      config.Costs{FeePerShare: "0.0010"},
		Models:     config.Models{SlippageTicks: 1},
	}

	// Act
	stdout, stderr, code := execute(t, "run", "-out", runs, cfg)

	// Assert
	if code != exitOK {
		t.Fatalf("run exit %d: %s", code, stderr)
	}
	dir := savedDir(t, stdout)
	saved, err := runstore.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := saved.Manifest
	if diff := cmp.Diff(want, m.Test); diff != "" {
		t.Errorf("saved settings mismatch (-want +got):\n%s", diff)
	}
	if m.EngineVersion != version || len(m.DataFiles) != 2 {
		t.Errorf("manifest has version %q and %d files, want %q and 2", m.EngineVersion, len(m.DataFiles), version)
	}
	for _, file := range m.DataFiles {
		if len(file.SHA256) != 64 || file.Bytes == 0 {
			t.Errorf("missing SHA-256 or size for %q", file.Path)
		}
	}
	var result report.Report
	if err := json.Unmarshal(saved.Results, &result); err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(result.Models))
	for i, row := range result.Models {
		names[i] = row.Model
	}
	if diff := cmp.Diff([]string{"eventprice", "slippage", "levelvolume", "tradequeue", "l3queue"}, names); diff != "" {
		t.Errorf("saved models mismatch (-want +got):\n%s", diff)
	}
	if !strings.Contains(readFile(t, filepath.Join(dir, "report.md")), "База сравнения — **l3queue**") {
		t.Error("report does not name the baseline")
	}
}

func TestWorkflow_ReplayReproducesExactly_TC08(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	stdout, stderr, code := execute(t, "run", "-out", filepath.Join(w.dir, "runs"), w.config(t, makerBlock))
	if code != exitOK {
		t.Fatalf("run exit %d: %s", code, stderr)
	}
	dir := savedDir(t, stdout)

	// Act
	out, errOut, code := execute(t, "replay", dir)

	// Assert
	if code != exitOK || !strings.Contains(out, "reproduced") {
		t.Errorf("replay exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestWorkflow_ReplayRefusesChangedData(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	stdout, _, code := execute(t, "run", "-out", filepath.Join(w.dir, "runs"), w.config(t, makerBlock))
	if code != exitOK {
		t.Fatalf("run exit %d", code)
	}
	dir := savedDir(t, stdout)
	appendLine(t, w.message, "57599.0,3,1,1,1000000,1\n")

	// Act
	_, stderr, code := execute(t, "replay", dir)

	// Assert
	if code != exitFailure || !strings.Contains(stderr, "data file changed") {
		t.Errorf("replay exit %d, stderr %q; want failure about changed data", code, stderr)
	}
}

func TestWorkflow_SameConditionsSameRunID(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	cfg := w.config(t, makerBlock)
	runs := filepath.Join(w.dir, "runs")
	first, _, _ := execute(t, "run", "-out", runs, cfg)

	// Act
	second, _, code := execute(t, "run", "-out", runs, cfg)

	// Assert
	if code != exitOK || savedDir(t, first) != savedDir(t, second) {
		t.Errorf("run dirs %s and %s differ", savedDir(t, first), savedDir(t, second))
	}
}

func TestWorkflow_Errors(t *testing.T) {
	tests := []struct {
		name     string
		block    string
		edit     func(string) string
		wantText string
	}{
		{name: "unknown strategy", block: "strategy:\n  name: oracle", wantText: "unknown strategy"},
		{name: "unknown strategy parameter", block: "strategy:\n  name: maker\n  params:\n    sise: 1", wantText: "unknown sise"},
		{name: "wrong instrument", block: makerBlock, edit: func(s string) string { return strings.Replace(s, "instrument: SYNTH", "instrument: AAPL", 1) }, wantText: "instrument"},
		{name: "period without events", block: makerBlock, edit: func(s string) string { return strings.Replace(s, `"09:32:30"`, `"09:30:30.000000001"`, 1) }, wantText: "no events"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := newWorkspace(t)
			cfg := w.config(t, tt.block)
			if tt.edit != nil {
				writeFile(t, cfg, tt.edit(readFile(t, cfg)))
			}

			// Act
			_, stderr, code := execute(t, "run", "-out", filepath.Join(w.dir, "runs"), cfg)

			// Assert
			if code != exitFailure || !strings.Contains(stderr, tt.wantText) {
				t.Errorf("exit %d, stderr %q; want failure mentioning %q", code, stderr, tt.wantText)
			}
		})
	}
}

func TestRun_Strategies_ListsExamples(t *testing.T) {
	// Arrange
	args := []string{"strategies"}

	// Act
	stdout, _, code := execute(t, args...)

	// Assert
	if code != exitOK || stdout != "idle\nmaker\ntaker\n" {
		t.Errorf("strategies exit %d, stdout %q", code, stdout)
	}
}

func TestRun_MissingArgument_IsUsageError(t *testing.T) {
	// Arrange
	args := []string{"run"}

	// Act
	_, stderr, code := execute(t, args...)

	// Assert
	if code != exitUsage || !strings.Contains(stderr, "config.yaml") {
		t.Errorf("exit %d, stderr %q; want usage error", code, stderr)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func appendLine(t *testing.T, path, line string) {
	t.Helper()
	writeFile(t, path, readFile(t, path)+line)
}
