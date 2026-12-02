# yeth

A utility for building dependency graphs between applications and calculating
their hashes. It ships as a reusable Go library and, through the separate
`cmd/yeth` binary, as a drop-in command-line tool.

yeth hashes application directories and the dependencies between them with a
fixed, deterministic algorithm: change a file anywhere in an application's
dependency closure and the hash of every application that depends on it changes.

## Installation

Install the binary, pull the container image, or build from source:

```bash
# Go module install
go install github.com/Arsolitt/yeth/cmd/yeth@v0.1.0

# Container image (GHCR)
docker pull ghcr.io/arsolitt/yeth:0.1.0

# From source
git clone https://github.com/Arsolitt/yeth.git
cd yeth
go build -o yeth ./cmd/yeth
```

See [INSTALL.md](INSTALL.md) for release artifacts, checksums, Docker usage,
and building from source.

## Quick start and demo

The repository includes a `demo/` project with five applications
(`shared`, `common`, `backend`, `frontend`, `admin`) that exercise application
dependencies, file and directory path dependencies, and exclusion patterns.

```bash
# Build the CLI
go build -o /tmp/yeth ./cmd/yeth

# Hash every application in the demo
/tmp/yeth --root demo

# Hash a single application, output only the digest
/tmp/yeth --root demo --app backend --hash-only

# Print the dependency graph
/tmp/yeth --root demo --show-graph
```

Output:

```bash
$ /tmp/yeth --root demo
c6274cd23f67492e4d64eac67ae3aa90d2b420d808b4974ff48c92badd387031 admin
7bb5acd3871bc69c2cb93e76d9fa0dad24d2e5b48e7e2bf7b45cb077fbfe6eef backend
faede72441c229603c21081328b99f448d09f12a62720065e64782b6e59d8be2 common
12d21d62d46934eba0a90a7483118055b025bfc5d710b0a44debc037051e118c frontend
567209c961864832bbd2f880efb7285b6fb379c72e0abe2118db5b056281f54b shared
```

See [demo/README.md](demo/README.md) for the structure and
[demo/QUICKSTART.md](demo/QUICKSTART.md) for a guided tour.

## CLI usage

```
yeth [flags]

Flags:
  -a, --app string              application name; all apps when empty
      --bench int               run the pipeline N times and report statistics
  -H, --hash-only               print only the hash; requires --app
  -h, --help                    help for yeth
      --jobs int                worker count; 0 = auto
  -r, --root string             root directory to hash (default ".")
  -s, --short-hash              truncate hashes
  -l, --short-hash-length int   truncation length (default 10)
  -g, --show-graph              print the dependency graph
  -v, --verbose                 print timing and application count
      --version                 version for yeth
  -w, --write-versions          write yeth.version files
```

### Flags

| Flag | Short | Default | Meaning |
| ---- | ----- | ------- | ------- |
| `--root` | `-r` | `.` | Directory to walk for `yeth.toml` files. |
| `--app` | `-a` | *(empty)* | Hash this application only; empty means every application. |
| `--hash-only` | `-H` | `false` | Print only the digest. Requires `--app`. |
| `--verbose` | `-v` | `false` | Print elapsed time and application count after the hashes. |
| `--show-graph` | `-g` | `false` | Print the dependency graph instead of hashing. |
| `--write-versions` | `-w` | `false` | Write a `yeth.version` file next to each `yeth.toml`. |
| `--short-hash` | `-s` | `false` | Truncate hashes to `--short-hash-length` characters. |
| `--short-hash-length` | `-l` | `10` | Number of characters kept by `--short-hash`. |
| `--bench` | | `0` | Run the pipeline N times and report timing statistics. |
| `--jobs` | | `0` | Per-file worker count; `0` is `runtime.GOMAXPROCS(0)`. |
| `--version` | | | Print the build version and exit. |

`--app` validates and hashes only the reachable subgraph of the named
application. An unrelated broken application does not fail the command; this is
the intentional `HashesFor` semantics.

### Output

Without `--app`, yeth prints one `hash name` line per application, sorted by
name:

```bash
$ yeth --root demo
c6274cd23f67492e4d64eac67ae3aa90d2b420d808b4974ff48c92badd387031 admin
7bb5acd3871bc69c2cb93e76d9fa0dad24d2e5b48e7e2bf7b45cb077fbfe6eef backend
```

With `--verbose`, a timing block is appended:

```bash
$ yeth --root demo --verbose
c6274cd23f67492e4d64eac67ae3aa90d2b420d808b4974ff48c92badd387031 admin
...
567209c961864832bbd2f880efb7285b6fb379c72e0abe2118db5b056281f54b shared

Execution time: 563.65µs
Applications processed: 5
```

### The `--hash-only` contract

`--hash-only` is for scripts. On success it prints exactly the digest followed
by a single newline and writes nothing to stderr:

```bash
$ yeth --root demo --app backend --hash-only
7bb5acd3871bc69c2cb93e76d9fa0dad24d2e5b48e7e2bf7b45cb077fbfe6eef
```

`--verbose` never adds output under `--hash-only`; the line above is the entire
stdout. On error yeth writes `yeth: <message>\n` to stderr and exits `1`, so a
non-empty stderr or a non-zero exit always means failure.

`--hash-only` requires `--app`; without it yeth reports `--hash-only requires
--app`.

### Dependency graph

`--show-graph` prints the declared dependency tree. It does not validate
dependency existence or cycles:

```bash
$ yeth --root demo --show-graph
Dependency graph:

admin
  ├─ frontend (app)
  ├─ backend (app)
  ├─ common (app)
  └─ ../shared (dir)

backend
  ├─ common (app)
  ├─ shared (app)
  ├─ ../config/database.json (file)
  └─ ../config/api.yaml (file)
...
```

Path dependencies print the path exactly as declared in `yeth.toml` (for
example `../config/api.yaml`), not an application path joined onto it.

### Short hashes

`--short-hash` keeps the first `--short-hash-length` characters (default `10`):

```bash
$ yeth --root demo --app backend --short-hash --short-hash-length 16
7bb5acd3871bc69c backend
```

### Benchmark

`--bench N` runs the pipeline N times and reports timing statistics:

```bash
$ yeth --root demo --bench 3 --verbose
Running benchmark with 3 iterations...
Iteration 1: 337.10µs
Iteration 2: 445.80µs
Iteration 3: 727.60µs

Benchmark results:
  Iterations: 3
  Applications processed: 5
  Average time: 503.50µs
  Median time: 445.80µs
  Min time: 337.10µs
  Max time: 727.60µs
  Standard deviation: 164.56µs
  Total time: 1.51ms
```

In benchmark mode, `Applications processed` counts all discovered
applications, even when `--app` restricts hashing. In normal mode, `--verbose`
reports the number of applications in the result, so with `--app` it is the
reachable subgraph.

## Configuration

Each application lives in its own directory with a `yeth.toml` file:

```toml
[app]
dependencies = ["shared", "../config/database.json"]
exclude = ["node_modules", "dist", "*.log"]
```

The `[app]` table and the `dependencies` key are required; an empty list is
valid. The `exclude` key is optional. Unknown keys are ignored.

### Dependencies

Two kinds of dependency are declared in the `dependencies` list:

- **Application dependencies** — names without slashes, referencing another
  application by its directory basename.
- **Path dependencies** — a file or directory, resolved relative to the
  application's own directory (where its `yeth.toml` lives).

```toml
[app]
dependencies = [
    "shared",                 # application dependency
    "../shared/utils",        # directory dependency
    "../config/database.json" # file dependency
]
```

**Type rule:** a string containing `/` or starting with `.` is a path
dependency; anything else is an application name. Paths are resolved relative to
the application directory.

### Excludes

The `exclude` list prunes files and directories from an application's hash.
Each entry is one of two forms:

- **Component glob** — a pattern with no `/` and no leading `.`, such as
  `node_modules`, `dist`, or `*.log`. It is validated with `path.Match` and
  matches any single path component of equal name, wherever it appears.
- **Path pattern** — a pattern containing `/` or starting with `.`, such as
  `src/generated`, `.env`, or `../shared/README.md`. It is resolved against the
  application directory and excludes that exact path and everything beneath it.

There is no `**` wildcard: a component glob matches one component only. A
component glob and a path pattern are not prefix-matched against each other; the
old prefix-matching behavior is gone.

```toml
[app]
dependencies = ["../shared"]
exclude = [
    "node_modules",          # component glob: any node_modules directory
    "*.log",                 # component glob: any *.log file
    "src/generated",         # path pattern: this path and its subtree
    "../shared/README.md"    # path pattern: one file in a dependency
]
```

The following are always ignored, regardless of `exclude`: `.git`, `.DS_Store`,
and `yeth.version`. Symlinks and other non-regular files are skipped entirely.

## Hash algorithm v2

Every digest is a SHA-256 rendered as 64 lowercase hex characters. Hashing uses
a single fixed v2 algorithm.

1. **File digest.** Each regular file is digested with SHA-256 over its raw
   content, streamed in 32 KiB chunks (files are never read whole). The result
   is the raw 32-byte digest.
2. **Own digest.** For each regular file in the application (excluding excluded
   paths, symlinks, non-regular files, and the always-ignored entries), form a
   record `rel_path NUL file_digest`, where `rel_path` is the file's
   slash-normalized path relative to the application directory and `NUL` is a
   single null byte. Sort the records by `rel_path` and concatenate them. The
   own digest is SHA-256 of that concatenation. A directory with no regular
   files has no records, so its own digest is `SHA-256("")`
   (`e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`).
3. **Final digest.** The final digest is SHA-256 of the string `yeth/v2\n`,
   followed by the own digest, followed by one record per dependency in
   declaration order. Each record is a single type byte, the dependency's
   declared name bytes, a null byte, and the dependency's raw 32-byte digest:

   - application dependency: type byte `0x01`, then the dependency's final digest
   - path dependency: type byte `0x02`, then the declared name (for example
     `../config`) and the dependency's raw digest

   An application dependency contributes the dependency's final digest; a path
   dependency contributes the file digest (for a file) or the own digest (for a
   directory). A path directory dependency is hashed with the depending
   application's excludes, matched relative to that application's directory.

The output is the hex encoding of the final digest.

**Migration.** Hash values differ from the legacy algorithm; there is no legacy
mode. Any previously committed `yeth.version` values no longer match —
re-run `--write-versions` to regenerate them.

## Library usage

The CLI is a thin wrapper over the `yeth` package. The library never writes to
stdout, stderr, or a global logger; all output is returned as values and
errors.

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Arsolitt/yeth"
)

func main() {
	ctx := context.Background()

	engine, err := yeth.New(yeth.Options{Root: "."})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	graph, err := engine.Discover(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// Hash every application.
	res, err := graph.Hashes(ctx)
	if err != nil {
		var cycle *yeth.CircularDependencyError
		if errors.As(err, &cycle) {
			fmt.Fprintf(os.Stderr, "dependency cycle: %v\n", cycle.Cycle)
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}

	for _, name := range res.Order {
		fmt.Printf("%s %s\n", res.Hashes[name], name)
	}

	// Hash a single application and its transitive closure.
	backend, err := graph.HashesFor(ctx, "backend")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// Write yeth.version files (0 = full hashes).
	if err := graph.WriteVersions(ctx, res, 0); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = backend
}
```

Entry points:

- `yeth.New(yeth.Options{Root: "."})` resolves `Root` to an absolute path and
  returns an `*Engine`. A missing or non-directory root yields
  `*yeth.NotDirectoryError`; a negative `Concurrency` yields a plain error.
- `engine.Discover(ctx)` walks the root, loads every `yeth.toml`, and returns an
  immutable `*Graph`.
- `graph.Hashes(ctx)` validates the whole graph, computes every application's
  final digest in topological order, and returns a `*Result`.
- `graph.HashesFor(ctx, name)` validates and hashes only the reachable subgraph
  of `name`; unrelated broken applications do not fail it.
- `graph.WriteVersions(ctx, res, shortLen)` writes a `yeth.version` file next to
  each application (`shortLen == 0` writes full hashes).

`*Graph` is safe for concurrent reads.

## Errors

Errors are typed so callers can match them with `errors.As`:

| Error | Fields | Meaning |
| ----- | ------ | ------- |
| `ErrNoApplications` | — | No `yeth.toml` files were found. |
| `*AppNotFoundError` | `Name` | A named application was not in the graph. |
| `*DependencyNotFoundError` | `App`, `Dependency` | An application depends on an application name that is absent. |
| `*PathDependencyNotFoundError` | `App`, `Path` | An application depends on a path that does not exist. |
| `*CircularDependencyError` | `Cycle []string` | A cycle in the application dependency graph. |
| `*DuplicateAppError` | `Name`, `Dirs` | Two directories share an application name. |
| `*NotDirectoryError` | `Path` | A path is not a directory: it is missing, or it exists but is not a directory. |
| `*NotFileOrDirectoryError` | `Path` | A path is neither a regular file nor a directory, including when it is missing or cannot be statted. |

`CircularDependencyError.Cycle` lists the applications in the cycle, starting
and ending at the same name. Match struct types with `errors.As`; `ErrNoApplications`
is a plain sentinel error matched with `errors.Is`.

```go
var cycle *yeth.CircularDependencyError
if errors.As(err, &cycle) {
	fmt.Printf("cycle: %v\n", cycle.Cycle)
}
```

## Concurrency and statistics

`--jobs` (and `Options.Concurrency`) sets the per-file hashing worker count.
`0` is `runtime.GOMAXPROCS(0)`; `1` forces sequential execution. Results are
deterministic regardless of worker count: files are sorted by path before
digesting and applications are processed in topological order.

`Result.Stats` summarizes the work performed:

| Field | Meaning |
| ----- | ------- |
| `Duration` | Wall-clock time for the computation. |
| `Apps` | Number of applications hashed. |
| `Files` | Number of regular files digested. |
| `Bytes` | Total bytes read while digesting files. |

## License

yeth is licensed under the GNU General Public License v3.0. See [LICENSE](LICENSE).
