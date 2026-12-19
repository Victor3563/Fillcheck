package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Victor3563/Fillcheck/internal/app"
	"github.com/Victor3563/Fillcheck/internal/runstore"
)

type playbackLoader func(dir string) ([]byte, error)

func (s *webServer) playback(load playbackLoader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validID.MatchString(id) || !s.isRun(id) {
			http.NotFound(w, r)
			return
		}
		if !s.lock(w) {
			return
		}
		defer s.job.Unlock()
		data, err := s.savedPlayback(r.Context(), filepath.Join(s.runs, id), load)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(data)
	}
}

func (s *webServer) savedPlayback(ctx context.Context, dir string, load playbackLoader) ([]byte, error) {
	data, err := load(dir)
	if !errors.Is(err, os.ErrNotExist) {
		return data, err
	}
	repeated, err := s.replayPlayback(ctx, dir)
	if err != nil {
		return nil, err
	}
	if err := cachePlayback(dir, repeated); err != nil {
		return nil, err
	}
	return load(dir)
}

func (s *webServer) replayPlayback(ctx context.Context, dir string) (app.Outcome, error) {
	opts, err := options(s.runs)
	if err != nil {
		return app.Outcome{}, err
	}
	replay, err := app.ReplayRun(ctx, dir, opts)
	if err != nil {
		return app.Outcome{}, err
	}
	if !replay.Identical || replay.Saved.Manifest.RunID != filepath.Base(dir) {
		return app.Outcome{}, errors.New("результаты старого теста и повтора различаются")
	}
	return replay.Repeated, nil
}

func cachePlayback(dir string, repeated app.Outcome) error {
	saveMissing := func(name string, data []byte, save func(string, []byte) error) error {
		_, err := os.Lstat(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return save(dir, data)
		}
		return err
	}
	if err := saveMissing(runstore.CurveFile, repeated.Curve, runstore.SaveCurve); err != nil {
		return err
	}
	return saveMissing(runstore.BookFile, repeated.Book, runstore.SaveBook)
}

func (s *webServer) exportPlayback(results []webResult, stdout io.Writer) {
	for i := range results {
		r := &results[i]
		read := func(load playbackLoader) []byte {
			data, err := load(filepath.Join(s.runs, r.ID))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				fmt.Fprintf(stdout, "Skipped playback file for %s: %v\n", r.ID, err)
			}
			return data
		}
		r.Curve = read(runstore.LoadCurve)
		r.Book = read(runstore.LoadBook)
	}
}
