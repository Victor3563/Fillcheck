package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRun_Version_PrintsVersion(t *testing.T) {
	// Arrange
	var stdout, stderr bytes.Buffer

	// Act
	code := run(context.Background(), []string{"version"}, &stdout, &stderr)

	// Assert
	if code != exitOK {
		t.Errorf("run(version) = %d, want %d", code, exitOK)
	}
	if got := strings.TrimSpace(stdout.String()); got != version {
		t.Errorf("stdout = %q, want %q", got, version)
	}
}

func TestRun_UnknownCommand_ReturnsUsageError(t *testing.T) {
	// Arrange
	var stdout, stderr bytes.Buffer

	// Act
	code := run(context.Background(), []string{"bogus"}, &stdout, &stderr)

	// Assert
	if code != exitUsage {
		t.Errorf("run(bogus) = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(stderr.String(), `unknown command "bogus"`) {
		t.Errorf("stderr = %q, want unknown command message", stderr.String())
	}
}

func TestRun_NoArgs_ReturnsUsageError(t *testing.T) {
	// Arrange
	var stdout, stderr bytes.Buffer

	// Act
	code := run(context.Background(), nil, &stdout, &stderr)

	// Assert
	if code != exitUsage {
		t.Errorf("run() = %d, want %d", code, exitUsage)
	}
}
