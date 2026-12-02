package yeth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
)

// HashVersion is the current hashing algorithm version.
const HashVersion = 2

// hashPrefix is the domain separator prepended to every directory digest. It
// binds the digest to the algorithm version.
var hashPrefix = []byte(fmt.Sprintf("yeth/v%d\n", HashVersion))

// hashBuffer is the streaming buffer size used while digesting files. Files are
// never read whole.
const hashBuffer = 32 * 1024 // 32 KiB

// hashFileDigest stats path, requires a regular file, and streams its content
// with a 32 KiB buffer, returning the raw SHA-256 digest and the number of
// bytes read. The context is checked while reading.
//
// The returned digest is the raw 32 bytes; callers that need a string must
// hex-encode it.
func hashFileDigest(ctx context.Context, path string) (sum [sha256.Size]byte, n int64, err error) {
	return hashFileDigestBuf(ctx, path, make([]byte, hashBuffer))
}

// hashFileDigestBuf is hashFileDigest with a caller-supplied read buffer of
// hashBuffer bytes, so a worker goroutine can reuse one buffer across files.
func hashFileDigestBuf(ctx context.Context, path string, buf []byte) (sum [sha256.Size]byte, n int64, err error) {
	if err := ctx.Err(); err != nil {
		return sum, 0, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return sum, 0, err
	}
	if !info.Mode().IsRegular() {
		return sum, 0, fmt.Errorf("%q is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return sum, 0, err
	}
	defer f.Close()

	h := sha256.New()
	for {
		if err := ctx.Err(); err != nil {
			return sum, n, err
		}
		nr, rerr := f.Read(buf)
		if nr > 0 {
			n += int64(nr)
			if _, werr := h.Write(buf[:nr]); werr != nil {
				return sum, n, werr
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return sum, n, rerr
		}
	}
	out := h.Sum(nil)
	for i := range out {
		sum[i] = out[i]
	}
	return sum, n, nil
}

// hashDirCounted hashes the directory root and returns its raw 32-byte digest
// along with the number of regular files hashed and the number of bytes read.
//
// matchRoot is the directory against which exclude-relative paths are computed;
// when empty it defaults to root. workers <= 0 means runtime.GOMAXPROCS(0);
// workers == 1 forces sequential hashing. Both paths are cleaned defensively.
//
// The returned digest is the raw 32 bytes; callers that need a string must
// hex-encode it.
func hashDirCounted(ctx context.Context, root, matchRoot string, excludes []ExcludePattern, workers int) (sum [sha256.Size]byte, files int, nbytes int64, err error) {
	root = filepath.Clean(root)
	if matchRoot == "" {
		matchRoot = root
	} else {
		matchRoot = filepath.Clean(matchRoot)
	}
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}

	// A job records a regular file to hash together with its hash-relative
	// path (relative to root, used in the digest).
	type job struct {
		hashRel string
		abs     string
	}
	jobs := make([]job, 0, 64)

	walkFn := func(path string, d fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err != nil {
			if path == root {
				return fmt.Errorf("hash %s: %w", root, err)
			}
			return fmt.Errorf("%s: %w", path, err)
		}
		// filepath.WalkDir visits the root itself; never match or hash it.
		if path == root {
			return nil
		}
		name := d.Name()

		// Always ignore .git, whether a file or a directory (pruned).
		if name == ".git" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		// Skip symlinks and all other non-regular, non-directory entries;
		// never follow symlinks.
		if !d.Type().IsRegular() && !d.Type().IsDir() {
			return nil
		}
		// Always ignore these regular files.
		if d.Type().IsRegular() && (name == ".DS_Store" || name == "yeth.version") {
			return nil
		}

		// Exclusions are matched against matchRoot, not root.
		matchRel, err := filepath.Rel(matchRoot, path)
		if err != nil {
			return fmt.Errorf("compute exclude path for %s: %w", path, err)
		}
		if MatchExclude(filepath.ToSlash(matchRel), excludes) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		if !d.Type().IsRegular() {
			return nil // a directory: keep walking, do not record
		}

		hashRel, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("compute hash path for %s: %w", path, err)
		}
		jobs = append(jobs, job{hashRel: filepath.ToSlash(hashRel), abs: path})
		return nil
	}

	if err := filepath.WalkDir(root, walkFn); err != nil {
		return sum, 0, 0, err
	}

	if err := ctx.Err(); err != nil {
		return sum, 0, 0, err
	}

	// Sort records bytewise by hash-relative path.
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].hashRel < jobs[j].hashRel
	})

	results := make([][sha256.Size]byte, len(jobs))
	var (
		hashErr error
		nb      int64
	)

	if workers == 1 {
		buf := make([]byte, hashBuffer)
		for i := range jobs {
			s, n, err := hashFileDigestBuf(ctx, jobs[i].abs, buf)
			if err != nil {
				return sum, 0, nb, err
			}
			results[i] = s
			nb += n
		}
	} else if len(jobs) > 0 {
		scheduled := 0
		var mu sync.Mutex
		var wg sync.WaitGroup
		worker := func() {
			defer wg.Done()
			buf := make([]byte, hashBuffer)
			for {
				mu.Lock()
				if hashErr != nil || scheduled >= len(jobs) {
					mu.Unlock()
					return
				}
				idx := scheduled
				scheduled++
				abs := jobs[idx].abs
				mu.Unlock()

				s, n, err := hashFileDigestBuf(ctx, abs, buf)
				if err != nil {
					mu.Lock()
					if hashErr == nil {
						hashErr = err
					}
					nb += n
					mu.Unlock()
					return
				}
				mu.Lock()
				results[idx] = s
				nb += n
				mu.Unlock()
			}
		}
		for range workers {
			wg.Add(1)
			go worker()
		}
		wg.Wait()
	}

	if hashErr != nil {
		return sum, 0, nb, hashErr
	}

	// An empty directory (or one whose files were all skipped/excluded) hashes
	// to SHA256("").
	if len(jobs) == 0 {
		return sha256.Sum256(nil), 0, 0, nil
	}

	h := sha256.New()
	for i := range jobs {
		h.Write([]byte(jobs[i].hashRel))
		h.Write([]byte{0x00})
		h.Write(results[i][:])
	}
	out := h.Sum(nil)
	for i := range out {
		sum[i] = out[i]
	}
	return sum, len(jobs), nb, nil
}

// HashFile returns the lowercase 64-character hex SHA-256 of the regular file
// at path.
func HashFile(ctx context.Context, path string) (string, error) {
	sum, _, err := hashFileDigest(ctx, path)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sum[:]), nil
}

// HashDir returns the lowercase 64-character hex digest of the directory root,
// applying excludes. root must be an existing directory.
func HashDir(ctx context.Context, root string, excludes []ExcludePattern) (string, error) {
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return "", &NotDirectoryError{Path: root}
	}
	sum, _, _, err := hashDirCounted(ctx, root, "", excludes, 0)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sum[:]), nil
}

// HashPath returns the lowercase 64-character hex digest of path: a file hash
// for a regular file, a directory hash for a directory, and otherwise a
// *NotFileOrDirectoryError.
func HashPath(ctx context.Context, path string, excludes []ExcludePattern) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
		return "", &NotFileOrDirectoryError{Path: path}
	}
	if info.IsDir() {
		sum, _, _, err := hashDirCounted(ctx, path, "", excludes, 0)
		if err != nil {
			return "", err
		}
		return hex.EncodeToString(sum[:]), nil
	}
	sum, _, err := hashFileDigest(ctx, path)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sum[:]), nil
}
