package yeth

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixturePath(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("testdata", "config", name)
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("fixture %s missing: %v", p, err)
	}
	return p
}

// copyFixture copies a fixture into a fresh temp app dir named yeth.toml and
// returns the directory.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(fixturePath(t, name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ConfigFileName), data, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return dir
}

func writeConfig(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ConfigFileName), []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func TestDependencyClassification(t *testing.T) {
	deps := []string{"dep", "./x", "../x", "a/b", ".hidden", ".."}
	var b strings.Builder
	b.WriteString("[app]\ndependencies = [")
	for i, d := range deps {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", d)
	}
	b.WriteString("]\n")

	dir := t.TempDir()
	writeConfig(t, dir, b.String())

	app, err := LoadApp(dir)
	if err != nil {
		t.Fatalf("LoadApp: %v", err)
	}
	want := []Dependency{
		{Kind: DependencyApp, Name: "dep"},
		{Kind: DependencyPath, Name: "./x", Path: filepath.Clean(filepath.Join(dir, "./x"))},
		{Kind: DependencyPath, Name: "../x", Path: filepath.Clean(filepath.Join(dir, "../x"))},
		{Kind: DependencyPath, Name: "a/b", Path: filepath.Clean(filepath.Join(dir, "a/b"))},
		{Kind: DependencyPath, Name: ".hidden", Path: filepath.Clean(filepath.Join(dir, ".hidden"))},
		{Kind: DependencyPath, Name: "..", Path: filepath.Clean(filepath.Join(dir, ".."))},
	}
	if len(app.Dependencies) != len(want) {
		t.Fatalf("got %d dependencies, want %d: %+v", len(app.Dependencies), len(want), app.Dependencies)
	}
	for i, w := range want {
		got := app.Dependencies[i]
		if got.Kind != w.Kind || got.Name != w.Name || got.Path != w.Path {
			t.Errorf("dependency %d (%q): got %+v, want %+v", i, w.Name, got, w)
		}
	}
}

func TestLoadAppValid(t *testing.T) {
	dir := copyFixture(t, "valid.toml")
	app, err := LoadApp(dir)
	if err != nil {
		t.Fatalf("LoadApp: %v", err)
	}
	if app.Name != filepath.Base(dir) {
		t.Errorf("name = %q, want %q", app.Name, filepath.Base(dir))
	}
	if !filepath.IsAbs(app.Dir) {
		t.Errorf("Dir = %q, want absolute", app.Dir)
	}
	if app.Dir != dir {
		t.Errorf("Dir = %q, want %q", app.Dir, dir)
	}
	want := []Dependency{
		{Kind: DependencyApp, Name: "frontend"},
		{Kind: DependencyApp, Name: "backend"},
		{Kind: DependencyPath, Name: "../shared", Path: filepath.Clean(filepath.Join(dir, "../shared"))},
		{Kind: DependencyPath, Name: "./local", Path: filepath.Clean(filepath.Join(dir, "./local"))},
		{Kind: DependencyPath, Name: "a/b", Path: filepath.Clean(filepath.Join(dir, "a/b"))},
	}
	if len(app.Dependencies) != len(want) {
		t.Fatalf("got %d dependencies, want %d: %+v", len(app.Dependencies), len(want), app.Dependencies)
	}
	for i, w := range want {
		got := app.Dependencies[i]
		if got.Kind != w.Kind || got.Name != w.Name || got.Path != w.Path {
			t.Errorf("dependency %d: got %+v, want %+v", i, got, w)
		}
	}
	if len(app.Excludes) != 4 {
		t.Errorf("got %d excludes, want 4: %+v", len(app.Excludes), app.Excludes)
	}
}

func TestLoadAppNoExclude(t *testing.T) {
	dir := copyFixture(t, "no-exclude.toml")
	app, err := LoadApp(dir)
	if err != nil {
		t.Fatalf("LoadApp: %v", err)
	}
	if len(app.Excludes) != 0 {
		t.Errorf("got %d excludes, want 0: %+v", len(app.Excludes), app.Excludes)
	}
	if len(app.Dependencies) != 2 {
		t.Errorf("got %d dependencies, want 2: %+v", len(app.Dependencies), app.Dependencies)
	}
}

func TestLoadAppUnknownKeysIgnored(t *testing.T) {
	dir := copyFixture(t, "unknown-keys.toml")
	app, err := LoadApp(dir)
	if err != nil {
		t.Fatalf("LoadApp should ignore unknown keys: %v", err)
	}
	if len(app.Dependencies) != 1 || app.Dependencies[0].Name != "shared" {
		t.Errorf("dependencies = %+v, want [shared]", app.Dependencies)
	}
	if len(app.Excludes) != 1 {
		t.Errorf("excludes = %+v, want 1 entry", app.Excludes)
	}
}

func TestLoadAppMissingDependencies(t *testing.T) {
	dir := copyFixture(t, "missing-deps.toml")
	_, err := LoadApp(dir)
	if err == nil {
		t.Fatal("LoadApp should error when dependencies is absent")
	}
}

func TestLoadAppMissingFile(t *testing.T) {
	dir := t.TempDir()
	_, err := LoadApp(dir)
	if err == nil {
		t.Fatal("LoadApp should error when yeth.toml is absent")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want errors.Is(err, fs.ErrNotExist)", err)
	}
}

func TestLoadAppMalformed(t *testing.T) {
	dir := copyFixture(t, "malformed.toml")
	_, err := LoadApp(dir)
	if err == nil {
		t.Fatal("LoadApp should error on malformed TOML")
	}
}

func TestDependencyKindString(t *testing.T) {
	tests := []struct {
		k    DependencyKind
		want string
	}{
		{DependencyApp, "app"},
		{DependencyPath, "path"},
		{DependencyKind(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.k.String(); got != tt.want {
			t.Errorf("DependencyKind(%d).String() = %q, want %q", int(tt.k), got, tt.want)
		}
	}
}

func TestLoadAppDependencyContainsNullByte(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, ConfigFileName)
	// The \\u0000 escape decodes to a NUL byte in the dependency string.
	writeConfig(t, dir, "[app]\ndependencies = [\"dep\\u0000x\"]\n")
	_, err := LoadApp(dir)
	if err == nil {
		t.Fatal("LoadApp: want error for dependency containing NUL byte, got nil")
	}
	if !strings.Contains(err.Error(), configPath) {
		t.Errorf("error = %v, want it to reference the config path %q", err, configPath)
	}
}
