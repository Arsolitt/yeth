package yeth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"time"
)

// Graph is an immutable collection of applications discovered by an Engine. It
// is safe for concurrent reads. Returned applications and their Dependencies
// and Excludes slices are shared with the graph; callers must treat them as
// read-only.
type Graph struct {
	apps       []*App          // discovery order (sorted by config path)
	byName     map[string]*App // keyed by application name
	workers    int             // per-file hashing worker count
	onProgress func(Progress)  // serial, caller-goroutine callbacks
}

// Apps returns the graph's application pointers sorted by name in a fresh
// slice. The applications are owned by the graph; callers must not mutate them
// or their slices.
func (g *Graph) Apps() []*App {
	out := make([]*App, len(g.apps))
	copy(out, g.apps)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// App returns the application pointer for name and whether it was found. The
// application is owned by the graph; callers must not mutate it or its slices.
func (g *Graph) App(name string) (*App, bool) {
	a, ok := g.byName[name]
	return a, ok
}

// Validate reports structural problems in the whole graph.
//
// It returns ErrNoApplications for an empty graph, *DependencyNotFoundError
// when an application depends on an application name that is absent,
// *PathDependencyNotFoundError (with the declared path) when a path dependency
// is absent, and *CircularDependencyError for a cycle in the application
// dependencies. Path dependencies do not participate in cycles.
func (g *Graph) Validate() error {
	if len(g.apps) == 0 {
		return ErrNoApplications
	}
	for _, app := range g.apps {
		for _, dep := range app.Dependencies {
			if dep.Kind == DependencyApp {
				if _, ok := g.byName[dep.Name]; !ok {
					return &DependencyNotFoundError{App: app.Name, Dependency: dep.Name}
				}
			} else if _, err := os.Stat(dep.Path); err != nil {
				return &PathDependencyNotFoundError{App: app.Name, Path: dep.Name}
			}
		}
	}
	return g.checkCycles()
}

// Order validates the graph and returns its applications in topological order:
// dependencies before dependents, ties broken by smallest name.
func (g *Graph) Order() ([]*App, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return g.orderValidated(), nil
}

// orderValidated returns the applications in topological order without
// validating the graph: dependencies before dependents, ties broken by smallest
// name. The caller must have validated the graph.
func (g *Graph) orderValidated() []*App {
	indeg := make(map[string]int, len(g.apps))
	dependents := make(map[string][]string)
	for _, app := range g.apps {
		if _, ok := indeg[app.Name]; !ok {
			indeg[app.Name] = 0
		}
		for _, dep := range app.Dependencies {
			if dep.Kind == DependencyApp {
				indeg[app.Name]++
				dependents[dep.Name] = append(dependents[dep.Name], app.Name)
			}
		}
	}

	ready := make([]string, 0, len(indeg))
	for name, d := range indeg {
		if d == 0 {
			ready = append(ready, name)
		}
	}
	sort.Strings(ready)

	order := make([]*App, 0, len(ready))
	for len(ready) > 0 {
		name := ready[0]
		ready = ready[1:]
		order = append(order, g.byName[name])

		var added []string
		for _, dependent := range dependents[name] {
			indeg[dependent]--
			if indeg[dependent] == 0 {
				added = append(added, dependent)
			}
		}
		sort.Strings(added)
		ready = append(ready, added...)
		sort.Strings(ready)
	}
	return order
}

// Dependencies returns the named application together with its transitive
// application dependencies, dependencies first, following declaration order.
// Path dependencies are ignored.
//
// A missing application yields *AppNotFoundError, a missing dependency yields
// *DependencyNotFoundError, and a cycle yields *CircularDependencyError.
func (g *Graph) Dependencies(name string) ([]*App, error) {
	ordered, err := g.reachable(name)
	if err != nil {
		return nil, err
	}
	return ordered, nil
}

// reachable performs a depth-first traversal from start following application
// dependencies in declaration order and returns the applications in
// dependencies-first (post-order) order. It detects missing dependencies and
// cycles.
func (g *Graph) reachable(start string) ([]*App, error) {
	const (
		white = iota
		gray
		black
	)
	color := make(map[string]int, len(g.apps))
	var stack []string
	var order []*App

	var visit func(name string) error
	visit = func(name string) error {
		switch color[name] {
		case gray:
			idx := 0
			for i, n := range stack {
				if n == name {
					idx = i
					break
				}
			}
			cycle := append(append([]string{}, stack[idx:]...), name)
			return &CircularDependencyError{Cycle: cycle}
		case black:
			return nil
		}
		color[name] = gray
		stack = append(stack, name)

		app, ok := g.byName[name]
		if !ok {
			// Only the traversal root can be missing; callers report
			// AppNotFoundError for it. A missing dependency is reported by the
			// caller before recursing.
			return &AppNotFoundError{Name: name}
		}
		for _, dep := range app.Dependencies {
			if dep.Kind == DependencyApp {
				if _, ok := g.byName[dep.Name]; !ok {
					return &DependencyNotFoundError{App: app.Name, Dependency: dep.Name}
				}
				if err := visit(dep.Name); err != nil {
					return err
				}
			}
		}

		stack = stack[:len(stack)-1]
		color[name] = black
		order = append(order, app)
		return nil
	}

	if _, ok := g.byName[start]; !ok {
		return nil, &AppNotFoundError{Name: start}
	}
	if err := visit(start); err != nil {
		return nil, err
	}
	return order, nil
}

// checkCycles performs a deterministic depth-first search across the whole
// graph. Roots are visited in sorted name order and edges in declaration order;
// the first cycle found is reported with its first node repeated at the end.
func (g *Graph) checkCycles() error {
	const (
		white = iota
		gray
		black
	)
	color := make(map[string]int, len(g.apps))
	var stack []string

	var visit func(name string) error
	visit = func(name string) error {
		switch color[name] {
		case gray:
			idx := 0
			for i, n := range stack {
				if n == name {
					idx = i
					break
				}
			}
			cycle := append(append([]string{}, stack[idx:]...), name)
			return &CircularDependencyError{Cycle: cycle}
		case black:
			return nil
		}
		color[name] = gray
		stack = append(stack, name)
		app := g.byName[name]
		for _, dep := range app.Dependencies {
			if dep.Kind == DependencyApp {
				if err := visit(dep.Name); err != nil {
					return err
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[name] = black
		return nil
	}

	names := make([]string, len(g.apps))
	for i, app := range g.apps {
		names[i] = app.Name
	}
	sort.Strings(names)
	for _, name := range names {
		if err := visit(name); err != nil {
			return err
		}
	}
	return nil
}

// Hashes validates the whole graph, computes every application's final digest
// in Order, and returns the hashes, the topological order, and statistics.
func (g *Graph) Hashes(ctx context.Context) (*Result, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return g.compute(ctx, g.orderValidated())
}

// HashesFor validates and hashes only the reachable subgraph of name: the
// application, its transitive application dependencies, and the path
// dependencies of those applications. Unrelated broken applications do not
// fail it. The returned Order and Hashes cover exactly that subgraph.
func (g *Graph) HashesFor(ctx context.Context, name string) (*Result, error) {
	ordered, err := g.reachable(name)
	if err != nil {
		return nil, err
	}
	for _, app := range ordered {
		for _, dep := range app.Dependencies {
			if dep.Kind == DependencyPath {
				if _, err := os.Stat(dep.Path); err != nil {
					return nil, &PathDependencyNotFoundError{App: app.Name, Path: dep.Name}
				}
			}
		}
	}
	return g.compute(ctx, ordered)
}

// compute hashes ordered (which must be dependencies-first) and returns the
// result. Each application's own digest is computed with its excludes; app
// dependencies contribute their memoized final digest; path dependencies
// contribute a file digest (excludes ignored) or a directory digest hashed with
// the depending app's excludes.
func (g *Graph) compute(ctx context.Context, ordered []*App) (*Result, error) {
	start := time.Now()

	final := make(map[string][sha256.Size]byte, len(ordered))
	files := 0
	bytes := int64(0)

	for i, app := range ordered {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		own, ownFiles, ownBytes, err := hashDirCounted(ctx, app.Dir, app.Dir, app.Excludes, g.workers)
		if err != nil {
			return nil, err
		}
		files += ownFiles
		bytes += ownBytes

		h := sha256.New()
		h.Write(hashPrefix)
		h.Write(own[:])
		for _, dep := range app.Dependencies {
			var (
				digest [sha256.Size]byte
				prefix byte
			)
			if dep.Kind == DependencyApp {
				digest = final[dep.Name]
				prefix = 0x01
			} else {
				prefix = 0x02
				info, err := os.Lstat(dep.Path)
				if err != nil {
					return nil, fmt.Errorf("path dependency %q: %w", dep.Name, err)
				}
				switch {
				case info.Mode().IsRegular():
					sum, n, err := hashFileDigest(ctx, dep.Path)
					if err != nil {
						return nil, err
					}
					digest = sum
					files++
					bytes += n
				case info.IsDir():
					sum, depFiles, depBytes, err := hashDirCounted(ctx, dep.Path, app.Dir, app.Excludes, g.workers)
					if err != nil {
						return nil, err
					}
					digest = sum
					files += depFiles
					bytes += depBytes
				default:
					return nil, &NotFileOrDirectoryError{Path: dep.Name}
				}
			}

			h.Write([]byte{prefix})
			h.Write([]byte(dep.Name))
			h.Write([]byte{0x00})
			h.Write(digest[:])
		}

		var sum [sha256.Size]byte
		copy(sum[:], h.Sum(nil))
		final[app.Name] = sum

		if g.onProgress != nil {
			g.onProgress(Progress{Phase: PhaseHash, App: app.Name, Done: i + 1, Total: len(ordered)})
		}
	}

	hashes := make(map[string]string, len(ordered))
	order := make([]string, len(ordered))
	for i, app := range ordered {
		digest := final[app.Name]
		hashes[app.Name] = hex.EncodeToString(digest[:])
		order[i] = app.Name
	}

	return &Result{
		Hashes: hashes,
		Order:  order,
		Stats: Stats{
			Duration: time.Since(start),
			Apps:     len(ordered),
			Files:    files,
			Bytes:    bytes,
		},
	}, nil
}

// WriteVersions writes a version file next to each application in res.Order.
// shortLen == 0 writes full hashes; otherwise the hash is truncated. Missing
// result data is an error, and the context is checked between applications.
func (g *Graph) WriteVersions(ctx context.Context, res *Result, shortLen int) error {
	for _, name := range res.Order {
		if err := ctx.Err(); err != nil {
			return err
		}
		app, ok := g.byName[name]
		if !ok {
			return fmt.Errorf("application %q not in graph", name)
		}
		hash, ok := res.Hashes[name]
		if !ok {
			return fmt.Errorf("hash for application %q not found", name)
		}
		if err := WriteVersion(app.Dir, ShortHash(hash, shortLen)); err != nil {
			return err
		}
	}
	return nil
}
