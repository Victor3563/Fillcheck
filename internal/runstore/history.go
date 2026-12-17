package runstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var ErrDataChanged = errors.New("data file changed since the saved test")

func (d DataFile) archivePath(root string) (string, error) {
	if len(d.SHA256) != sha256.Size*2 {
		return "", fmt.Errorf("%w: invalid SHA-256 for %s", ErrManifest, d.Role)
	}
	if _, err := hex.DecodeString(d.SHA256); err != nil {
		return "", fmt.Errorf("%w: invalid SHA-256 for %s", ErrManifest, d.Role)
	}
	return filepath.Join(root, ".data", d.SHA256+".csv"), nil
}

func (d DataFile) verify(path string) error {
	got, err := HashFile(d.Role, path)
	if err != nil {
		return err
	}
	if got.SHA256 != d.SHA256 || got.Bytes != d.Bytes {
		return fmt.Errorf("%w: %s", ErrDataChanged, path)
	}
	return nil
}

// Archive stores one independent copy per digest and returns the input path used for execution.
// The temporary copy must match the source fingerprint before it becomes visible to other runs.
func (d DataFile) Archive(root string) (string, error) {
	path, err := d.archivePath(root)
	if err != nil {
		return "", err
	}
	if err := d.verify(path); !errors.Is(err, os.ErrNotExist) {
		return path, err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create data archive: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".input-*")
	if err != nil {
		return "", fmt.Errorf("create archived copy: %w", err)
	}
	defer os.Remove(tmp.Name())
	copyErr := d.copyTo(tmp)
	closeErr := tmp.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", fmt.Errorf("archive %s: %w", d.Path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		if verifyErr := d.verify(path); verifyErr != nil {
			return "", fmt.Errorf("publish archived copy: %w", err)
		}
	}
	return path, nil
}

func (d DataFile) copyTo(dst io.Writer) error {
	src, err := os.Open(d.Path)
	if err != nil {
		return err
	}
	defer src.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hash), src)
	if err != nil {
		return err
	}
	if n != d.Bytes || hex.EncodeToString(hash.Sum(nil)) != d.SHA256 {
		return ErrDataChanged
	}
	return nil
}

// ReplayPath verifies both copies when present. A missing original is recoverable from the
// archive, while pre-archive runs can still use their original files.
func (d DataFile) ReplayPath(root string) (string, error) {
	path, err := d.archivePath(root)
	if err != nil {
		return "", err
	}
	originalErr := d.verify(d.Path)
	if originalErr != nil && !errors.Is(originalErr, os.ErrNotExist) {
		return "", originalErr
	}
	if err := d.verify(path); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if originalErr != nil {
			return "", fmt.Errorf("missing original and archived %s: %w", d.Role, originalErr)
		}
		return d.Path, nil
	}
	return path, nil
}
