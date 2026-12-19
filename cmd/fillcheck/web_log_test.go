package main

import (
	"bytes"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebLog_DisabledByDefault(t *testing.T) {
	// Arrange
	t.Setenv("FILLCHECK_DEMO_LOG", "")
	var out bytes.Buffer
	audit, err := openWebLog(&out)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.close()
	s := controlWebServer(t)
	s.audit = audit

	// Act
	run := webJSON[webResult](t, webCall(s.handler(), http.MethodPost, "/api/run", controlRun))

	// Assert
	if run.ID == "" || out.Len() != 0 {
		t.Fatalf("run %q produced unexpected output %q", run.ID, out.String())
	}
}

func TestWebLog_RoutesHideRequestDataAndPreserveResponses(t *testing.T) {
	// Arrange
	t.Setenv("FILLCHECK_DEMO_LOG", "-")
	var out bytes.Buffer
	audit, err := openWebLog(&out)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.close()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/curve/{id}", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "private error", http.StatusNotFound)
	})
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"private":true}`))
	})
	h := audit.handler(mux)

	// Act
	missing := webCall(h, http.MethodPost, "/api/curve/private-id?key=private", "")
	ok := webCall(h, http.MethodGet, "/api/catalog", "")

	// Assert
	if missing.Code != http.StatusNotFound || missing.Body.String() != "private error\n" {
		t.Fatalf("changed error response: %d %q", missing.Code, missing.Body)
	}
	if ok.Code != http.StatusOK || ok.Header().Get("Content-Type") != "application/json" || ok.Body.String() != `{"private":true}` {
		t.Fatalf("changed success response: %d %q", ok.Code, ok.Body)
	}
	if strings.Contains(out.String(), "private") || !strings.Contains(out.String(), "POST /api/curve/{id}  |  404") ||
		!strings.Contains(out.String(), "GET /api/catalog  |  200") {
		t.Errorf("unexpected HTTP log: %s", out.String())
	}
}

func TestWebLog_RunAndReplay(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	path := filepath.Join(t.TempDir(), "demo.log")
	writeFile(t, path, "earlier\n")
	t.Setenv("FILLCHECK_DEMO_LOG", path)
	var out bytes.Buffer
	audit, err := openWebLog(&out)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(audit.close)
	s.audit = audit
	h := s.handler()

	// Act
	run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	book := webCall(h, http.MethodPost, "/api/book/"+run.ID, "")
	events := webCall(h, http.MethodPost, "/api/events/"+run.ID, "{}")
	replay := webJSON[map[string]bool](t, webCall(h, http.MethodPost, "/api/replay/"+run.ID, ""))
	bad := webCall(h, http.MethodPost, "/api/run", `{"secret":"not-for-logs"}`)

	// Assert
	if book.Code != http.StatusOK {
		t.Fatalf("unexpected book status %d", book.Code)
	}
	if events.Code != http.StatusOK {
		t.Fatalf("unexpected events status %d", events.Code)
	}
	if !replay["identical"] || bad.Code != http.StatusBadRequest {
		t.Fatalf("unexpected replay %v or bad request status %d", replay, bad.Code)
	}
	got := out.String()
	if file := readFile(t, path); file != "earlier\n"+got {
		t.Errorf("file and console differ: %q, %q", file, got)
	}
	for _, want := range []string{
		"POST /api/run  |  200", "maker", "size 10", "limit 30", "fee 0.0010", "slippage 1", run.ID,
		"eventprice", "slippage", "levelvolume", "tradequeue", "l3queue", "0.0320", "-0.1200",
		"POST /api/book/{id}  |  200", "POST /api/events/{id}  |  200", "POST /api/replay/{id}  |  200", "identical = true", "POST /api/run  |  400",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, private := range []string{controlSource, s.data, s.runs, "not-for-logs"} {
		if strings.Contains(got, private) {
			t.Errorf("private data %q leaked to log", private)
		}
	}
}

func TestOpenWebLog_UnwritablePath(t *testing.T) {
	// Arrange
	t.Setenv("FILLCHECK_DEMO_LOG", t.TempDir())

	// Act
	audit, err := openWebLog(&bytes.Buffer{})
	defer audit.close()

	// Assert
	if err == nil {
		t.Error("opening a directory as a log file should fail")
	}
}
