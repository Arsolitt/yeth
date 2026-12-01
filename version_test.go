package yeth

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionRoundTrip(t *testing.T) {
	dir := t.TempDir()

	full := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := WriteVersion(dir, full); err != nil {
		t.Fatalf("WriteVersion: %v", err)
	}
	got, err := ReadVersion(dir)
	if err != nil {
		t.Fatalf("ReadVersion: %v", err)
	}
	if got != full {
		t.Fatalf("round-trip full: got %q want %q", got, full)
	}

	short := "deadbeef"
	if err := WriteVersion(dir, short); err != nil {
		t.Fatalf("WriteVersion short: %v", err)
	}
	got, err = ReadVersion(dir)
	if err != nil {
		t.Fatalf("ReadVersion short: %v", err)
	}
	if got != short {
		t.Fatalf("round-trip short: got %q want %q", got, short)
	}
}

func TestVersionFileHasNoTrailingNewline(t *testing.T) {
	dir := t.TempDir()
	hash := "abcdef0123456789"
	if err := WriteVersion(dir, hash); err != nil {
		t.Fatalf("WriteVersion: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, VersionFileName))
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(data) != hash {
		t.Fatalf("file bytes = %q, want %q", data, hash)
	}
	if strings.HasSuffix(string(data), "\n") {
		t.Fatalf("file must not end with a newline: %q", data)
	}
}

func TestVersionOverwriteNoStaleSuffix(t *testing.T) {
	dir := t.TempDir()
	long := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	short := "abcd"
	if err := WriteVersion(dir, long); err != nil {
		t.Fatalf("WriteVersion long: %v", err)
	}
	if err := WriteVersion(dir, short); err != nil {
		t.Fatalf("WriteVersion short: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, VersionFileName))
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(data) != short {
		t.Fatalf("after overwrite file bytes = %q, want %q", data, short)
	}
}

func TestReadVersionToleratesTrailingNewline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, VersionFileName)
	if err := os.WriteFile(path, []byte("abcdef0123456789\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	got, err := ReadVersion(dir)
	if err != nil {
		t.Fatalf("ReadVersion: %v", err)
	}
	if got != "abcdef0123456789" {
		t.Fatalf("ReadVersion = %q, want %q", got, "abcdef0123456789")
	}
}

func TestReadVersionEmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, VersionFileName)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	got, err := ReadVersion(dir)
	if err != nil {
		t.Fatalf("ReadVersion: %v", err)
	}
	if got != "" {
		t.Fatalf("ReadVersion = %q, want empty", got)
	}
}

func TestReadVersionMissing(t *testing.T) {
	dir := t.TempDir()
	_, err := ReadVersion(dir)
	if err == nil {
		t.Fatal("expected error reading a missing version file")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want errors wrapping fs.ErrNotExist", err)
	}
}

func TestWriteVersionMissingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "does-not-exist")
	err := WriteVersion(dir, "abcdef")
	if err == nil {
		t.Fatal("expected error writing to a missing directory")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want errors wrapping fs.ErrNotExist", err)
	}
}

func TestShortHash(t *testing.T) {
	const hash = "0123456789abcdef" // length 16
	cases := []struct {
		name string
		n    int
		want string
	}{
		{"zero", 0, hash},
		{"negative", -3, hash},
		{"five", 5, "01234"},
		{"mid", 8, "01234567"},
		{"exactly len", 16, hash},
		{"greater", 100, hash},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShortHash(hash, tc.n); got != tc.want {
				t.Fatalf("ShortHash(%q, %d) = %q, want %q", hash, tc.n, got, tc.want)
			}
		})
	}
}

func TestVersionFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mode/rename semantics differ on Windows")
	}
	dir := t.TempDir()
	if err := WriteVersion(dir, "abcdef"); err != nil {
		t.Fatalf("WriteVersion: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, VersionFileName))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %o, want 644", info.Mode().Perm())
	}
}

func TestWriteVersionNoTempLeftBehind(t *testing.T) {
	dir := t.TempDir()
	if err := WriteVersion(dir, "abcdef"); err != nil {
		t.Fatalf("WriteVersion: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".yeth.version-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}
