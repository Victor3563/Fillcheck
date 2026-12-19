package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Victor3563/Fillcheck/internal/app"
	"github.com/Victor3563/Fillcheck/internal/report"
)

type webLog struct {
	logger *log.Logger
	file   *os.File
}

func openWebLog(out io.Writer) (*webLog, error) {
	path := os.Getenv("FILLCHECK_DEMO_LOG")
	audit := &webLog{}
	if path == "" {
		return audit, nil
	}
	if path != "-" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // local operator chooses the log file
		if err != nil {
			return nil, fmt.Errorf("open demo log: %w", err)
		}
		audit.file = f
		out = io.MultiWriter(out, f)
	}
	audit.logger = log.New(out, "", log.Ltime)
	audit.logger.Printf("Fillcheck  |  engine %s  |  live log", version)
	return audit, nil
}

func (l *webLog) close() {
	if l != nil && l.file != nil {
		_ = l.file.Close()
	}
}

type loggedResponse struct {
	http.ResponseWriter
	status int
}

func (w *loggedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *loggedResponse) WriteHeader(code int) {
	if w.status == 0 && code >= http.StatusOK {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *loggedResponse) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

func (l *webLog) handler(next http.Handler) http.Handler {
	if l == nil || l.logger == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		resp := &loggedResponse{ResponseWriter: w}
		next.ServeHTTP(resp, r)
		if resp.status == 0 {
			resp.status = http.StatusOK
		}
		if r.Pattern != "" {
			l.logger.Printf("HTTP  %s  |  %d  |  %s", r.Pattern, resp.status, time.Since(start).Round(time.Microsecond))
		}
	})
}

func (l *webLog) result(run webResult) {
	if l == nil || l.logger == nil {
		return
	}
	params := run.Strategy.Params
	l.logger.Printf("RUN  |  %s  |  %s  |  %s – %s  |  size %s  |  limit %s  |  fee %s USD/share  |  slippage %d ticks",
		run.Instrument, run.Strategy.Name, run.Window.Start, run.Window.End,
		params["size"], params["max_position"], strings.TrimSpace(run.Fee), run.Slippage)
	var rep report.Report
	if json.Unmarshal(run.Report, &rep) == nil {
		l.table(run.ID, rep)
	}
}

func (l *webLog) replay(id string, replay app.Replay) {
	if l == nil || l.logger == nil {
		return
	}
	l.table(id, replay.Repeated.Report)
	l.logger.Printf("VERIFY  |  %s  |  byte-for-byte identical = %t", id, replay.Identical)
}

func (l *webLog) table(id string, rep report.Report) {
	var table strings.Builder
	fmt.Fprintf(&table, "RESULT  |  %s  |  %d models\n", id, len(rep.Models))
	fmt.Fprintf(&table, "%-14s %13s %9s %12s %13s\n", "Model", "PnL (USD)", "Fills", "Shares", "Max DD (USD)")
	for _, row := range rep.Models {
		m := row.Metrics
		fmt.Fprintf(&table, "%-14s %13s %9d %12d %13s\n", row.Model, m.PnL.Dollars(), m.Trades, m.Volume, m.MaxDrawdown.Dollars())
	}
	l.logger.Print(table.String())
}
