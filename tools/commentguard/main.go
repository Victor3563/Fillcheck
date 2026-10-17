// Command commentguard reports comments inside function bodies of non-test Go files.
//
// Usage: commentguard [path ...], where a path is a .go file or a directory walked recursively.
// Exit status is 1 when findings exist and 2 on usage or I/O errors.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const (
	exitFindings = 1
	exitError    = 2
)

var skippedDirs = []string{".git", "vendor", "testdata", "node_modules"}

func main() {
	paths := os.Args[1:]
	if len(paths) == 0 {
		paths = []string{"."}
	}

	findings, err := checkPaths(paths)
	if err != nil {
		fmt.Fprintln(os.Stderr, "commentguard:", err)
		os.Exit(exitError)
	}
	for _, f := range findings {
		fmt.Fprintln(os.Stderr, f)
	}
	if len(findings) > 0 {
		os.Exit(exitFindings)
	}
}

func checkPaths(paths []string) ([]Finding, error) {
	var all []Finding
	for _, root := range paths {
		files, err := goFiles(root)
		if err != nil {
			return nil, err
		}
		for _, name := range files {
			found, err := checkFile(name)
			if err != nil {
				return nil, err
			}
			all = append(all, found...)
		}
	}
	return all, nil
}

func checkFile(name string) ([]Finding, error) {
	src, err := os.ReadFile(name) //nolint:gosec // paths come from the developer's own command line
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return Check(name, src)
}

func goFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != root && slices.Contains(skippedDirs, d.Name()) {
			return filepath.SkipDir
		}
		if !d.IsDir() && IsChecked(path) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	return files, nil
}
