package yeth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

// vector fixtures mirror testdata/vectors.json. Paths are relative to the
// package directory.
type fileVector struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
}

type dirVector struct {
	Path     string   `json:"path"`
	Excludes []string `json:"excludes"`
	Hash     string   `json:"hash"`
}

type matchRootVector struct {
	Root      string   `json:"root"`
	MatchRoot string   `json:"matchRoot"`
	Excludes  []string `json:"excludes"`
	Hash      string   `json:"hash"`
}

type vectorsFile struct {
	Files     []fileVector     `json:"files"`
	Dirs      []dirVector      `json:"dirs"`
	MatchRoot *matchRootVector `json:"matchRoot"`
}

func loadVectors(t *testing.T) vectorsFile {
	t.Helper()
	data, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors.json: %v", err)
	}
	var vf vectorsFile
	if err := json.Unmarshal(data, &vf); err != nil {
		t.Fatalf("parse vectors.json: %v", err)
	}
	return vf
}

func parseExcludes(t *testing.T, appDir string, patterns []string) []ExcludePattern {
	t.Helper()
	var excludes []ExcludePattern
	for _, p := range patterns {
		ep, err := ParseExclude(p, appDir)
		if err != nil {
			t.Fatalf("ParseExclude(%q): %v", p, err)
		}
		excludes = append(excludes, ep)
	}
	return excludes
}

// TestVectors recomputes every frozen hash and fails on any mismatch.
func TestVectors(t *testing.T) {
	ctx := context.Background()
	vf := loadVectors(t)

	for _, fv := range vf.Files {
		got, err := HashFile(ctx, fv.Path)
		if err != nil {
			t.Errorf("HashFile(%s): %v", fv.Path, err)
			continue
		}
		if got != fv.Hash {
			t.Errorf("HashFile(%s) = %s, want %s", fv.Path, got, fv.Hash)
		}
	}

	for _, dv := range vf.Dirs {
		got, err := HashDir(ctx, dv.Path, parseExcludes(t, dv.Path, dv.Excludes))
		if err != nil {
			t.Errorf("HashDir(%s): %v", dv.Path, err)
			continue
		}
		if got != dv.Hash {
			t.Errorf("HashDir(%s) = %s, want %s", dv.Path, got, dv.Hash)
		}
	}

	if vf.MatchRoot == nil {
		t.Fatal("vectors.json: missing matchRoot entry")
	}
	mr := vf.MatchRoot
	excludes := parseExcludes(t, mr.MatchRoot, mr.Excludes)
	for _, workers := range []int{1, 3, runtime.GOMAXPROCS(0)} {
		sum, _, _, err := hashDirCounted(ctx, mr.Root, mr.MatchRoot, excludes, workers)
		if err != nil {
			t.Errorf("hashDirCounted(workers=%d): %v", workers, err)
			continue
		}
		if hex.EncodeToString(sum[:]) != mr.Hash {
			t.Errorf("matchRoot workers=%d = %s, want %s", workers, hex.EncodeToString(sum[:]), mr.Hash)
		}
	}
}

// TestWorkerDeterminism checks hashDirCounted yields the same digest for
// sequential, small, and GOMAXPROCS worker counts.
func TestWorkerDeterminism(t *testing.T) {
	ctx := context.Background()
	root := "testdata/hash/dirs/nested"

	var first [sha256.Size]byte
	for i, workers := range []int{1, 3, runtime.GOMAXPROCS(0)} {
		sum, _, _, err := hashDirCounted(ctx, root, "", nil, workers)
		if err != nil {
			t.Fatalf("workers=%d: %v", workers, err)
		}
		if i == 0 {
			first = sum
			continue
		}
		if sum != first {
			t.Fatalf("workers=%d digest differs from workers=1", workers)
		}
	}
}

// TestModifyChangesDigest checks that changing file content changes the digest.
func TestModifyChangesDigest(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := HashDir(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := HashDir(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("digest did not change after modifying file content")
	}
}

// TestRenameChangesDigest checks that renaming a file with unchanged content
// changes the digest (the path enters the digest).
func TestRenameChangesDigest(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	keep := []byte("same content\n")
	a := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(a, keep, 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := HashDir(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(dir, "b.txt")
	if err := os.Rename(a, b); err != nil {
		t.Fatal(err)
	}
	second, err := HashDir(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("digest did not change after renaming a file with unchanged content")
	}
}

// TestHashPathMissing returns *NotFileOrDirectoryError for a missing path.
func TestHashPathMissing(t *testing.T) {
	ctx := context.Background()
	_, err := HashPath(ctx, filepath.Join(t.TempDir(), "nope"), nil)
	var not *NotFileOrDirectoryError
	if !errors.As(err, &not) {
		t.Fatalf("HashPath(missing) = %v, want *NotFileOrDirectoryError", err)
	}
}

// TestHashPathNonRegular returns *NotFileOrDirectoryError for a non-regular,
// non-directory path.
func TestHashPathNonRegular(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
		t.Skipf("mkfifo unsupported: %v", err)
	}
	defer os.Remove(filepath.Join(dir, "pipe"))

	_, err := HashPath(ctx, filepath.Join(dir, "pipe"), nil)
	var not *NotFileOrDirectoryError
	if !errors.As(err, &not) {
		t.Fatalf("HashPath(non-regular) = %v, want *NotFileOrDirectoryError", err)
	}
}

// TestHashDirMissing returns *NotDirectoryError for a missing path.
func TestHashDirMissing(t *testing.T) {
	ctx := context.Background()
	_, err := HashDir(ctx, filepath.Join(t.TempDir(), "nope"), nil)
	var not *NotDirectoryError
	if !errors.As(err, &not) {
		t.Fatalf("HashDir(missing) = %v, want *NotDirectoryError", err)
	}
}

// TestContextCancellation returns a context error.
func TestContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := HashDir(ctx, "testdata/hash/dirs/basic", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("HashDir(cancelled ctx) = %v, want context.Canceled", err)
	}
}

// TestHashFileHexFormat checks HashFile returns 64 lowercase hex characters.
func TestHashFileHexFormat(t *testing.T) {
	ctx := context.Background()
	got, err := HashFile(ctx, "testdata/hash/files/basic.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 64 {
		t.Fatalf("HashFile length = %d, want 64", len(got))
	}
	for _, r := range got {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			t.Fatalf("HashFile produced non-lowercase-hex character %q", r)
		}
	}
}

// TestEmptyDirectoryHash checks a truly empty directory hashes to SHA256("").
func TestEmptyDirectoryHash(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	got, err := HashDir(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	empty := sha256.Sum256(nil)
	want := hex.EncodeToString(empty[:])
	if got != want {
		t.Fatalf("empty dir hash = %s, want %s", got, want)
	}
}

// TestIgnoredEntriesSkippedAtRuntime creates .git and a symlink in a temp dir
// and verifies neither enters the digest.
func TestIgnoredEntriesSkippedAtRuntime(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	data := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(data, []byte("d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// .git directory with a file inside.
	gitDir := filepath.Join(dir, ".git")
	if err := os.Mkdir(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Symlink to a real file; must not be followed.
	if err := os.Symlink(data, filepath.Join(dir, "link.txt")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	got, err := HashDir(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Expected: only data.txt contributes.
	want, err := HashFile(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if got == want {
		t.Fatal("digest should not equal the single-file hash when .git/symlink are present")
	}
	// The digest equals hashing a temp dir that contains only data.txt.
	clean := t.TempDir()
	if err := os.WriteFile(filepath.Join(clean, "data.txt"), []byte("d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantClean, err := HashDir(ctx, clean, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != wantClean {
		t.Fatalf("digest with .git/symlink present = %s, want %s", got, wantClean)
	}
}

// TestSymlinkTopLevelTypedErrors checks that a symlink at the entry point is
// not followed: HashPath returns *NotFileOrDirectoryError and HashDir returns
// *NotDirectoryError, consistent with the never-follow-symlinks rule.
func TestSymlinkTopLevelTypedErrors(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("data\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileLink := filepath.Join(dir, "link-to-file")
	dirLink := filepath.Join(dir, "link-to-dir")
	if err := os.Symlink(target, fileLink); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if err := os.Symlink(dir, dirLink); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	_, err := HashPath(ctx, fileLink, nil)
	var notFile *NotFileOrDirectoryError
	if !errors.As(err, &notFile) {
		t.Fatalf("HashPath(symlink->file) = %v, want *NotFileOrDirectoryError", err)
	}

	_, err = HashDir(ctx, dirLink, nil)
	var notDir *NotDirectoryError
	if !errors.As(err, &notDir) {
		t.Fatalf("HashDir(symlink->dir) = %v, want *NotDirectoryError", err)
	}
}

func TestHashDirCountedContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	root := t.TempDir()
	if _, _, _, err := hashDirCounted(ctx, root, "", nil, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("hashDirCounted(cancelled ctx) = %v, want context.Canceled", err)
	}
}
