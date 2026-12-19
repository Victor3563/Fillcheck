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
	"github.com/Victor3563/Fillcheck/internal/runstore"
)

//go:embed web
var dashboard embed.FS

type webServer struct {
	audit  *webLog
	data   string
	runs   string
	host   string
	job    sync.Mutex
	cached eventCache
}

func serveWeb(ctx context.Context, args []string, out io.Writer) error {
	flags := newFlags("web", out)
	port := flags.Int("port", 8765, "localhost port (0 selects a free port)")
	data := flags.String("data", "data", "directory of LOBSTER pairs")
	runs := flags.String("out", "runs", "directory for saved tests")
	export := flags.String("export", "", "write a standalone HTML comparison of saved tests without starting a server")
	events := flags.String("events", "", "with -export, include every event for one saved run ID (up to 10000 events)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*events != "" && *export == "") {
		return fmt.Errorf("%w: fillcheck web [-port N] [-data dir] [-out dir] [-export report.html [-events RUNID]]", errUsage)
	}
	s := &webServer{data: *data, runs: *runs}
	if *export != "" {
		return s.exportWeb(ctx, *export, *events, out)
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(*port))
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp4", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	defer listener.Close()
	audit, err := openWebLog(out)
	if err != nil {
		return err
	}
	defer audit.close()
	s.host, s.audit = listener.Addr().String(), audit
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
		case "/", "/style.css", "/app.js", "/chart.js", "/book.js", "/events.js":
			r.URL.Path = "/web" + r.URL.Path
			assets.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("GET /api/catalog", s.catalog)
	mux.HandleFunc("POST /api/run", s.run)
	mux.HandleFunc("POST /api/replay/{id}", s.replay)
	mux.HandleFunc("POST /api/curve/{id}", s.playback(runstore.LoadCurve))
	mux.HandleFunc("POST /api/book/{id}", s.playback(runstore.LoadBook))
	mux.HandleFunc("POST /api/events/{id}", s.events)
	logged := s.audit.handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		origin := r.Header.Get("Origin")
		if r.Host != s.host || (origin != "" && origin != "http://"+s.host) || (r.Method == http.MethodPost && r.Header.Get("X-Fillcheck") != "1") {
			http.Error(w, "Только локальные запросы из Fillcheck", http.StatusForbidden)
			return
		}
		logged.ServeHTTP(w, r)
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

func requestBody[T any](w http.ResponseWriter, r *http.Request) *T {
	var req *T
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || req == nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
		http.Error(w, "Проверьте параметры запроса", http.StatusBadRequest)
		return nil
	}
	return req
}

func (s *webServer) run(w http.ResponseWriter, r *http.Request) {
	if !s.lock(w) {
		return
	}
	defer s.job.Unlock()
	req := requestBody[webRequest](w, r)
	if req == nil {
		return
	}
	s.cached = eventCache{}
	result, err := s.calculate(r.Context(), *req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.audit.result(result)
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
	if id == s.cached.id {
		s.cached = eventCache{}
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
	s.audit.replay(id, replay)
	respond(w, map[string]bool{"identical": replay.Identical})
}
