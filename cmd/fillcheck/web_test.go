package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/report"
)

const (
	webTestHost   = "127.0.0.1:8765"
	controlSource = "CONTROL_2012-06-21_34200000_57600000_message_1.csv"
	controlRun    = `{"source":"` + controlSource + `","strategy":"maker","size":10,"limit":30,"slippage":1,"fee":"0.0010","period":{"start":"09:30:00","end":"09:30:00.5"}}`
)

type webCatalog struct {
	Sources []webSource `json:"sources"`
	Runs    []webResult `json:"runs"`
	Version string      `json:"version"`
}

func testWebServer(t *testing.T) *webServer {
	t.Helper()
	dir := t.TempDir()
	return &webServer{data: filepath.Join(dir, "data"), runs: filepath.Join(dir, "runs"), host: webTestHost}
}

func controlWebServer(t *testing.T) *webServer {
	t.Helper()
	s := testWebServer(t)
	if err := os.Mkdir(s.data, 0o700); err != nil {
		t.Fatal(err)
	}
	writeControlFixture(t, s.data)
	return s
}

func webCall(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+webTestHost+path, strings.NewReader(body))
	req.Header.Set("Origin", "http://"+webTestHost)
	req.Header.Set("X-Fillcheck", "1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func webJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var got T
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("want JSON with status 200, got %d: %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestWeb_EmbeddedAssets(t *testing.T) {
	// Arrange
	h := testWebServer(t).handler()
	for _, file := range []string{"index.html", "style.css", "app.js", "chart.js", "book.js", "events.js"} {
		path := "/" + file
		if file == "index.html" {
			path = "/"
		}
		want, err := dashboard.ReadFile("web/" + file)
		if err != nil {
			t.Fatal(err)
		}

		// Act
		w := webCall(h, http.MethodGet, path, "")

		// Assert
		if w.Code != http.StatusOK || len(want) == 0 || !bytes.Equal(w.Body.Bytes(), want) {
			t.Errorf("%s: expected embedded %s, got %d, %d bytes", path, file, w.Code, w.Body.Len())
		}
		mime := w.Header().Get("Content-Type")
		if strings.HasSuffix(file, ".js") && !strings.Contains(mime, "javascript") {
			t.Errorf("script served as %q with nosniff enabled", mime)
		}
		if file == "style.css" && !strings.HasPrefix(mime, "text/css") {
			t.Errorf("stylesheet served as %q with nosniff enabled", mime)
		}
		if w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: missing security headers", path)
		}
	}
}

func TestWeb_DemoWithoutLocalData(t *testing.T) {
	// Arrange
	h := testWebServer(t).handler()
	payload := `{"source":"demo","strategy":"taker","size":100,"limit":300,"slippage":1,"fee":"0.0030"}`

	// Act
	before := webJSON[webCatalog](t, webCall(h, http.MethodGet, "/api/catalog", ""))
	run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", payload))

	// Assert
	if len(before.Sources) != 1 || before.Sources[0].ID != demoID || before.Runs == nil || len(before.Runs) != 0 {
		t.Fatalf("unexpected first-launch catalog: %+v", before)
	}
	if run.Instrument != before.Sources[0].Ticker || run.Strategy.Name != "taker" || !validID.MatchString(run.ID) {
		t.Fatalf("unexpected demo result: %+v", run)
	}
}

func TestWeb_LocalRunCatalogAndReplay(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	h := s.handler()
	writeFile(t, filepath.Join(s.data, "ORPHAN_2012-06-21_34200000_57600000_message_1.csv"), "no pair")

	// Act
	run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	catalog := webJSON[webCatalog](t, webCall(h, http.MethodGet, "/api/catalog", ""))
	if err := os.Rename(s.data, s.data+"-moved"); err != nil {
		t.Fatal(err)
	}
	replay := webJSON[map[string]bool](t, webCall(h, http.MethodPost, "/api/replay/"+run.ID, ""))

	// Assert
	if catalog.Version != version || len(catalog.Sources) != 2 || catalog.Sources[1].ID != controlSource {
		t.Fatalf("unexpected catalog version %q, sources %+v", catalog.Version, catalog.Sources)
	}
	if len(catalog.Runs) != 1 || catalog.Runs[0].ID != run.ID || !bytes.Equal(catalog.Runs[0].Report, run.Report) {
		t.Fatal("catalog does not contain exactly the saved report")
	}
	if catalog.Runs[0].Book != nil || catalog.Runs[0].Curve != nil || run.Book != nil || run.Curve != nil ||
		run.Events != nil || catalog.Runs[0].Events != nil {
		t.Fatal("playback data should only be fetched on demand")
	}
	if run.Instrument != "CONTROL" || run.Levels != 1 || run.Date != "2012-06-21" || run.Window.End != "09:30:00.5" {
		t.Fatalf("wrong source or period: %+v", run)
	}
	var result report.Report
	if err := json.Unmarshal(run.Report, &result); err != nil {
		t.Fatal(err)
	}
	if result.Baseline != "l3queue" || len(result.Models) != 5 || result.Models[4].Metrics.PnL != 320 {
		t.Errorf("unexpected control result: %s", run.Report)
	}
	if !replay["identical"] {
		t.Error("replay did not reproduce the archived run")
	}
}

func TestWeb_ReplayRejectsChangedSource(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	h := s.handler()
	run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	appendLine(t, filepath.Join(s.data, controlSource), "34200.6,3,3,20,1000100,-1\n")

	// Act
	w := webCall(h, http.MethodPost, "/api/replay/"+run.ID, "")

	// Assert
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("changed input returned status %d, want 422", w.Code)
	}
}

func TestWeb_RejectsForeignRequests(t *testing.T) {
	h := testWebServer(t).handler()
	for _, tt := range []struct{ name, host, origin, marker string }{
		{"wrong host", "example.org", "", "1"},
		{"foreign origin", webTestHost, "https://example.org", "1"},
		{"other port", webTestHost, "http://127.0.0.1:9999", "1"},
		{"no request marker", webTestHost, "http://" + webTestHost, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(controlRun))
			req.Host = tt.host
			req.Header.Set("Origin", tt.origin)
			req.Header.Set("X-Fillcheck", tt.marker)
			w := httptest.NewRecorder()

			// Act
			h.ServeHTTP(w, req)

			// Assert
			if w.Code != http.StatusForbidden {
				t.Fatalf("got %d, want forbidden", w.Code)
			}
		})
	}
}

func TestWeb_InvalidRequests(t *testing.T) {
	h := controlWebServer(t).handler()
	for _, tt := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"private file", http.MethodGet, "/runs/.data/history.csv", "", http.StatusNotFound},
		{"embedded source", http.MethodGet, "/web/index.html", "", http.StatusNotFound},
		{"invalid run path", http.MethodPost, "/api/replay/%2e%2e%2fother", "", http.StatusNotFound},
		{"missing run", http.MethodPost, "/api/replay/abcdef012345", "", http.StatusNotFound},
		{"invalid book path", http.MethodPost, "/api/book/%2e%2e%2fother", "", http.StatusNotFound},
		{"missing book", http.MethodPost, "/api/book/abcdef012345", "", http.StatusNotFound},
		{"missing trace", http.MethodPost, "/api/events/abcdef012345", "{}", http.StatusNotFound},
		{"invalid trace id", http.MethodPost, "/api/events/%2e%2e%2fother", "{}", http.StatusNotFound},
		{"invalid curve id", http.MethodPost, "/api/curve/invalid", "", http.StatusNotFound},
		{"malformed JSON", http.MethodPost, "/api/run", "{", http.StatusBadRequest},
		{"extra field", http.MethodPost, "/api/run", `{"path":"data.csv"}`, http.StatusBadRequest},
		{"two values", http.MethodPost, "/api/run", controlRun + " {}", http.StatusBadRequest},
		{"oversize", http.MethodPost, "/api/run", strings.Repeat(" ", 8193) + controlRun, http.StatusBadRequest},
		{"invalid source", http.MethodPost, "/api/run", strings.Replace(controlRun, controlSource, "../data.csv", 1), http.StatusUnprocessableEntity},
		{"invalid limit", http.MethodPost, "/api/run", strings.Replace(controlRun, `"limit":30`, `"limit":1`, 1), http.StatusUnprocessableEntity},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			want := tt.status

			// Act
			w := webCall(h, tt.method, tt.path, tt.body)

			// Assert
			if w.Code != want {
				t.Errorf("status = %d, want %d: %s", w.Code, want, w.Body)
			}
		})
	}
}

func TestWeb_BusyServerReturnsConflict(t *testing.T) {
	// Arrange
	s := testWebServer(t)
	h := s.handler()
	s.job.Lock()
	defer s.job.Unlock()

	// Act
	w := webCall(h, http.MethodPost, "/api/run", controlRun)

	// Assert
	if w.Code != http.StatusConflict {
		t.Errorf("status = %d, want conflict", w.Code)
	}
}
