package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	for _, part := range []string{"<style>", "window.FillcheckExamples=", saved.ID, "function drawBars()"} {
		if !strings.Contains(string(page), part) {
			t.Errorf("missing %s", part)
		}
	}
	for _, part := range []string{controlSource, "data_files", `src="app.js"`, `href="style.css"`} {
		if strings.Contains(string(page), part) {
			t.Errorf("unexpected %s", part)
		}
	}
	if _, _, code := execute(t, args...); code == exitOK {
		t.Error("overwrote a file")
	}
}
