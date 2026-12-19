package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

func (s *webServer) exportWeb(ctx context.Context, destination, events string, stdout io.Writer) error {
	results, err := s.history()
	if err != nil {
		return err
	}
	if len(results) == 0 {
		return errors.New("no saved tests to export")
	}
	s.exportPlayback(results, stdout)
	if events != "" {
		if err := s.exportEvents(ctx, results, events); err != nil {
			return err
		}
	}
	page, err := standalone(results)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // CLI output path, never overwrites an existing file
	if err != nil {
		return fmt.Errorf("create dashboard: %w", err)
	}
	_, writeErr := f.Write(page)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Exported %d tests to %s\n", len(results), destination)
	return nil
}

func standalone(results []webResult) ([]byte, error) {
	html, err := dashboard.ReadFile("web/index.html")
	if err != nil {
		return nil, err
	}
	css, err := dashboard.ReadFile("web/style.css")
	if err != nil {
		return nil, err
	}
	js, err := dashboard.ReadFile("web/app.js")
	if err != nil {
		return nil, err
	}
	for _, file := range []string{"chart.js", "book.js", "events.js"} {
		src, err := dashboard.ReadFile("web/" + file)
		if err != nil {
			return nil, err
		}
		tag := fmt.Appendf(nil, `<script src="%s"></script>`, file)
		html = bytes.Replace(html, tag, fmt.Appendf(nil, "<script>%s</script>", src), 1)
	}
	data, err := json.Marshal(map[string]any{"runs": results, "version": version})
	if err != nil {
		return nil, err
	}
	html = bytes.Replace(html, []byte(`<link rel="stylesheet" href="style.css">`), fmt.Appendf(nil, "<style>%s</style>", css), 1)
	script := fmt.Appendf(nil, "<script>window.FillcheckExamples=%s;</script>\n<script>%s</script>", data, js)
	return bytes.Replace(html, []byte(`<script src="app.js"></script>`), script, 1), nil
}
