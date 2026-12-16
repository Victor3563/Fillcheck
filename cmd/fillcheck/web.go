package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/Victor3563/Fillcheck/internal/app"
)

//go:embed web
var dashboard embed.FS

type webServer struct {
	data string
	runs string
	host string
	job  sync.Mutex
}

func serveWeb(ctx context.Context, args []string, out io.Writer) error {
	flags := newFlags("web", out)
	port := flags.Int("port", 8765, "localhost port (0 selects a free port)")
	data := flags.String("data", "data", "directory of LOBSTER pairs")
	runs := flags.String("out", "runs", "directory for saved tests")
	export := flags.String("export", "", "write a standalone HTML comparison of saved tests without starting a server")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("%w: fillcheck web [-port N] [-data dir] [-out dir] [-export report.html]", errUsage)
	}
	if *export != "" {
		return exportWeb(*runs, *export, out)
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(*port))
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp4", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	defer listener.Close()
	s := &webServer{data: *data, runs: *runs, host: listener.Addr().String()}
	fmt.Fprintf(out, "Fillcheck    http://%s/\nData         %s\nRuns         %s\nCtrl+C to stop\n", s.host, s.data, s.runs)
	return s.serve(ctx, listener)
}

func (s *webServer) serve(ctx context.Context, listener net.Listener) error {
	srv := &http.Server{
		Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 10 * time.Minute, IdleTimeout: time.Minute,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *webServer) handler() http.Handler {
	mux := http.NewServeMux()
	assets := http.FileServerFS(dashboard)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/style.css", "/app.js":
			r.URL.Path = "/web" + r.URL.Path
			assets.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("GET /api/catalog", s.catalog)
	mux.HandleFunc("POST /api/run", s.run)
	mux.HandleFunc("POST /api/replay/{id}", s.replay)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		origin := r.Header.Get("Origin")
		if r.Host != s.host || (origin != "" && origin != "http://"+s.host) || (r.Method == http.MethodPost && r.Header.Get("X-Fillcheck") != "1") {
			http.Error(w, "Только локальные запросы из Fillcheck", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func respond(w http.ResponseWriter, obj any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(obj)
}

func (s *webServer) catalog(w http.ResponseWriter, _ *http.Request) {
	if !s.lock(w) {
		return
	}
	defer s.job.Unlock()
	sources, err := s.sources()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	runs, err := s.history()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	respond(w, map[string]any{"runs": runs, "sources": sources, "version": version})
}

func (s *webServer) lock(w http.ResponseWriter) bool {
	if s.job.TryLock() {
		return true
	}
	http.Error(w, "Идёт другой расчёт. Повторите через несколько секунд.", http.StatusConflict)
	return false
}

func (s *webServer) run(w http.ResponseWriter, r *http.Request) {
	if !s.lock(w) {
		return
	}
	defer s.job.Unlock()
	var req webRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
		http.Error(w, "Проверьте параметры запуска", http.StatusBadRequest)
		return
	}
	result, err := s.calculate(r.Context(), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	respond(w, result)
}

func (s *webServer) replay(w http.ResponseWriter, r *http.Request) {
	if !s.lock(w) {
		return
	}
	defer s.job.Unlock()
	id := r.PathValue("id")
	if !validID.MatchString(id) || !s.isRun(id) {
		http.NotFound(w, r)
		return
	}
	opts, err := options(s.runs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	replay, err := app.ReplayRun(r.Context(), filepath.Join(s.runs, id), opts)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	respond(w, map[string]bool{"identical": replay.Identical})
}
