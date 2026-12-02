package yeth

import (
	"path/filepath"
	"testing"
)

func TestParseExcludeComponentGlob(t *testing.T) {
	appDir := t.TempDir()

	p, err := ParseExclude("node_modules", appDir)
	if err != nil {
		t.Fatalf("ParseExclude(node_modules): %v", err)
	}
	if p.isPath {
		t.Fatal("node_modules should be a component glob, not a path pattern")
	}
	if !MatchExclude("node_modules", []ExcludePattern{p}) {
		t.Error("node_modules should exclude a path named node_modules")
	}
	if !MatchExclude("app/node_modules/build/index.js", []ExcludePattern{p}) {
		t.Error("node_modules should exclude anywhere in the tree")
	}
	if MatchExclude("app/node_module", []ExcludePattern{p}) {
		t.Error("node_modules must not match node_module (no prefix quirk)")
	}
}

func TestParseExcludeWildcardGlob(t *testing.T) {
	appDir := t.TempDir()
	p, err := ParseExclude("*.log", appDir)
	if err != nil {
		t.Fatalf("ParseExclude(*.log): %v", err)
	}
	if p.isPath {
		t.Fatal("*.log should be a component glob")
	}
	if !MatchExclude("debug.log", []ExcludePattern{p}) {
		t.Error("*.log should match debug.log")
	}
	if !MatchExclude("src/debug.log", []ExcludePattern{p}) {
		t.Error("*.log should match a component named debug.log")
	}
	if MatchExclude("debug.logfile", []ExcludePattern{p}) {
		t.Error("*.log must not match debug.logfile")
	}
}

func TestParseExcludePathPattern(t *testing.T) {
	appDir := t.TempDir()
	p, err := ParseExclude("src/generated", appDir)
	if err != nil {
		t.Fatalf("ParseExclude(src/generated): %v", err)
	}
	if !p.isPath {
		t.Fatal("src/generated should be a path pattern")
	}
	if !MatchExclude("src/generated", []ExcludePattern{p}) {
		t.Error("src/generated should match exactly")
	}
	if !MatchExclude("src/generated/index.ts", []ExcludePattern{p}) {
		t.Error("src/generated should exclude its subtree")
	}
	if MatchExclude("src/generate", []ExcludePattern{p}) {
		t.Error("src/generated must not match src/generate")
	}
}

func TestParseExcludeDotPath(t *testing.T) {
	appDir := t.TempDir()
	p, err := ParseExclude(".env", appDir)
	if err != nil {
		t.Fatalf("ParseExclude(.env): %v", err)
	}
	if !p.isPath {
		t.Fatal(".env should be a path pattern")
	}
	if !MatchExclude(".env", []ExcludePattern{p}) {
		t.Error(".env should match exactly")
	}
	if MatchExclude(".env.local", []ExcludePattern{p}) {
		t.Error(".env must not match .env.local (dot-path is exact + subtree, not prefix)")
	}
}

func TestParseExcludeRelativeOutsideAppDir(t *testing.T) {
	appDir := t.TempDir()
	p, err := ParseExclude("../shared", appDir)
	if err != nil {
		t.Fatalf("ParseExclude('../shared'): %v", err)
	}
	if !p.isPath {
		t.Fatal("../shared should be a path pattern")
	}
	if p.path != "../shared" {
		t.Errorf("stored path = %q, want %q", p.path, "../shared")
	}
	if !MatchExclude("../shared/README.md", []ExcludePattern{p}) {
		t.Error("../shared should exclude its child README.md")
	}
	if !MatchExclude("../shared/lib/util.go", []ExcludePattern{p}) {
		t.Error("../shared should exclude its subtree")
	}
	if MatchExclude("../sharedother", []ExcludePattern{p}) {
		t.Error("../shared must not match sharedother (no prefix quirk)")
	}
}

func TestParseExcludeDotMatchesEverything(t *testing.T) {
	appDir := t.TempDir()
	p, err := ParseExclude(".", appDir)
	if err != nil {
		t.Fatalf("ParseExclude(.): %v", err)
	}
	if !p.isPath {
		t.Fatal(". should be a path pattern")
	}
	if p.path != "." {
		t.Errorf("stored path = %q, want .", p.path)
	}
	if !MatchExclude("anything/at/all", []ExcludePattern{p}) {
		t.Error("a stored . should match everything")
	}
}

func TestParseExcludeMalformedGlob(t *testing.T) {
	appDir := t.TempDir()
	if _, err := ParseExclude("[", appDir); err == nil {
		t.Fatal("ParseExclude([) should error on a malformed glob")
	}
}

func TestParseExcludeEmpty(t *testing.T) {
	appDir := t.TempDir()
	if _, err := ParseExclude("", appDir); err == nil {
		t.Fatal("ParseExclude(empty) should error")
	}
}

func TestMatchExcludeZeroValueMatchesNothing(t *testing.T) {
	var zero ExcludePattern
	if MatchExclude("anything", []ExcludePattern{zero}) {
		t.Error("zero-value ExcludePattern must match nothing")
	}
	if MatchExclude("anything", nil) {
		t.Error("nil excludes must match nothing")
	}
}

func TestMatchExcludeNeverMatchesAbsolute(t *testing.T) {
	appDir := t.TempDir()
	p, err := ParseExclude("node_modules", appDir)
	if err != nil {
		t.Fatalf("ParseExclude: %v", err)
	}
	if MatchExclude("/home/user/node_modules", []ExcludePattern{p}) {
		t.Error("absolute paths must never match")
	}
}

func TestMatchExcludeRelativePrefixQuirkDropped(t *testing.T) {
	appDir := t.TempDir()
	p, err := ParseExclude("tests", appDir)
	if err != nil {
		t.Fatalf("ParseExclude(tests): %v", err)
	}
	if !MatchExclude("tests", []ExcludePattern{p}) {
		t.Error("tests should match the tests component")
	}
	if MatchExclude("tests_old", []ExcludePattern{p}) {
		t.Error("tests must not match tests_old (removed prefix quirk)")
	}
}

func TestParseExcludeStoredPathIsCleanAndRelative(t *testing.T) {
	appDir := t.TempDir()
	p, err := ParseExclude("./local/../local/x", appDir)
	if err != nil {
		t.Fatalf("ParseExclude: %v", err)
	}
	want := filepath.ToSlash(filepath.Clean(filepath.Join(appDir, "./local/../local/x")))
	rel, err := filepath.Rel(appDir, want)
	if err != nil {
		t.Fatalf("filepath.Rel: %v", err)
	}
	if p.path != rel {
		t.Errorf("stored path = %q, want %q (relative, cleaned, slash-normalized)", p.path, rel)
	}
}

func TestMatchExcludeComponentGlobSkipsSyntheticComponents(t *testing.T) {
	appDir := t.TempDir()

	for _, glob := range []string{"*.*", "*"} {
		p, err := ParseExclude(glob, appDir)
		if err != nil {
			t.Fatalf("ParseExclude(%q): %v", glob, err)
		}
		if p.isPath {
			t.Fatalf("%q should be a component glob", glob)
		}
		for _, relPath := range []string{"..", "../..", "../../.."} {
			if MatchExclude(relPath, []ExcludePattern{p}) {
				t.Errorf("component glob %q must not match synthetic path %q", glob, relPath)
			}
		}
	}

	// "*.*" must not match a path whose only real components contain no dot;
	// before the fix the leading ".." component matched it.
	p, err := ParseExclude("*.*", appDir)
	if err != nil {
		t.Fatalf("ParseExclude(*.*): %v", err)
	}
	if MatchExclude("../shared/README", []ExcludePattern{p}) {
		t.Error("*.* must not match ../shared/README (only the synthetic .. matched)")
	}
	// README.md is a real component and legitimately matches *.*; only the
	// synthetic ".." must stop matching.
	if !MatchExclude("../shared/README.md", []ExcludePattern{p}) {
		t.Error("*.* should match the real README.md component")
	}

	// Real components still match: *.log matches a genuine x.log component
	// even below a synthetic .. component.
	logPattern, err := ParseExclude("*.log", appDir)
	if err != nil {
		t.Fatalf("ParseExclude(*.log): %v", err)
	}
	if !MatchExclude("../shared/x.log", []ExcludePattern{logPattern}) {
		t.Error("*.log should still match a real x.log component below ..")
	}
}
