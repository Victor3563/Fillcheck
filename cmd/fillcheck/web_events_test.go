package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/app"
)

func TestWeb_EventStepsFromArchivedData_TC08(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	h := s.handler()
	run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	if err := os.Rename(s.data, s.data+"-offline"); err != nil {
		t.Fatal(err)
	}

	// Act
	page := webJSON[app.TracePage](t, webCall(h, http.MethodPost, "/api/events/"+run.ID, `{"index":1,"kind":"advance","direction":1,"order":1}`))

	// Assert
	if !page.Found || page.Total != 6 || page.Index != 2 || page.Start != 0 || len(page.Steps) != 6 {
		t.Fatalf("unexpected page: %+v", page)
	}
	step := page.Steps[2]
	if step.Type != "cancellation" || step.Qty != 4 || step.ID != 1 || step.Frame.Time != 34_200_200_000_000 {
		t.Fatalf("unexpected partial cancellation: %+v", step)
	}
	if len(step.Changes) == 0 || step.Changes[0].Before != 10 || step.Changes[0].After != 6 {
		t.Errorf("advancement = %+v, want 10 → 6", step.Changes)
	}
}

func TestWeb_EventSearchBetweenRuns(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	h := s.handler()
	maker := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	taker := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", strings.Replace(controlRun, "maker", "taker", 1)))
	query := func(id, raw string) app.TracePage {
		return webJSON[app.TracePage](t, webCall(h, http.MethodPost, "/api/events/"+id, raw))
	}
	find := `{"index":6,"kind":"fill","direction":-1}`
	query(maker.ID, find)

	// Act
	miss := query(taker.ID, `{"index":-1,"kind":"advance","direction":1}`)
	hit := query(maker.ID, find)
	byTime := query(maker.ID, `{"time":34200250000000}`)

	// Assert
	if miss.Found || !hit.Found || hit.Index != 4 || byTime.Index != 2 {
		t.Fatalf("wrong search across runs: taker found %t, maker fill %d, time %d", miss.Found, hit.Index, byTime.Index)
	}
	if got := hit.Steps[hit.Index-hit.Start].Frame; got.Position != 8 || got.Fills != 1 {
		t.Errorf("partial fill = %+v, want 8 shares in one fill", got)
	}
}

func TestWeb_RejectsInvalidEventQueries(t *testing.T) {
	s := controlWebServer(t)
	h := s.handler()
	run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	for _, tt := range []struct{ name, body string }{
		{"missing object", ""},
		{"null", "null"},
		{"unknown field", `{"file":"foo"}`},
		{"two values", "{} {}"},
		{"too large", strings.Repeat(" ", 8193) + "{}"},
		{"unknown kind", `{"kind":"typo"}`},
		{"bad direction", `{"direction":2}`},
		{"negative order", `{"order":-4}`},
		{"negative time", `{"time":-1}`},
		{"invalid index", `{"index":99}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			path := "/api/events/" + run.ID

			// Act
			res := webCall(h, http.MethodPost, path, tt.body)

			// Assert
			if res.Code != http.StatusBadRequest {
				t.Errorf("HTTP %d, want 400: %s", res.Code, res.Body)
			}
		})
	}
}

func TestWeb_EventStepsRejectChangedSource(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	h := s.handler()
	run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	appendLine(t, filepath.Join(s.data, controlSource), "34200.6,3,3,20,1000100,-1\n")

	// Act
	res := webCall(h, http.MethodPost, "/api/events/"+run.ID, "{}")

	// Assert
	if res.Code != http.StatusUnprocessableEntity {
		t.Errorf("changed input returned HTTP %d, want 422", res.Code)
	}
}

func TestWeb_EventStepsRejectBusyServer(t *testing.T) {
	// Arrange
	s := controlWebServer(t)
	h := s.handler()
	run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
	s.job.Lock()
	defer s.job.Unlock()

	// Act
	res := webCall(h, http.MethodPost, "/api/events/"+run.ID, "{}")

	// Assert
	if res.Code != http.StatusConflict {
		t.Errorf("busy server returned HTTP %d, want 409", res.Code)
	}
}
