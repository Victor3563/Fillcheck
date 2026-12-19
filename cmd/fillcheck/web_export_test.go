package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/runstore"
)

func TestWeb_ExportContainsOnlyPortableResults(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	saved := webJSON[webResult](t, webCall(s.handler(), http.MethodPost, "/api/run", controlRun))
	file := filepath.Join(t.TempDir(), "results.html")
	args := []string{"web", "-out", s.runs, "-export", file}

	// Act
	_, stderr, status := execute(t, args...)
	page, err := os.ReadFile(file)

	// Assert
	if status != exitOK || err != nil {
		t.Fatalf("export failed: %s %v", stderr, err)
	}
	for _, part := range []string{
		"<style>", "window.FillcheckExamples=", saved.ID, "function drawBars()", `"curve":{"times":[`, `"drawdown":[`,
		"function createBook(", `"book":[{`, `"bids":[`, `"asks":[`, `"orders":[`, `"ahead":10`, `"behind":12`,
	} {
		if !strings.Contains(string(page), part) {
			t.Errorf("missing %s", part)
		}
	}
	for _, part := range []string{controlSource, "data_files", `"events":[`, `src="events.js"`, `src="app.js"`, `src="chart.js"`, `src="book.js"`, `href="style.css"`} {
		if strings.Contains(string(page), part) {
			t.Errorf("unexpected %s", part)
		}
	}
	if _, _, code := execute(t, args...); code == exitOK {
		t.Error("overwrote a file")
	}
}

func TestWeb_ExportEventsOnlyForSelectedRun(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	h := s.handler()
	first := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", strings.Replace(controlRun, "maker", "taker", 1)))
	file := filepath.Join(t.TempDir(), "steps.html")

	// Act
	_, stderr, code := execute(t, "web", "-out", s.runs, "-export", file, "-events", first.ID)

	// Assert
	if code != exitOK {
		t.Fatal(stderr)
	}
	page := readFile(t, file)
	if strings.Contains(page, controlSource) || strings.Contains(page, "data_files") || strings.Contains(page, `src="events.js"`) {
		t.Fatal("standalone page includes private input details or external assets")
	}
	_, raw, found := strings.Cut(page, "window.FillcheckExamples=")
	if !found {
		t.Fatal("no embedded results")
	}
	var response struct {
		Runs []struct {
			ID     string
			Events []struct{ Type string }
		}
	}
	if err := json.NewDecoder(strings.NewReader(raw)).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if len(response.Runs) != 2 {
		t.Fatalf("got %d saved runs, want two", len(response.Runs))
	}
	count := 0
	for _, run := range response.Runs {
		if run.ID == first.ID {
			count++
			if len(run.Events) != 6 || run.Events[2].Type != "cancellation" || run.Events[4].Type != "execution" {
				t.Errorf("selected run events = %+v, want the six control steps", run.Events)
			}
		} else if run.Events != nil {
			t.Error("included unrequested events")
		}
	}
	if count != 1 {
		t.Errorf("found %d selected tests in exported data, want 1", count)
	}
}

func TestWeb_RejectsInvalidEventExport(t *testing.T) {
	s := controlWebServer(t)
	webJSON[webResult](t, webCall(s.handler(), http.MethodPost, "/api/run", controlRun))
	for _, id := range []string{"abcdef012345", "../missing"} {
		t.Run(id, func(t *testing.T) {
			// Arrange
			file := filepath.Join(t.TempDir(), "steps.html")

			// Act
			_, _, status := execute(t, "web", "-out", s.runs, "-export", file, "-events", id)

			// Assert
			if _, err := os.Stat(file); status == exitOK || !os.IsNotExist(err) {
				t.Errorf("unexpected export for %q, status %d, stat error %v", id, status, err)
			}
		})
	}
}

func TestWeb_ExportEventsFromOlderRunDoesNotRewriteHistory(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	run := webJSON[webResult](t, webCall(s.handler(), http.MethodPost, "/api/run", controlRun))
	dir := filepath.Join(s.runs, run.ID)
	file := filepath.Join(t.TempDir(), "steps.html")
	for _, name := range []string{runstore.BookFile, runstore.CurveFile} {
		if err := os.Rename(filepath.Join(dir, name), filepath.Join(dir, name+".bak")); err != nil {
			t.Fatal(err)
		}
	}

	// Act
	_, stderr, code := execute(t, "web", "-out", s.runs, "-export", file, "-events", run.ID)

	// Assert
	if code != exitOK {
		t.Fatal(stderr)
	}
	page := readFile(t, file)
	for _, field := range []string{`"curve":{"times":[`, `"book":[{`, `"events":[{`} {
		if !strings.Contains(page, field) {
			t.Errorf("missing %s in legacy event export", field)
		}
	}
	for _, name := range []string{runstore.BookFile, runstore.CurveFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("export modified %s in run directory", name)
		}
	}
}

func TestWeb_EventsRequireExport(t *testing.T) {
	// Arrange
	args := []string{"web", "-events", "abcdef012345"}

	// Act
	_, _, status := execute(t, args...)

	// Assert
	if status != exitUsage {
		t.Errorf("status = %d, want usage error", status)
	}
}
