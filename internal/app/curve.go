package app

import (
	"encoding/json"
	"fmt"

	"github.com/Victor3563/Fillcheck/internal/engine"
	"github.com/Victor3563/Fillcheck/internal/market"
	"github.com/Victor3563/Fillcheck/internal/report"
)

type chart struct {
	Times  []market.Timestamp `json:"times"`
	Models map[string]series  `json:"models"`
}

type series struct {
	PnL      []market.Money   `json:"pnl"`
	Drawdown []market.Money   `json:"drawdown"`
	Peak     market.Timestamp `json:"peak"`
	Trough   market.Timestamp `json:"trough"`
}

func encodeCurve(rows []engine.Result) ([]byte, error) {
	n := len(rows[0].Curve)
	c := chart{Times: make([]market.Timestamp, n), Models: make(map[string]series, len(rows))}
	for i, point := range rows[0].Curve {
		c.Times[i] = point.Time
	}
	for idx := range rows {
		row := &rows[idx]
		if len(row.Curve) != n || n == 0 || row.Curve[n-1].PnL != row.Metrics.PnL {
			return nil, fmt.Errorf("inconsistent equity curve for %s", row.Model)
		}
		s := series{
			PnL: make([]market.Money, n), Drawdown: make([]market.Money, n),
			Peak: row.PeakTime, Trough: row.TroughTime,
		}
		for i, point := range row.Curve {
			if point.Time != c.Times[i] {
				return nil, fmt.Errorf("unaligned equity curve for %s at sample %d", row.Model, i)
			}
			s.PnL[i], s.Drawdown[i] = point.PnL, point.Drawdown
		}
		c.Models[row.Model] = s
	}
	return json.Marshal(c)
}

func encodeBook(rows []engine.Result) ([]byte, error) {
	for i := range rows {
		row := &rows[i]
		if row.Model != engine.Baseline {
			continue
		}
		if len(row.Book) == 0 || len(row.Book) != len(row.Curve) {
			return nil, fmt.Errorf("got %d book frames for %d samples", len(row.Book), len(row.Curve))
		}
		for j := range row.Book {
			if row.Book[j].Time != row.Curve[j].Time {
				return nil, fmt.Errorf("unaligned order book at sample %d", j)
			}
		}
		return json.Marshal(row.Book)
	}
	return nil, report.ErrNoBaseline
}
