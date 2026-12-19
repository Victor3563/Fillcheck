package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Victor3563/Fillcheck/internal/config"
	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/report"
	"github.com/Victor3563/Fillcheck/internal/runstore"
	"github.com/Victor3563/Fillcheck/internal/strategy"
)

var (
	ErrInstrument  = errors.New("instrument does not match the data files")
	ErrEmptyPeriod = errors.New("period contains no events")
)

const (
	roleMessage   = "message"
	roleOrderbook = "orderbook"
	shortHash     = 12
	unknownDate   = "—"
)

// Options are the circumstances of a command that are not part of the test itself.
type Options struct {
	EngineVersion string
	RunsDir       string
	CreatedAt     string
	Strategies    *strategy.Registry
}

// Outcome is a finished test.
type Outcome struct {
	Dir      string
	Manifest runstore.Manifest
	Report   report.Report
	Results  []byte
	Curve    []byte
	Book     []byte
	Markdown []byte
}

// Run executes the test with all five models and saves it under opts.RunsDir.
func Run(ctx context.Context, test config.Test, opts Options) (Outcome, error) {
	out, err := execute(ctx, test, opts, nil)
	if err != nil {
		return Outcome{}, err
	}
	out.Dir, err = runstore.Save(opts.RunsDir, out.Manifest, out.Results, out.Markdown)
	if err != nil {
		return Outcome{}, err
	}
	if err := runstore.SaveCurve(out.Dir, out.Curve); err != nil {
		return Outcome{}, err
	}
	if err := runstore.SaveBook(out.Dir, out.Book); err != nil {
		return Outcome{}, err
	}
	return out, nil
}

func execute(ctx context.Context, test config.Test, opts Options, saved *runstore.Saved) (Outcome, error) {
	if err := ctx.Err(); err != nil {
		return Outcome{}, err
	}
	newStrategy := func() (strategy.Strategy, error) {
		return opts.Strategies.New(test.Strategy.Name, test.Strategy.Params)
	}
	if _, err := newStrategy(); err != nil {
		return Outcome{}, err
	}
	date, err := checkFileNames(test)
	if err != nil {
		return Outcome{}, err
	}
	data, err := prepareData(opts.RunsDir, test.Data, saved)
	if err != nil {
		return Outcome{}, err
	}
	in, err := loadInput(test, data.paths)
	if err != nil {
		return Outcome{}, err
	}
	specs := engine.StandardModels(engine.ModelParams{SlippageTicks: test.Models.SlippageTicks})
	results, err := engine.RunAll(ctx, in, specs, newStrategy)
	if err != nil {
		return Outcome{}, err
	}
	manifest, err := data.buildManifest(test, in.Window, specs, opts)
	if err != nil {
		return Outcome{}, err
	}
	return render(manifest, results, date)
}

func loadInput(test config.Test, paths config.Data) (engine.Input, error) {
	ds, err := lobster.Load(paths.Message, paths.Orderbook)
	if err != nil {
		return engine.Input{}, err
	}
	start, end, err := test.Period.Window(ds.Events[0].Time, ds.Events[len(ds.Events)-1].Time)
	if err != nil {
		return engine.Input{}, err
	}
	if !hasEventWithin(ds, start, end) {
		return engine.Input{}, fmt.Errorf("%w: %s – %s", ErrEmptyPeriod, config.FormatClock(start), config.FormatClock(end))
	}
	fee, err := test.Costs.Fee()
	if err != nil {
		return engine.Input{}, err
	}
	return engine.Input{
		Events: ds.Events, Snapshots: ds.Snapshots, Levels: ds.Levels, Initial: ds.InitialDepth(),
		Window:   engine.Window{Start: start, End: end},
		Settings: engine.Settings{FeePerShare: fee},
	}, nil
}

func checkFileNames(test config.Test) (string, error) {
	msg, ob, ok := conventionalNames(test.Data)
	if !ok {
		return unknownDate, nil
	}
	if !strings.EqualFold(msg.Ticker, test.Instrument) || !strings.EqualFold(ob.Ticker, test.Instrument) {
		return "", fmt.Errorf("%w: config says %s, files are for %s and %s", ErrInstrument, test.Instrument, msg.Ticker, ob.Ticker)
	}
	if msg.WithKind(lobster.KindOrderbook) != ob {
		return "", fmt.Errorf("%w: %s and %s are not a message/orderbook pair", ErrInstrument,
			filepath.Base(test.Data.Message), filepath.Base(test.Data.Orderbook))
	}
	return msg.Date, nil
}

func conventionalNames(d config.Data) (msg, ob lobster.FileName, ok bool) {
	msg, errMsg := lobster.ParseFileName(d.Message)
	ob, errOb := lobster.ParseFileName(d.Orderbook)
	return msg, ob, errMsg == nil && errOb == nil
}

func hasEventWithin(ds lobster.Dataset, start, end market.Timestamp) bool {
	return slices.ContainsFunc(ds.Events, func(ev market.Event) bool { return ev.Time >= start && ev.Time <= end })
}

func reportRuns(results []engine.Result) []report.Run {
	runs := make([]report.Run, len(results))
	for i := range results {
		r := &results[i]
		runs[i] = report.Run{Model: r.Model, Title: r.Title, Metrics: r.Metrics, Orders: r.Orders}
	}
	return runs
}

func (d inputData) buildManifest(test config.Test, w engine.Window, specs []engine.ModelSpec, opts Options) (runstore.Manifest, error) {
	m := runstore.Manifest{
		CreatedAt:     opts.CreatedAt,
		EngineVersion: opts.EngineVersion,
		Test:          test,
		DataFiles:     d.files,
		Window:        runstore.Window{Start: config.FormatClock(w.Start), End: config.FormatClock(w.End)},
		Baseline:      engine.Baseline,
	}
	for _, s := range specs {
		m.Models = append(m.Models, runstore.ModelRecord{Name: s.Name, Params: s.Params})
	}
	id, err := runstore.ComputeID(m)
	if err != nil {
		return runstore.Manifest{}, err
	}
	m.RunID = id
	return m, nil
}

func render(m runstore.Manifest, rows []engine.Result, date string) (Outcome, error) {
	rep, err := report.Build(reportRuns(rows), engine.Baseline, rows[0].Corrections)
	if err != nil {
		return Outcome{}, err
	}
	results, err := runstore.EncodeJSON(rep)
	if err != nil {
		return Outcome{}, err
	}
	curve, err := encodeCurve(rows)
	if err != nil {
		return Outcome{}, err
	}
	book, err := encodeBook(rows)
	if err != nil {
		return Outcome{}, err
	}
	var md bytes.Buffer
	if err := rep.WriteMarkdown(&md, header(m, date)); err != nil {
		return Outcome{}, err
	}
	return Outcome{Manifest: m, Report: rep, Results: results, Curve: curve, Book: book, Markdown: md.Bytes()}, nil
}

func header(m runstore.Manifest, date string) report.Header {
	h := report.Header{
		RunID:         m.RunID,
		EngineVersion: m.EngineVersion,
		Instrument:    m.Test.Instrument,
		Date:          date,
		Period:        m.Window.Start + " – " + m.Window.End,
		Strategy:      describeStrategy(m.Test.Strategy),
		FeePerShare:   m.Test.Costs.FeePerShare,
	}
	if fee, err := m.Test.Costs.Fee(); err == nil {
		h.FeePerShare = fee.Dollars()
	}
	for _, f := range m.DataFiles {
		h.Data = append(h.Data, fmt.Sprintf("`%s` · sha256 %s…", filepath.Base(f.Path), f.SHA256[:shortHash]))
	}
	return h
}

func describeStrategy(s config.Strategy) string {
	if len(s.Params) == 0 {
		return s.Name
	}
	params := make([]string, 0, len(s.Params))
	for _, k := range slices.Sorted(maps.Keys(s.Params)) {
		params = append(params, k+"="+s.Params[k])
	}
	return s.Name + " (" + strings.Join(params, ", ") + ")"
}
