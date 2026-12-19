package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"

	"github.com/Victor3563/Fillcheck/internal/app"
)

type eventCache struct {
	id    string
	trace *app.EventTrace
}

func (s *webServer) events(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) || !s.isRun(id) {
		http.NotFound(w, r)
		return
	}
	q := requestBody[app.TraceQuery](w, r)
	if q == nil {
		return
	}
	if err := q.Validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !s.lock(w) {
		return
	}
	defer s.job.Unlock()
	page, err := s.eventPage(r.Context(), id, *q)
	if err != nil {
		status := http.StatusUnprocessableEntity
		if errors.Is(err, app.ErrTraceQuery) {
			status = http.StatusBadRequest
		}
		http.Error(w, err.Error(), status)
		return
	}
	respond(w, page)
}

func (s *webServer) eventPage(ctx context.Context, id string, q app.TraceQuery) (app.TracePage, error) {
	if s.cached.id != id {
		s.cached = eventCache{}
		trace, err := s.buildTrace(ctx, id)
		if err != nil {
			return app.TracePage{}, err
		}
		s.cached = eventCache{id: id, trace: trace}
	}
	return s.cached.trace.Page(q)
}

func (s *webServer) buildTrace(ctx context.Context, id string) (*app.EventTrace, error) {
	opts, err := options(s.runs)
	if err != nil {
		return nil, err
	}
	return app.BuildTrace(ctx, filepath.Join(s.runs, id), opts)
}

func (s *webServer) exportEvents(ctx context.Context, runs []webResult, id string) error {
	for i := range runs {
		if runs[i].ID != id {
			continue
		}
		trace, err := s.buildTrace(ctx, id)
		if err != nil {
			return err
		}
		runs[i].Events, err = trace.All()
		if err != nil {
			return err
		}
		return s.ensureExportSamples(ctx, &runs[i])
	}
	return fmt.Errorf("unknown saved run ID %q for event export", id)
}

func (s *webServer) ensureExportSamples(ctx context.Context, result *webResult) error {
	if result.Book != nil && result.Curve != nil {
		return nil
	}
	repeated, err := s.replayPlayback(ctx, filepath.Join(s.runs, result.ID))
	if err != nil {
		return err
	}
	result.Book, result.Curve = repeated.Book, repeated.Curve
	return nil
}
