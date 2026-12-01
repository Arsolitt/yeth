package yeth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// --- helpers shared with graph_test.go ---

func writeAppFile(t *testing.T, dir, tomlContent string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, ConfigFileName), []byte(tomlContent), 0o644); err != nil {
		t.Fatalf("write config %s: %v", dir, err)
	}
}

// writeApp creates dir under parent with a yeth.toml declaring the given app
// dependencies (each formatted as a TOML string literal).
func writeApp(t *testing.T, parent, name string, deps ...string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	var b strings.Builder
	b.WriteString("[app]\ndependencies = [")
	for i, d := range deps {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", d)
	}
	b.WriteString("]\n")
	writeAppFile(t, dir, b.String())
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func appNames(apps []*App) []string {
	names := make([]string, len(apps))
	for i, a := range apps {
		names[i] = a.Name
	}
	return names
}
func discover(t *testing.T, root string) (*Graph, error) {
	t.Helper()
	eng, err := New(Options{Root: root})
	if err != nil {
		return nil, err
	}
	return eng.Discover(context.Background())
}

// --- discovery ---

func TestDiscoverNestedApps(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a")
	writeFile(t, filepath.Join(root, "a", "x.txt"), "x\n")
	writeApp(t, filepath.Join(root, "a"), "nested")

	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	got := appNames(g.Apps())
	want := []string{"a", "nested"}
	if len(got) != len(want) {
		t.Fatalf("Apps() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Apps() = %v, want %v", got, want)
		}
	}
}

func TestDiscoverRootHostedApp(t *testing.T) {
	root := t.TempDir()
	writeAppFile(t, root, "[app]\ndependencies = []\n")

	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	apps := g.Apps()
	if len(apps) != 1 {
		t.Fatalf("found %d apps, want 1", len(apps))
	}
	if apps[0].Name != filepath.Base(root) {
		t.Fatalf("app name = %q, want %q", apps[0].Name, filepath.Base(root))
	}
}

func TestDiscoverDuplicateBasenames(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "one/shared")
	writeApp(t, root, "two/shared")

	_, err := discover(t, root)
	var dup *DuplicateAppError
	if !errors.As(err, &dup) {
		t.Fatalf("Discover error = %v, want *DuplicateAppError", err)
	}
	if dup.Name != "shared" {
		t.Errorf("dup.Name = %q, want %q", dup.Name, "shared")
	}
	wantDirs := []string{
		filepath.Join(root, "one", "shared"),
		filepath.Join(root, "two", "shared"),
	}
	if len(dup.Dirs) != 2 || dup.Dirs[0] != wantDirs[0] || dup.Dirs[1] != wantDirs[1] {
		t.Errorf("dup.Dirs = %v, want sorted %v", dup.Dirs, wantDirs)
	}
}

func TestDiscoverEmptyRoot(t *testing.T) {
	root := t.TempDir()
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(g.Apps()) != 0 {
		t.Fatalf("found %d apps, want 0", len(g.Apps()))
	}
}

func TestDiscoverSkipsGit(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "app")
	writeFile(t, filepath.Join(root, ".git", "yeth.toml"), "[app]\ndependencies = []\n")

	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	got := appNames(g.Apps())
	if len(got) != 1 || got[0] != "app" {
		t.Fatalf("Apps() = %v, want [app]", got)
	}
}

func TestDiscoverProgressEvents(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a")
	writeApp(t, root, "b")
	writeApp(t, root, "c")

	var events []Progress
	eng := &Engine{Root: root, onProgress: func(p Progress) { events = append(events, p) }}
	if _, err := eng.Discover(context.Background()); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3", len(events))
	}
	for i, e := range events {
		if e.Phase != PhaseDiscover {
			t.Errorf("event %d phase = %d, want PhaseDiscover", i, e.Phase)
		}
		if e.Done != i+1 || e.Total != 3 {
			t.Errorf("event %d = {Done:%d Total:%d}, want {Done:%d Total:3}", i, e.Done, e.Total, i+1)
		}
		if e.App != string(rune('a'+i)) {
			t.Errorf("event %d app = %q, want %q", i, e.App, string(rune('a'+i)))
		}
	}
}

func TestNew(t *testing.T) {
	t.Run("missing root", func(t *testing.T) {
		_, err := New(Options{Root: filepath.Join(t.TempDir(), "nope")})
		var nd *NotDirectoryError
		if !errors.As(err, &nd) {
			t.Fatalf("err = %v, want *NotDirectoryError", err)
		}
	})
	t.Run("not a directory", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "file")
		writeFile(t, f, "x")
		_, err := New(Options{Root: f})
		var nd *NotDirectoryError
		if !errors.As(err, &nd) {
			t.Fatalf("err = %v, want *NotDirectoryError", err)
		}
	})
	t.Run("negative concurrency", func(t *testing.T) {
		root := t.TempDir()
		_, err := New(Options{Root: root, Concurrency: -1})
		if err == nil {
			t.Fatal("err == nil, want error")
		}
		var nd *NotDirectoryError
		if errors.As(err, &nd) {
			t.Fatalf("err = %v, want plain error, not *NotDirectoryError", err)
		}
	})
	t.Run("defaults to GOMAXPROCS", func(t *testing.T) {
		root := t.TempDir()
		eng, err := New(Options{Root: root})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if eng.Workers != runtime.GOMAXPROCS(0) {
			t.Errorf("Workers = %d, want %d", eng.Workers, runtime.GOMAXPROCS(0))
		}
	})
}

func TestEngineHashesReReadsFilesystem(t *testing.T) {
	root := t.TempDir()
	appDir := writeApp(t, root, "app")
	writeFile(t, filepath.Join(appDir, "f.txt"), "v1\n")

	eng, err := New(Options{Root: root})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res1, err := eng.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	h1 := res1.Hashes["app"]

	writeFile(t, filepath.Join(appDir, "f.txt"), "v2\n")
	res2, err := eng.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	h2 := res2.Hashes["app"]

	if h1 == h2 {
		t.Fatalf("hash unchanged after file modification: %s", h1)
	}
}
