package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Arsolitt/yeth"
)

// writeFile writes content to path, creating parent directories.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// writeApp writes an app directory with a yeth.toml declaring deps.
func writeApp(t *testing.T, root, name string, deps []string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("[app]\ndependencies = [")
	for i, d := range deps {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(`"` + d + `"`)
	}
	b.WriteString("]\n")
	writeFile(t, filepath.Join(root, name, yeth.ConfigFileName), b.String())
}

// twoApps builds a fixture with alpha (depends on beta) and beta (no deps).
func twoApps(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeApp(t, root, "alpha", []string{"beta"})
	writeApp(t, root, "beta", nil)
	return root
}

// graphFixture builds alpha (app dep beta + path dep ../config), beta, and a
// plain config directory with a file.
func graphFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeApp(t, root, "alpha", []string{"beta", "../config"})
	writeApp(t, root, "beta", nil)
	writeFile(t, filepath.Join(root, "config", "data.txt"), "hello\n")
	return root
}

// expectedHashes returns the sorted all-apps output the library computes, so
// tests never hardcode hash values.
func expectedHashes(t *testing.T, root string) string {
	t.Helper()
	engine, err := yeth.New(yeth.Options{Root: root})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	graph, err := engine.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, err := graph.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	names := make([]string, 0, len(res.Hashes))
	for name := range res.Hashes {
		names = append(names, name)
	}
	sort.Strings(names)
	var sb strings.Builder
	for _, name := range names {
		sb.WriteString(res.Hashes[name])
		sb.WriteByte(' ')
		sb.WriteString(name)
		sb.WriteByte('\n')
	}
	return sb.String()
}

func TestRun_NormalOutputSorted(t *testing.T) {
	root := twoApps(t)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %q)", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if got, want := stdout.String(), expectedHashes(t, root); got != want {
		t.Fatalf("output:\n%q\nwant:\n%q", got, want)
	}
}

func TestRun_HashOnly(t *testing.T) {
	root := twoApps(t)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--app", "alpha", "--hash-only"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	engine, err := yeth.New(yeth.Options{Root: root})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	graph, err := engine.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, err := graph.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	if got, want := stdout.String(), res.Hashes["alpha"]+"\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestRun_HashOnly_SuppressesVerboseAndWritesVersions(t *testing.T) {
	root := twoApps(t)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--app", "alpha", "--hash-only", "--verbose", "--write-versions"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	// stdout must be exactly the hash + newline, no verbose block.
	engine, err := yeth.New(yeth.Options{Root: root})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	graph, err := engine.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, err := graph.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	if got, want := stdout.String(), res.Hashes["alpha"]+"\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	// write-versions still ran despite --hash-only.
	got, err := os.ReadFile(filepath.Join(root, "alpha", yeth.VersionFileName))
	if err != nil {
		t.Fatalf("read version: %v", err)
	}
	if string(got) != res.Hashes["alpha"] {
		t.Fatalf("version file = %q, want %q", string(got), res.Hashes["alpha"])
	}
}

func TestRun_ShortHash15(t *testing.T) {
	root := twoApps(t)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--app", "alpha", "--hash-only", "--short-hash", "--short-hash-length", "15"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	engine, err := yeth.New(yeth.Options{Root: root})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	graph, err := engine.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, err := graph.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	want := yeth.ShortHash(res.Hashes["alpha"], 15) + "\n"
	if got := stdout.String(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	if n := len(strings.TrimRight(want, "\n")); n != 15 {
		t.Fatalf("short hash length = %d, want 15", n)
	}
}

func TestRun_MissingApp(t *testing.T) {
	root := twoApps(t)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--app", "nope", "--hash-only"}, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if got, want := stderr.String(), "yeth: application \"nope\" not found\n"; got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

func TestRun_EmptyRoot(t *testing.T) {
	root := t.TempDir()

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root}, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if got, want := stderr.String(), "yeth: no applications found\n"; got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

func TestRun_FlagValidation(t *testing.T) {
	root := twoApps(t)
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"hash-only requires app", []string{"--root", root, "--hash-only"}, "yeth: --hash-only requires --app\n"},
		{"short-hash-length", []string{"--root", root, "--short-hash", "--short-hash-length", "0"}, "yeth: --short-hash-length must be positive\n"},
		{"bench below 1", []string{"--root", root, "--bench", "0"}, "yeth: --bench must be at least 1\n"},
		{"jobs negative", []string{"--root", root, "--jobs", "-1"}, "yeth: --jobs must be >= 0\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != 1 {
				t.Fatalf("exit = %d, want 1", code)
			}
			if stdout.Len() != 0 {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if got, want := stderr.String(), tc.wantErr; got != want {
				t.Fatalf("stderr = %q, want %q", got, want)
			}
		})
	}
}

func TestRun_JobsIdentical(t *testing.T) {
	root := twoApps(t)

	var one, four bytes.Buffer
	run([]string{"--root", root, "--jobs", "1"}, &one, &four)
	var a, b bytes.Buffer
	run([]string{"--root", root, "--jobs", "4"}, &a, &b)

	if !bytes.Equal(one.Bytes(), a.Bytes()) {
		t.Fatalf("jobs=1 output %q != jobs=4 output %q", one.Bytes(), a.Bytes())
	}
}

func TestRun_WriteVersions(t *testing.T) {
	root := twoApps(t)

	// Full hashes.
	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--write-versions"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %q)", code, stderr.String())
	}
	engine, err := yeth.New(yeth.Options{Root: root})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	graph, err := engine.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	res, err := graph.Hashes(context.Background())
	if err != nil {
		t.Fatalf("Hashes: %v", err)
	}
	for _, name := range []string{"alpha", "beta"} {
		got, err := os.ReadFile(filepath.Join(root, name, yeth.VersionFileName))
		if err != nil {
			t.Fatalf("read %s version: %v", name, err)
		}
		if string(got) != res.Hashes[name] {
			t.Fatalf("%s version = %q, want %q", name, string(got), res.Hashes[name])
		}
	}

	// Short hashes.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"--root", root, "--short-hash", "--short-hash-length", "12", "--write-versions"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, name := range []string{"alpha", "beta"} {
		got, err := os.ReadFile(filepath.Join(root, name, yeth.VersionFileName))
		if err != nil {
			t.Fatalf("read %s version: %v", name, err)
		}
		want := yeth.ShortHash(res.Hashes[name], 12)
		if string(got) != want {
			t.Fatalf("%s short version = %q, want %q", name, string(got), want)
		}
	}
}

func TestRun_Graph(t *testing.T) {
	root := graphFixture(t)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--show-graph"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %q)", code, stderr.String())
	}
	want := "Dependency graph:\n\nalpha\n  ├─ beta (app)\n  └─ ../config (dir)\n\nbeta\n  └─ (no dependencies)\n\n"
	if got := stdout.String(); got != want {
		t.Fatalf("graph:\n%q\nwant:\n%q", got, want)
	}
}

func TestRun_Version(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--version"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got, want := stdout.String(), "yeth version dev\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestRun_Bench1(t *testing.T) {
	root := twoApps(t)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--bench", "1"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %q)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "1/1") {
		t.Fatalf("stderr %q must contain 1/1", stderr.String())
	}
	out := stdout.String()
	for _, line := range []string{
		"Running benchmark with 1 iterations...",
		"Benchmark results:",
		"  Iterations: 1",
		"  Applications processed:",
		"  Average time:",
		"  Median time:",
		"  Min time:",
		"  Max time:",
		"  Standard deviation:",
		"  Total time:",
	} {
		if !strings.Contains(out, line) {
			t.Fatalf("stdout missing %q\nfull:\n%s", line, out)
		}
	}
}

func TestRun_Bench0Rejected(t *testing.T) {
	root := twoApps(t)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--bench", "0"}, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if got, want := stderr.String(), "yeth: --bench must be at least 1\n"; got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

func TestRun_Help(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--help"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Fatalf("help output missing Usage:\n%s", stdout.String())
	}
}

func TestRun_AppVerboseCountsSubgraph(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "alpha", []string{"beta"})
	writeApp(t, root, "beta", []string{"gamma"})
	writeApp(t, root, "gamma", nil)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--app", "beta", "--verbose"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %q)", code, stderr.String())
	}
	// beta reaches only beta + gamma; the whole graph has three apps. The
	// verbose count must reflect the reachable subgraph, not every root app.
	if !strings.Contains(stdout.String(), "Applications processed: 2\n") {
		t.Fatalf("stdout = %q, want it to report the reachable subgraph size (beta + gamma = 2)", stdout.String())
	}
}

func TestRun_BenchAppReportsWholeGraphCount(t *testing.T) {
	root := t.TempDir()
	writeApp(t, root, "alpha", []string{"beta"})
	writeApp(t, root, "beta", []string{"gamma"})
	writeApp(t, root, "gamma", nil)
	writeApp(t, root, "delta", nil)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", root, "--bench", "1", "--app", "beta"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %q)", code, stderr.String())
	}
	// The legacy binary reports every discovered app even when --app narrows
	// the hashed subgraph (beta + gamma = 2).
	if !strings.Contains(stdout.String(), "Applications processed: 4\n") {
		t.Fatalf("stdout = %q, want it to report the whole graph size (4)", stdout.String())
	}
	if strings.Contains(stdout.String(), "Applications processed: 2\n") {
		t.Fatalf("stdout = %q, must not report the hashed subgraph size", stdout.String())
	}
}
