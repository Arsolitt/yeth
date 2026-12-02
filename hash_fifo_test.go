//go:build !windows

package yeth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestHashPathNonRegular returns *NotFileOrDirectoryError for a non-regular,
// non-directory path.
func TestHashPathNonRegular(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Skipf("mkfifo unsupported: %v", err)
	}
	defer os.Remove(pipe)

	_, err := HashPath(ctx, pipe, nil)
	var not *NotFileOrDirectoryError
	if !errors.As(err, &not) {
		t.Fatalf("HashPath(non-regular) = %v, want *NotFileOrDirectoryError", err)
	}
}
