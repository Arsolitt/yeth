package yeth

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// --- vectors ---

type appVector struct {
	Root string `json:"root"`
	App  string `json:"app"`
	Hash string `json:"hash"`
}

type appVectorsFile struct {
	Apps []appVector `json:"apps"`
}

func loadAppVectors(t *testing.T) []appVector {
	t.Helper()
	data, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors.json: %v", err)
	}
	var vf appVectorsFile
	if err := json.Unmarshal(data, &vf); err != nil {
		t.Fatalf("parse vectors.json: %v", err)
	}
	return vf.Apps
}

func hashes(t *testing.T, root string, concurrency int) (*Result, error) {
	t.Helper()
	eng, err := New(Options{Root: root, Concurrency: concurrency})
	if err != nil {
		return nil, err
	}
	return eng.Hashes(context.Background())
}

func hashApp(t *testing.T, ctx context.Context, root, name string) (*Result, error) {
	t.Helper()
	eng, err := New(Options{Root: root})
	if err != nil {
		return nil, err
	}
	return eng.HashApp(ctx, name)
}

func TestHashesVectors(t *testing.T) {
	ctx := context.Background()
	for _, av := range loadAppVectors(t) {
		res, err := hashApp(t, ctx, av.Root, av.App)
		if err != nil {
			t.Errorf("HashApp(%s,%s): %v", av.Root, av.App, err)
			continue
		}
		if got := res.Hashes[av.App]; got != av.Hash {
			t.Errorf("hash(%s,%s) = %s, want %s", av.Root, av.App, got, av.Hash)
		}
	}
}

// TestDeclarationOrderHashesDiffer confirms the two decl-order fixtures, which
// depend on the same directories in different order, produce different hashes.
func TestDeclarationOrderHashesDiffer(t *testing.T) {
	ctx := context.Background()
	first, err := hashApp(t, ctx, "testdata/graph/decl-order", "first")
	if err != nil {
		t.Fatalf("HashApp(first): %v", err)
	}
	second, err := hashApp(t, ctx, "testdata/graph/decl-order", "second")
	if err != nil {
		t.Fatalf("HashApp(second): %v", err)
	}
	if first.Hashes["first"] == second.Hashes["second"] {
		t.Fatalf("declaration order did not change the hash: %s", first.Hashes["first"])
	}
}

// --- Validate ---

func TestValidateEmpty(t *testing.T) {
	g, err := discover(t, t.TempDir())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if err := g.Validate(); !errors.Is(err, ErrNoApplications) {
		t.Fatalf("Validate error = %v, want ErrNoApplications", err)
	}
}

func TestValidateMissingAppDep(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a", "missing")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	err = g.Validate()
	var dnf *DependencyNotFoundError
	if !errors.As(err, &dnf) {
		t.Fatalf("Validate error = %v, want DependencyNotFoundError", err)
	}
	if dnf.App != "a" || dnf.Dependency != "missing" {
		t.Errorf("DependencyNotFoundError = %+v, want {a missing}", dnf)
	}
}

func TestValidateMissingPathDep(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a", "../lib/data.txt")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	err = g.Validate()
	var pnf *PathDependencyNotFoundError
	if !errors.As(err, &pnf) {
		t.Fatalf("Validate error = %v, want PathDependencyNotFoundError", err)
	}
	if pnf.App != "a" || pnf.Path != "../lib/data.txt" {
		t.Errorf("PathDependencyNotFoundError = %+v, want {a ../lib/data.txt}", pnf)
	}
}

func TestValidateCycle(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a", "b")
	writeApp(t, root, "b", "c")
	writeApp(t, root, "c", "a")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	err = g.Validate()
	var cde *CircularDependencyError
	if !errors.As(err, &cde) {
		t.Fatalf("Validate error = %v, want CircularDependencyError", err)
	}
	want := []string{"a", "b", "c", "a"}
	if len(cde.Cycle) != len(want) {
		t.Fatalf("Cycle = %v, want %v", cde.Cycle, want)
	}
	for i := range want {
		if cde.Cycle[i] != want[i] {
			t.Fatalf("Cycle = %v, want %v", cde.Cycle, want)
		}
	}
}

// --- Order ---

func TestOrderDependenciesFirstAndTieBreak(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "c", "a", "b")
	writeApp(t, root, "a")
	writeApp(t, root, "b")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	order, err := g.Order()
	if err != nil {
		t.Fatalf("Order: %v", err)
	}
	if differs(appNames(order), []string{"a", "b", "c"}) {
		t.Fatalf("Order = %v, want [a b c]", appNames(order))
	}
}

func TestOrderInvalidGraph(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a", "missing")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if _, err := g.Order(); err == nil {
		t.Fatal("Order error = nil, want error")
	}
}

// --- Dependencies ---

func TestDependenciesDeclarationOrder(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a")
	writeApp(t, root, "b")
	writeApp(t, root, "top", "a", "b")
	writeApp(t, root, "rev", "b", "a")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if differs(appNames(mustDependencies(t, g, "top")), []string{"a", "b", "top"}) {
		t.Errorf("Dependencies(top) = %v, want [a b top]", appNames(mustDependencies(t, g, "top")))
	}
	if differs(appNames(mustDependencies(t, g, "rev")), []string{"b", "a", "rev"}) {
		t.Errorf("Dependencies(rev) = %v, want [b a rev]", appNames(mustDependencies(t, g, "rev")))
	}
}

func TestDependenciesTransitiveClosure(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "c")
	writeApp(t, root, "b", "c")
	writeApp(t, root, "a", "b")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if differs(appNames(mustDependencies(t, g, "a")), []string{"c", "b", "a"}) {
		t.Fatalf("Dependencies(a) = %v, want [c b a]", appNames(mustDependencies(t, g, "a")))
	}
}

func TestDependenciesMissingDep(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a", "missing")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	_, err = g.Dependencies("a")
	var dnf *DependencyNotFoundError
	if !errors.As(err, &dnf) || dnf.App != "a" || dnf.Dependency != "missing" {
		t.Fatalf("Dependencies error = %v, want DependencyNotFoundError{a, missing}", err)
	}
}

func TestDependenciesMissingApp(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	_, err = g.Dependencies("nope")
	var an *AppNotFoundError
	if !errors.As(err, &an) || an.Name != "nope" {
		t.Fatalf("Dependencies error = %v, want AppNotFoundError{nope}", err)
	}
}

func TestDependenciesCycle(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a", "b")
	writeApp(t, root, "b", "a")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	_, err = g.Dependencies("a")
	var cde *CircularDependencyError
	if !errors.As(err, &cde) {
		t.Fatalf("Dependencies error = %v, want CircularDependencyError", err)
	}
	want := []string{"a", "b", "a"}
	if len(cde.Cycle) != len(want) {
		t.Fatalf("Cycle = %v, want %v", cde.Cycle, want)
	}
}

// --- Hashes ---

func TestHashesProgressOrdering(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a")
	writeApp(t, root, "b", "a")

	var events []Progress
	eng := &Engine{Root: root, onProgress: func(p Progress) { events = append(events, p) }}
	g, err := eng.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if _, err := g.Hashes(context.Background()); err != nil {
		t.Fatalf("Hashes: %v", err)
	}

	firstHash := len(events)
	for i := range firstHash {
		if events[i].Phase == PhaseHash {
			firstHash = i
			break
		}
	}
	for i := range firstHash {
		if events[i].Phase != PhaseDiscover {
			t.Errorf("event %d before first hash is not PhaseDiscover: %+v", i, events[i])
		}
	}
	hashApps := make([]string, 0, len(events)-firstHash)
	for i := firstHash; i < len(events); i++ {
		if events[i].Phase != PhaseHash {
			t.Errorf("event %d after first hash is not PhaseHash: %+v", i, events[i])
		}
		hashApps = append(hashApps, events[i].App)
		if events[i].Total != 2 || events[i].Done != i-firstHash+1 {
			t.Errorf("hash event %d = %+v, want Total:2 Done:%d", i, events[i], i-firstHash+1)
		}
	}
	if differs(hashApps, []string{"a", "b"}) {
		t.Errorf("hash progress order = %v, want [a b]", hashApps)
	}
}

func TestHashesStats(t *testing.T) {
	root := t.TempDir()
	appDir := writeApp(t, root, "app")
	writeFile(t, filepath.Join(appDir, "f1.txt"), "hello ")
	writeFile(t, filepath.Join(appDir, "f2.txt"), "world")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, err := g.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	tomlInfo, err := os.Stat(filepath.Join(appDir, ConfigFileName))
	if err != nil {
		t.Fatalf("stat toml: %v", err)
	}
	if res.Stats.Apps != 1 {
		t.Errorf("Stats.Apps = %d, want 1", res.Stats.Apps)
	}
	if res.Stats.Files != 3 {
		t.Errorf("Stats.Files = %d, want 3", res.Stats.Files)
	}
	if res.Stats.Bytes != tomlInfo.Size()+6+5 {
		t.Errorf("Stats.Bytes = %d, want %d", res.Stats.Bytes, tomlInfo.Size()+6+5)
	}
	if res.Stats.Duration < 0 {
		t.Errorf("Stats.Duration = %v, want >= 0", res.Stats.Duration)
	}
}

func TestHashesWorkerDeterminism(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "a")
	writeApp(t, root, "b", "a")
	writeApp(t, root, "c", "a", "b")

	res1, err := hashes(t, root, 1)
	if err != nil {
		t.Fatalf("Hashes(1): %v", err)
	}
	res4, err := hashes(t, root, 4)
	if err != nil {
		t.Fatalf("Hashes(4): %v", err)
	}
	if len(res1.Hashes) == 0 {
		t.Fatal("no hashes computed")
	}
	for name, want := range res1.Hashes {
		if got := res4.Hashes[name]; got != want {
			t.Errorf("workers=4 hash(%s) = %s, want %s (workers=1)", name, got, want)
		}
	}
}

func TestHashesSharedPathDepCountedPerDependent(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "shared", "s.txt"), "shared content\n")
	writeApp(t, root, "app1", "../shared")
	writeApp(t, root, "app2", "../shared")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, err := g.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	if res.Hashes["app1"] != res.Hashes["app2"] {
		t.Errorf("app1 = %s, app2 = %s, want equal", res.Hashes["app1"], res.Hashes["app2"])
	}
	// Each app hashes its own yeth.toml (1) plus the shared dir once
	// (shared/s.txt): 2 files per app, 4 total. A memoized shared dir would
	// yield 3.
	if res.Stats.Files != 4 {
		t.Errorf("Stats.Files = %d, want 4 (shared counted per dependent app)", res.Stats.Files)
	}
}

// TestHashesExternalPathDependencyComponentExclude confirms that a component
// glob does not exclude a path dependency outside the app directory merely
// because the synthetic ".." path component matches it, and that the
// dependency's contents still contribute to the app hash.
func TestHashesExternalPathDependencyComponentExclude(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "shared", "data"), "one\n")
	appDir := writeApp(t, root, "app", "../shared")
	writeAppFile(t, appDir, "[app]\ndependencies = [\"../shared\"]\nexclude = [\"*.*\"]\n")

	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	before, err := g.Hashes(ctx)
	if err != nil {
		t.Fatalf("Hashes before: %v", err)
	}
	writeFile(t, filepath.Join(root, "shared", "data"), "two\n")
	after, err := g.Hashes(ctx)
	if err != nil {
		t.Fatalf("Hashes after: %v", err)
	}

	if before.Hashes["app"] == after.Hashes["app"] {
		t.Fatalf("hash unchanged after modifying external path dependency: %s", before.Hashes["app"])
	}
}

// --- HashesFor ---

func TestHashesForSubgraphOnly(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeApp(t, root, "a")
	writeApp(t, root, "b", "a")

	resB, err := hashApp(t, ctx, root, "b")
	if err != nil {
		t.Fatalf("HashApp(b): %v", err)
	}
	if differs(resB.Order, []string{"a", "b"}) {
		t.Errorf("HashApp(b).Order = %v, want [a b]", resB.Order)
	}

	resA, err := hashApp(t, ctx, root, "a")
	if err != nil {
		t.Fatalf("HashApp(a): %v", err)
	}
	if differs(resA.Order, []string{"a"}) {
		t.Errorf("HashApp(a).Order = %v, want [a]", resA.Order)
	}
}

func TestHashesForUnrelatedBrokenAppIgnored(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeApp(t, root, "good")
	writeApp(t, root, "broken", "missingdep")

	res, err := hashApp(t, ctx, root, "good")
	if err != nil {
		t.Fatalf("HashApp(good): %v", err)
	}
	if differs(res.Order, []string{"good"}) {
		t.Errorf("Order = %v, want [good]", res.Order)
	}
}

func TestHashesForReachableCycleFails(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeApp(t, root, "x", "y")
	writeApp(t, root, "y", "x")
	writeApp(t, root, "z")

	_, err := hashApp(t, ctx, root, "x")
	var cde *CircularDependencyError
	if !errors.As(err, &cde) {
		t.Fatalf("HashApp error = %v, want CircularDependencyError", err)
	}
}

func TestHashesForUnrelatedCycleSucceeds(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeApp(t, root, "x", "y")
	writeApp(t, root, "y", "x")
	writeApp(t, root, "z")

	res, err := hashApp(t, ctx, root, "z")
	if err != nil {
		t.Fatalf("HashApp(z): %v", err)
	}
	if differs(res.Order, []string{"z"}) {
		t.Errorf("Order = %v, want [z]", res.Order)
	}
}

func TestHashesForMissingApp(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeApp(t, root, "a")
	_, err := hashApp(t, ctx, root, "nope")
	var an *AppNotFoundError
	if !errors.As(err, &an) || an.Name != "nope" {
		t.Fatalf("HashApp error = %v, want AppNotFoundError{nope}", err)
	}
}

// --- WriteVersions ---

func TestWriteVersionsFullAndShort(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	appDir := writeApp(t, root, "app")
	writeFile(t, filepath.Join(appDir, "f.txt"), "x\n")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, err := g.Hashes(ctx)
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}

	if err := g.WriteVersions(ctx, res, 0); err != nil {
		t.Fatalf("WriteVersions full: %v", err)
	}
	full, err := ReadVersion(appDir)
	if err != nil {
		t.Fatalf("ReadVersion full: %v", err)
	}
	if full != res.Hashes["app"] {
		t.Errorf("full version = %q, want %q", full, res.Hashes["app"])
	}
	data, err := os.ReadFile(filepath.Join(appDir, VersionFileName))
	if err != nil {
		t.Fatalf("read version file: %v", err)
	}
	if string(data) != full || len(data) != len(full) {
		t.Errorf("version file = %q (len %d), want %q (len %d) with no trailing newline", string(data), len(data), full, len(full))
	}

	if err := g.WriteVersions(ctx, res, 7); err != nil {
		t.Fatalf("WriteVersions short: %v", err)
	}
	short, err := ReadVersion(appDir)
	if err != nil {
		t.Fatalf("ReadVersion short: %v", err)
	}
	if short != ShortHash(res.Hashes["app"], 7) {
		t.Errorf("short version = %q, want %q", short, ShortHash(res.Hashes["app"], 7))
	}
}

func TestWriteVersionsMissingData(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeApp(t, root, "app")
	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res := &Result{Hashes: map[string]string{"ghost": "abc"}, Order: []string{"ghost"}}
	if err := g.WriteVersions(ctx, res, 0); err == nil {
		t.Fatal("WriteVersions error = nil, want error for missing app")
	}
}

// --- context cancellation ---

func TestEngineHashesContextCancellation(t *testing.T) {
	root := t.TempDir()
	appDir := writeApp(t, root, "app")
	writeFile(t, filepath.Join(appDir, "f.txt"), "x\n")
	eng, err := New(Options{Root: root, Concurrency: 1})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := eng.Hashes(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Hashes error = %v, want context.Canceled", err)
	}
}

// --- small helpers ---

func mustDependencies(t *testing.T, g *Graph, name string) []*App {
	t.Helper()
	deps, err := g.Dependencies(name)
	if err != nil {
		t.Fatalf("Dependencies(%s): %v", name, err)
	}
	return deps
}

func differs(a, b []string) bool {
	if len(a) != len(b) {
		return true
	}
	for i := range a {
		if a[i] != b[i] {
			return true
		}
	}
	return false
}
func TestDiscoverContextCancellation(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "app")
	eng, err := New(Options{Root: root, Concurrency: 1})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := eng.Discover(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Discover(cancelled ctx) = %v, want context.Canceled", err)
	}
}

func TestHashesContextCancellationAllExcluded(t *testing.T) {
	root := t.TempDir()
	appDir := writeApp(t, root, "app")
	writeFile(t, filepath.Join(appDir, "f.txt"), "x\n")
	// Exclude every file so the app has no hashable files.
	writeAppFile(t, appDir, "[app]\ndependencies = []\nexclude = [\"*\"]\n")

	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := g.Hashes(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Hashes(cancelled ctx, all excluded) = %v, want context.Canceled", err)
	}
}

func TestHashesPathDependencySymlinkErrors(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	writeFile(t, filepath.Join(root, "target-dir", "inner.txt"), "d\n")
	writeFile(t, filepath.Join(root, "target-file.txt"), "f\n")

	appDirDir := filepath.Join(root, "app-dir")
	appFileDir := filepath.Join(root, "app-file")
	if err := os.MkdirAll(appDirDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appFileDir, 0o755); err != nil {
		t.Fatal(err)
	}

	dirLink := filepath.Join(appDirDir, "link")
	fileLink := filepath.Join(appFileDir, "link")
	if err := os.Symlink(filepath.Join(root, "target-dir"), dirLink); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "target-file.txt"), fileLink); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	writeAppFile(t, appDirDir, "[app]\ndependencies = [\"./link\"]\n")
	writeAppFile(t, appFileDir, "[app]\ndependencies = [\"./link\"]\n")

	g, err := discover(t, root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	// Validate treats path dependencies as existence-only: symlink deps pass.
	if err := g.Validate(); err != nil {
		t.Fatalf("Validate = %v, want nil for symlink path dep", err)
	}

	var notFileOrDir *NotFileOrDirectoryError

	// HashesFor fails on a symlink-to-directory path dependency and returns no hash.
	_, err = hashApp(t, ctx, root, "app-dir")
	if !errors.As(err, &notFileOrDir) {
		t.Fatalf("HashesFor(app-dir) = %v, want *NotFileOrDirectoryError", err)
	}

	// HashesFor fails on a symlink-to-file path dependency and returns no hash.
	_, err = hashApp(t, ctx, root, "app-file")
	if !errors.As(err, &notFileOrDir) {
		t.Fatalf("HashesFor(app-file) = %v, want *NotFileOrDirectoryError", err)
	}

	// Hashes (whole graph) fails on the symlink path dependency.
	if _, err = g.Hashes(ctx); !errors.As(err, &notFileOrDir) {
		t.Fatalf("Hashes = %v, want *NotFileOrDirectoryError", err)
	}
}
