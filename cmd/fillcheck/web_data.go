package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Victor3563/Fillcheck/examples/strategies"
	"github.com/Victor3563/Fillcheck/internal/app"
	"github.com/Victor3563/Fillcheck/internal/config"
	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/lobster"
	"github.com/Victor3563/Fillcheck/internal/runstore"
	"github.com/Victor3563/Fillcheck/internal/synth"
)

const demoID = "demo"

var validID = regexp.MustCompile("^[0-9a-f]{12}$")

type webSource struct {
	ID     string `json:"id"`
	Ticker string `json:"ticker"`
	Date   string `json:"date"`
	Levels int    `json:"levels"`
	data   config.Data
}

type webRequest struct {
	Source   string        `json:"source"`
	Strategy string        `json:"strategy"`
	Size     int           `json:"size"`
	Limit    int           `json:"limit"`
	Slippage int64         `json:"slippage"`
	Fee      string        `json:"fee"`
	Period   config.Period `json:"period"`
}

type webResult struct {
	Curve      json.RawMessage    `json:"curve,omitempty"`
	Book       json.RawMessage    `json:"book,omitempty"`
	Events     []engine.EventStep `json:"events,omitempty"`
	ID         string             `json:"id"`
	Created    string             `json:"created"`
	Version    string             `json:"version"`
	Instrument string             `json:"instrument"`
	Date       string             `json:"date"`
	Levels     int                `json:"levels"`
	Window     runstore.Window    `json:"window"`
	Strategy   config.Strategy    `json:"strategy"`
	Fee        string             `json:"fee"`
	Slippage   int64              `json:"slippage"`
	Report     json.RawMessage    `json:"report"`
}

func summary(m runstore.Manifest, results []byte) webResult {
	name, _ := lobster.ParseFileName(m.Test.Data.Message)
	return webResult{
		ID: m.RunID, Created: m.CreatedAt, Version: m.EngineVersion, Instrument: m.Test.Instrument,
		Date: name.Date, Levels: name.Levels, Window: m.Window, Strategy: m.Test.Strategy,
		Fee: m.Test.Costs.FeePerShare, Slippage: m.Test.Models.SlippageTicks, Report: results,
	}
}

func (s *webServer) sources() ([]webSource, error) {
	defaults := synth.DefaultOptions()
	list := []webSource{{ID: demoID, Ticker: defaults.Ticker, Date: defaults.Date, Levels: defaults.Levels}}
	entries, err := os.ReadDir(s.data)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	base, err := filepath.Abs(s.data)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		name, err := lobster.ParseFileName(entry.Name())
		if err != nil || name.Kind != lobster.KindMessage || !entry.Type().IsRegular() {
			continue
		}
		ob := filepath.Join(base, name.WithKind(lobster.KindOrderbook).String())
		stat, err := os.Lstat(ob)
		if err != nil || !stat.Mode().IsRegular() {
			continue
		}
		list = append(list, webSource{ID: entry.Name(), Ticker: name.Ticker, Date: name.Date, Levels: name.Levels,
			data: config.Data{Message: filepath.Join(base, entry.Name()), Orderbook: ob}})
	}
	return list, nil
}

func (s *webServer) demoData() (config.Data, error) {
	dir, err := filepath.Abs(filepath.Join(s.runs, ".demo"))
	if err != nil {
		return config.Data{}, err
	}
	if err := makeDir(dir); err != nil {
		return config.Data{}, err
	}
	ds, name, err := synth.Generate(synth.DefaultOptions())
	if err != nil {
		return config.Data{}, err
	}
	message, orderbook, err := lobster.Save(dir, name, ds)
	if err != nil {
		return config.Data{}, err
	}
	return config.Data{Message: message, Orderbook: orderbook}, nil
}

func (s *webServer) input(id string) (webSource, error) {
	list, err := s.sources()
	if err != nil {
		return webSource{}, err
	}
	for _, source := range list {
		if source.ID == id {
			if id == demoID {
				source.data, err = s.demoData()
			}
			return source, err
		}
	}
	return webSource{}, errors.New("источник недоступен. Проверьте файлы в папке данных")
}

func (req webRequest) validate() error {
	if req.Strategy != strategies.MakerName && req.Strategy != strategies.TakerName {
		return errors.New("выберите maker или taker")
	}
	if req.Size < 1 || req.Size > req.Limit || req.Limit > 1000000 {
		return errors.New("размер заявки должен быть от 1 до лимита позиции, максимум 1 000 000")
	}
	if req.Slippage < 0 || req.Slippage > 1000 {
		return errors.New("проскальзывание должно быть от 0 до 1000 тиков")
	}
	if fee, err := config.ParseDollars(req.Fee); err != nil || fee > 1000000 {
		return errors.New("укажите комиссию от 0 до 100 долларов с точностью до 4 знаков")
	}
	return nil
}

func (s *webServer) calculate(ctx context.Context, req webRequest) (webResult, error) {
	if err := req.validate(); err != nil {
		return webResult{}, err
	}
	src, err := s.input(req.Source)
	if err != nil {
		return webResult{}, err
	}
	test := config.Test{
		Instrument: src.Ticker, Data: src.data, Period: req.Period,
		Strategy: config.Strategy{Name: req.Strategy, Params: map[string]string{
			"size": strconv.Itoa(req.Size), "max_position": strconv.Itoa(req.Limit),
		}},
		Costs: config.Costs{FeePerShare: req.Fee}, Models: config.Models{SlippageTicks: req.Slippage},
	}
	if err := test.Validate(); err != nil {
		return webResult{}, err
	}
	opts, err := options(s.runs)
	if err != nil {
		return webResult{}, err
	}
	out, err := app.Run(ctx, test, opts)
	if err != nil {
		return webResult{}, fmt.Errorf("расчёт не завершён: %w", err)
	}
	return summary(out.Manifest, out.Results), nil
}

func (s *webServer) isRun(id string) bool {
	fi, err := os.Lstat(filepath.Join(s.runs, id))
	return err == nil && fi.IsDir()
}

func (s *webServer) history() ([]webResult, error) {
	entries, err := os.ReadDir(s.runs)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	list := make([]webResult, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !validID.MatchString(entry.Name()) {
			continue
		}
		saved, err := runstore.Load(filepath.Join(s.runs, entry.Name()))
		if err != nil || saved.Manifest.RunID != entry.Name() || !json.Valid(saved.Results) {
			continue
		}
		list = append(list, summary(saved.Manifest, saved.Results))
	}
	slices.SortStableFunc(list, func(a, b webResult) int { return strings.Compare(b.Created, a.Created) })
	return list, nil
}
