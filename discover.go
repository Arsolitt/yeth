package yeth

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
)

// Options configures an Engine.
type Options struct {
	// Root is the directory to walk for applications. The zero value "." is
	// resolved to an absolute path.
	Root string
	// Concurrency selects the worker count for per-file hashing. 0 becomes
	// runtime.GOMAXPROCS(0); 1 forces sequential execution; a negative value is
	// an error.
	Concurrency int
	// OnProgress, when set, is called serially on the caller's goroutine with
	// coarse app-level events. It is never invoked from worker goroutines.
	OnProgress func(Progress)
}

// Phase identifies the stage of a Progress event.
type Phase int

const (
	// PhaseDiscover marks an application after it has been loaded.
	PhaseDiscover Phase = iota
	// PhaseHash marks an application after its final digest has been computed.
	PhaseHash
)

// Progress is a coarse, serial, app-level event emitted during discovery and
// hashing.
type Progress struct {
	Phase Phase
	App   string
	Done  int
	Total int
}

// Engine discovers applications under a root and computes their hashes. It does
// not cache the filesystem; every call re-reads the tree.
type Engine struct {
	// Root is the resolved, absolute root directory with symlinks followed.
	Root string
	// Workers is the resolved per-file hashing worker count.
	Workers int

	onProgress func(Progress)
}

// New resolves opts.Root to an absolute path, follows symlinks, stats the
// resolved path, and returns an Engine.
//
// A missing, broken-symlink, or non-directory root yields *NotDirectoryError
// with the logical (pre-resolution) absolute path; a negative Concurrency
// yields a plain error. Concurrency 0 becomes runtime.GOMAXPROCS(0).
func New(opts Options) (*Engine, error) {
	root := opts.Root
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root %q: %w", root, err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, &NotDirectoryError{Path: abs}
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return nil, &NotDirectoryError{Path: abs}
	}

	workers := opts.Concurrency
	if workers < 0 {
		return nil, fmt.Errorf("concurrency must be >= 0, got %d", workers)
	}
	if workers == 0 {
		workers = runtime.GOMAXPROCS(0)
	}

	return &Engine{Root: resolved, Workers: workers, onProgress: opts.OnProgress}, nil
}

// Discover walks the root, loads every application configuration, and returns a
// Graph.
//
// The walk skips .git directories and treats every regular file named
// ConfigFileName as an application config; symlinked or otherwise non-regular
// config entries are ignored. Config paths are collected and sorted before
// loading so discovery is deterministic. App names are directory basenames, and
// two directories sharing a basename are a *DuplicateAppError.
//
// Discover performs no dependency validation and returns an empty graph when it
// finds no configurations. It emits one PhaseDiscover event per app after it
// loads.
func (e *Engine) Discover(ctx context.Context) (*Graph, error) {
	var configPaths []string
	walkErr := filepath.WalkDir(e.Root, func(path string, d fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if path != e.Root && d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if d.Name() == ConfigFileName {
			configPaths = append(configPaths, path)
		}
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	sort.Strings(configPaths)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	apps := make([]*App, 0, len(configPaths))
	byName := make(map[string]*App, len(configPaths))
	for i, cfgPath := range configPaths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		app, err := LoadApp(filepath.Dir(cfgPath))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", cfgPath, err)
		}
		if dup, ok := byName[app.Name]; ok {
			dirs := []string{dup.Dir, app.Dir}
			sort.Strings(dirs)
			return nil, &DuplicateAppError{Name: app.Name, Dirs: dirs}
		}
		byName[app.Name] = app
		apps = append(apps, app)
		if e.onProgress != nil {
			e.onProgress(Progress{Phase: PhaseDiscover, App: app.Name, Done: i + 1, Total: len(configPaths)})
		}
	}
	return &Graph{apps: apps, byName: byName, workers: e.Workers, onProgress: e.onProgress}, nil
}

// Hashes discovers the root and hashes every application.
func (e *Engine) Hashes(ctx context.Context) (*Result, error) {
	g, err := e.Discover(ctx)
	if err != nil {
		return nil, err
	}
	return g.Hashes(ctx)
}

// HashApp discovers the root and hashes the named application and its reachable
// subgraph. A missing application yields *AppNotFoundError.
func (e *Engine) HashApp(ctx context.Context, name string) (*Result, error) {
	g, err := e.Discover(ctx)
	if err != nil {
		return nil, err
	}
	return g.HashesFor(ctx, name)
}
