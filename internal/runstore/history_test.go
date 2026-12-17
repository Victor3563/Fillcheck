package runstore_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Victor3563/Fillcheck/internal/runstore"
)

func TestArchive_RefusesChangedSourceBeforePublishing(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	path := filepath.Join(dir, "source.csv")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := runstore.HashFile("message", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("xyz"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err = file.Archive(dir)

	// Assert
	if !errors.Is(err, runstore.ErrDataChanged) {
		t.Errorf("Archive() error = %v, want ErrDataChanged", err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, ".data"))
	if err != nil || len(entries) != 0 {
		t.Errorf("incomplete archive should be empty, got %v, %v", entries, err)
	}
}

func TestReplayPath_RejectsInvalidDigest(t *testing.T) {
	for _, digest := range []string{"", "ff", "../" + strings.Repeat("a", 61)} {
		t.Run(digest, func(t *testing.T) {
			// Arrange
			file := runstore.DataFile{SHA256: digest}

			// Act
			_, err := file.ReplayPath(t.TempDir())

			// Assert
			if !errors.Is(err, runstore.ErrManifest) {
				t.Errorf("ReplayPath() error = %v, want ErrManifest", err)
			}
		})
	}
}
