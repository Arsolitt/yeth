package yeth

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// VersionFileName is the name of the file that stores the last computed hash
// next to a yeth.toml. It is written with no trailing newline.
const VersionFileName = "yeth.version"

// ReadVersion reads the hash stored in <dir>/yeth.version. The on-disk format
// is lowercase hex with no newline, but a trailing newline is tolerated. An
// empty file yields an empty string and no error. Failures are wrapped with the
// file path so errors.Is(err, fs.ErrNotExist) works for a missing file.
func ReadVersion(dir string) (string, error) {
	path := filepath.Join(dir, VersionFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return strings.TrimSpace(string(data)), nil
}

// WriteVersion atomically writes hash to <dir>/yeth.version. The file is
// created as a temp file, written with no trailing newline, chmod 0644, and
// renamed into place. The temp file is removed on every error path, and the
// directory is not created. Failures are wrapped with the target path and %w.
func WriteVersion(dir, hash string) error {
	path := filepath.Join(dir, VersionFileName)

	f, err := os.CreateTemp(dir, ".yeth.version-*")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", path, err)
	}
	tmp := f.Name()

	cleanup := false
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()

	if _, err := f.Write([]byte(hash)); err != nil {
		_ = f.Close()
		cleanup = true
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		cleanup = true
		return fmt.Errorf("chmod %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		cleanup = true
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		cleanup = true
		return fmt.Errorf("rename %s: %w", path, err)
	}
	return nil
}

// ShortHash returns the first n bytes of hash. When n is non-positive or at
// least the length of hash, hash is returned unchanged. Byte slicing is
// intentional: hashes are ASCII hex.
func ShortHash(hash string, n int) string {
	if n <= 0 || n >= len(hash) {
		return hash
	}
	return hash[:n]
}
