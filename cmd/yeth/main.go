// Command yeth is a drop-in CLI over the yeth library. It builds dependency
// graphs between applications and prints their v2 digests. All logic lives in
// the yeth package; this package wires the cobra flags to it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"github.com/Arsolitt/yeth"
)

// Version metadata, injected with -ldflags at build time.
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run builds the cobra command, executes it against the supplied buffers, and
// returns the process exit code. It never calls os.Exit itself so tests can
// drive it directly. On error it writes exactly "yeth: <err>\n" to stderr.
func run(args []string, stdout, stderr io.Writer) int {
	opts := &options{}
	cmd := newRootCmd(opts, stdout, stderr)
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)

	err := cmd.Execute()
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintf(stderr, "yeth: %v\n", err)
		return 1
	}
	return 0
}

// options holds the parsed flag values.
type options struct {
	root            string
	app             string
	hashOnly        bool
	verbose         bool
	showGraph       bool
	writeVersions   bool
	shortHash       bool
	shortHashLength int
	bench           int
	jobs            int
}

func newRootCmd(opts *options, stdout, stderr io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:           "yeth",
		Short:         "A utility for building dependency graphs between applications",
		Args:          cobra.NoArgs,
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetVersionTemplate("yeth version {{.Version}}\n")

	f := cmd.Flags()
	f.StringVarP(&opts.root, "root", "r", ".", "root directory to hash")
	f.StringVarP(&opts.app, "app", "a", "", "application name; all apps when empty")
	f.BoolVarP(&opts.hashOnly, "hash-only", "H", false, "print only the hash; requires --app")
	f.BoolVarP(&opts.verbose, "verbose", "v", false, "print timing and application count")
	f.BoolVarP(&opts.showGraph, "show-graph", "g", false, "print the dependency graph")
	f.BoolVarP(&opts.writeVersions, "write-versions", "w", false, "write yeth.version files")
	f.BoolVarP(&opts.shortHash, "short-hash", "s", false, "truncate hashes")
	f.IntVarP(&opts.shortHashLength, "short-hash-length", "l", 10, "truncation length")
	f.IntVar(&opts.bench, "bench", 0, "run the pipeline N times and report statistics")
	f.IntVar(&opts.jobs, "jobs", 0, "worker count; 0 = auto")

	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return runCommand(context.Background(), opts, c, stdout, stderr)
	}

	return cmd
}

// validate runs before any work and returns the first violation it finds.
func (o *options) validate(cmd *cobra.Command) error {
	if o.hashOnly && o.app == "" {
		return errors.New("--hash-only requires --app")
	}
	if o.shortHash && o.shortHashLength <= 0 {
		return errors.New("--short-hash-length must be positive")
	}
	if cmd.Flags().Changed("bench") && o.bench < 1 {
		return errors.New("--bench must be at least 1")
	}
	if o.jobs < 0 {
		return errors.New("--jobs must be >= 0")
	}
	return nil
}

// runCommand implements the mode precedence and output contract.
func runCommand(ctx context.Context, o *options, cmd *cobra.Command, stdout, stderr io.Writer) error {
	if err := o.validate(cmd); err != nil {
		return err
	}

	// Benchmark mode wins over everything except --app/--root/--jobs/--verbose.
	if o.bench >= 1 {
		return runBenchmark(ctx, o, stdout, stderr)
	}

	start := time.Now()
	engine, err := yeth.New(yeth.Options{Root: o.root, Concurrency: o.jobs})
	if err != nil {
		return err
	}
	graph, err := engine.Discover(ctx)
	if err != nil {
		return err
	}
	if len(graph.Apps()) == 0 {
		return yeth.ErrNoApplications
	}

	// Graph mode ignores --app/--verbose/--hash-only/--write-versions.
	if o.showGraph {
		printGraph(stdout, graph)
		return nil
	}

	return runNormal(ctx, o, graph, stdout, start)
}

// runNormal handles the default hashing mode.
func runNormal(ctx context.Context, o *options, graph *yeth.Graph, stdout io.Writer, start time.Time) error {
	res, err := hashFor(ctx, o, graph)
	if err != nil {
		return err
	}

	shortLen := 0
	if o.shortHash {
		shortLen = o.shortHashLength
	}

	// Write version files before printing.
	if o.writeVersions {
		if err := graph.WriteVersions(ctx, res, shortLen); err != nil {
			return err
		}
	}

	if o.app != "" {
		hash, ok := res.Hashes[o.app]
		if !ok {
			return &yeth.AppNotFoundError{Name: o.app}
		}
		formatted := hash
		if o.shortHash {
			formatted = yeth.ShortHash(hash, o.shortHashLength)
		}
		if o.hashOnly {
			fmt.Fprintln(stdout, formatted)
		} else {
			fmt.Fprintf(stdout, "%s %s\n", formatted, o.app)
		}
	} else {
		names := make([]string, 0, len(res.Hashes))
		for name := range res.Hashes {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			hash := res.Hashes[name]
			if o.shortHash {
				hash = yeth.ShortHash(hash, o.shortHashLength)
			}
			fmt.Fprintf(stdout, "%s %s\n", hash, name)
		}
	}

	// The verbose block is suppressed under --hash-only.
	if o.verbose && !o.hashOnly {
		elapsed := time.Since(start)
		fmt.Fprintln(stdout)
		fmt.Fprintf(stdout, "Execution time: %s\n", formatDuration(elapsed))
		fmt.Fprintf(stdout, "Applications processed: %d\n", len(res.Hashes))
	}
	return nil
}

// printGraph renders the fixed dependency tree. It does not validate dependency
// existence or cycles.
func printGraph(stdout io.Writer, graph *yeth.Graph) {
	fmt.Fprintln(stdout, "Dependency graph:")
	fmt.Fprintln(stdout)

	for _, app := range graph.Apps() {
		fmt.Fprintln(stdout, app.Name)
		deps := app.Dependencies
		if len(deps) == 0 {
			fmt.Fprintln(stdout, "  └─ (no dependencies)")
		} else {
			for i, dep := range deps {
				prefix := "  ├─ "
				if i == len(deps)-1 {
					prefix = "  └─ "
				}
				if dep.Kind == yeth.DependencyApp {
					fmt.Fprintf(stdout, "%s%s (app)\n", prefix, dep.Name)
				} else {
					kind := "file"
					if info, err := os.Stat(dep.Path); err == nil && info.IsDir() {
						kind = "dir"
					}
					fmt.Fprintf(stdout, "%s%s (%s)\n", prefix, dep.Name, kind)
				}
			}
		}
		fmt.Fprintln(stdout)
	}
}

// runBenchmark re-runs New + Discover + hashing for each iteration and reports
// statistics.
func runBenchmark(ctx context.Context, o *options, stdout, stderr io.Writer) error {
	n := o.bench
	fmt.Fprintf(stdout, "Running benchmark with %d iterations...\n", n)

	var times []time.Duration
	var appsCount int

	for i := 1; i <= n; i++ {
		start := time.Now()

		engine, err := yeth.New(yeth.Options{Root: o.root, Concurrency: o.jobs})
		if err != nil {
			return err
		}
		graph, err := engine.Discover(ctx)
		if err != nil {
			return err
		}
		if len(graph.Apps()) == 0 {
			return yeth.ErrNoApplications
		}
		// The legacy binary reports the discovered application count, not the
		// hashed set, so --app still shows the whole graph size.
		if i == 1 {
			appsCount = len(graph.Apps())
		}

		if _, err := hashFor(ctx, o, graph); err != nil {
			return err
		}
		elapsed := time.Since(start)
		times = append(times, elapsed)

		fmt.Fprintf(stderr, "\r%d/%d", i, n)

		if o.verbose {
			fmt.Fprintf(stdout, "Iteration %d: %s\n", i, formatDuration(elapsed))
		}
	}
	fmt.Fprintln(stderr)

	printBenchmark(stdout, n, appsCount, times)
	return nil
}

// hashFor hashes all apps or a single app depending on --app.
func hashFor(ctx context.Context, o *options, graph *yeth.Graph) (*yeth.Result, error) {
	if o.app != "" {
		return graph.HashesFor(ctx, o.app)
	}
	return graph.Hashes(ctx)
}

// printBenchmark writes the statistics block. Even N averages the two middle
// durations; standard deviation is the population value.
func printBenchmark(stdout io.Writer, n int, appsCount int, times []time.Duration) {
	median, min, max, total, mean, stdDev := summarize(times)

	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "Benchmark results:")
	fmt.Fprintf(stdout, "  Iterations: %d\n", n)
	fmt.Fprintf(stdout, "  Applications processed: %d\n", appsCount)
	fmt.Fprintf(stdout, "  Average time: %s\n", formatDuration(time.Duration(mean)))
	fmt.Fprintf(stdout, "  Median time: %s\n", formatDuration(median))
	fmt.Fprintf(stdout, "  Min time: %s\n", formatDuration(min))
	fmt.Fprintf(stdout, "  Max time: %s\n", formatDuration(max))
	fmt.Fprintf(stdout, "  Standard deviation: %s\n", formatDuration(time.Duration(stdDev)))
	fmt.Fprintf(stdout, "  Total time: %s\n", formatDuration(total))
}

// summarize returns the median, min, max, total, mean (nanoseconds), and
// population standard deviation (nanoseconds).
func summarize(times []time.Duration) (median, min, max, total time.Duration, mean, stdDev float64) {
	min = times[0]
	max = times[0]
	total = 0
	var sum float64
	for _, t := range times {
		if t < min {
			min = t
		}
		if t > max {
			max = t
		}
		total += t
		sum += float64(t)
	}
	mean = sum / float64(len(times))

	sorted := make([]time.Duration, len(times))
	copy(sorted, times)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	if len(sorted)%2 == 0 {
		median = (sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2
	} else {
		median = sorted[len(sorted)/2]
	}

	var sq float64
	for _, t := range times {
		diff := float64(t) - mean
		sq += diff * diff
	}
	stdDev = math.Sqrt(sq / float64(len(times)))
	return median, min, max, total, mean, stdDev
}

// formatDuration renders a duration with two decimals, choosing the unit like
// the original output.
func formatDuration(d time.Duration) string {
	ns := float64(d)
	switch {
	case d < time.Microsecond:
		return fmt.Sprintf("%.2fns", ns)
	case d < time.Millisecond:
		return fmt.Sprintf("%.2fµs", ns/1e3)
	case d < time.Second:
		return fmt.Sprintf("%.2fms", ns/1e6)
	default:
		return fmt.Sprintf("%.2fs", ns/1e9)
	}
}
