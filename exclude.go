package yeth

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// ExcludePattern is a parsed yeth.toml exclude entry. The zero value matches
// nothing.
//
// An ExcludePattern is either a component glob or a path pattern. A component
// glob such as "node_modules" or "*.log" matches any path component of equal
// name; a path pattern such as "src/generated", ".env", or "../shared/README.md"
// matches an exact relative path and everything beneath it.
type ExcludePattern struct {
	glob   string // component glob, matched per path component
	path   string // slash-normalized relative path pattern
	isPath bool   // true for a path pattern, false for a component glob
}

// ParseExclude parses a single yeth.toml exclude entry relative to appDir.
//
// A pattern with no "/" and no leading "." is a component glob; it is validated
// with path.Match and stored verbatim. A pattern containing "/" or starting with
// "." is a path pattern: it is joined to appDir, cleaned, and stored as the
// slash-normalized path relative to appDir. Patterns that resolve outside appDir
// (for example "../shared/README.md") are allowed and stored as their relative
// path.
func ParseExclude(pattern, appDir string) (ExcludePattern, error) {
	if pattern == "" {
		return ExcludePattern{}, fmt.Errorf("exclude pattern: empty pattern")
	}
	if !strings.Contains(pattern, "/") && !strings.HasPrefix(pattern, ".") {
		if _, err := path.Match(pattern, ""); err != nil {
			return ExcludePattern{}, fmt.Errorf("exclude pattern %q: %w", pattern, err)
		}
		return ExcludePattern{glob: pattern}, nil
	}
	resolved := filepath.Clean(filepath.Join(appDir, pattern))
	rel, err := filepath.Rel(appDir, resolved)
	if err != nil {
		return ExcludePattern{}, fmt.Errorf("exclude pattern %q: %w", pattern, err)
	}
	return ExcludePattern{isPath: true, path: filepath.ToSlash(rel)}, nil
}

// MatchExclude reports whether relPath is excluded by any pattern in excludes.
//
// relPath must be a slash-normalized path relative to the application directory
// that produced the patterns; it is cleaned before matching. Component patterns
// match when any path component equals the glob; path patterns match when
// relPath equals the stored path or lies beneath it. A stored "." matches
// everything. Absolute relPaths never match.
func MatchExclude(relPath string, excludes []ExcludePattern) bool {
	relPath = path.Clean(relPath)
	if strings.HasPrefix(relPath, "/") {
		return false
	}
	for _, p := range excludes {
		if p.isPath {
			if p.path == "." {
				return true
			}
			if relPath == p.path || strings.HasPrefix(relPath, p.path+"/") {
				return true
			}
		} else {
			for _, comp := range strings.Split(relPath, "/") {
				// Synthetic components produced by cleaning ("", ".", "..")
				// are not real path entries and must not match a glob.
				if comp == "" || comp == "." || comp == ".." {
					continue
				}
				if ok, err := path.Match(p.glob, comp); err == nil && ok {
					return true
				}
			}
		}
	}
	return false
}
