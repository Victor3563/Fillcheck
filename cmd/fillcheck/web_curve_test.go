package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/runstore"
)

func TestWeb_PlaybackLegacyArchive_TC08(t *testing.T) {
	for _, tt := range []struct {
		name, request, want string
		missing             []string
	}{
		{"existing book", "curve", runstore.CurveFile, []string{runstore.CurveFile}},
		{"existing chart", "book", runstore.BookFile, []string{runstore.BookFile}},
		{"chart first", "curve", runstore.CurveFile, []string{runstore.CurveFile, runstore.BookFile}},
		{"book first", "book", runstore.BookFile, []string{runstore.CurveFile, runstore.BookFile}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := controlWebServer(t)
			h := s.handler()
			run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
			dir := filepath.Join(s.runs, run.ID)
			want := map[string]string{
				runstore.CurveFile: readFile(t, filepath.Join(dir, runstore.CurveFile)),
				runstore.BookFile:  readFile(t, filepath.Join(dir, runstore.BookFile)),
			}
			for _, name := range tt.missing {
				if err := os.Remove(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Rename(s.data, s.data+"-offline"); err != nil {
				t.Fatal(err)
			}

			// Act
			data := webJSON[json.RawMessage](t, webCall(h, http.MethodPost, "/api/"+tt.request+"/"+run.ID, "{}"))

			// Assert
			if string(data) != want[tt.want] {
				t.Fatalf("reconstructed %s differs from the original", tt.want)
			}
			for name, payload := range want {
				if readFile(t, filepath.Join(dir, name)) != payload {
					t.Errorf("the first request did not cache the original %s", name)
				}
			}
		})
	}
}

func TestWeb_PlaybackRefusesDivergentArchive_TC08(t *testing.T) {
	for _, tt := range []struct {
		request, missing, changed string
	}{
		{"curve", runstore.CurveFile, runstore.ResultsFile},
		{"book", runstore.BookFile, runstore.CurveFile},
		{"curve", runstore.CurveFile, runstore.BookFile},
	} {
		t.Run(tt.request+" with divergent "+tt.changed, func(t *testing.T) {
			// Arrange
			s := controlWebServer(t)
			h := s.handler()
			run := webJSON[webResult](t, webCall(h, http.MethodPost, "/api/run", controlRun))
			dir := filepath.Join(s.runs, run.ID)
			path := filepath.Join(dir, tt.missing)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(dir, tt.changed), "{}")

			// Act
			got := webCall(h, http.MethodPost, "/api/"+tt.request+"/"+run.ID, "{}")

			// Assert
			if got.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", got.Code)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("unexpected %s after replay mismatch, stat: %v", tt.missing, err)
			}
		})
	}
}
