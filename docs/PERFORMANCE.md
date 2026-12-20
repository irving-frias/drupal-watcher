# Performance Notes

This document records the hot-path benchmarks added to Drupal Watcher and the
effect of the Phase 3 optimizations. Benchmarks live next to the code and can be
run at any time.

## Running benchmarks

```bash
go test -run '^$' -bench . -benchmem ./internal/app/modules/orchestrator
go test -run '^$' -bench . -benchmem ./internal/app/eventbus ./pkg/adapters
```

Use `-count=3` or `-count=5` and `golang.org/x/perf/cmd/benchstat` when
comparing before/after changes. Do not compare benchmark numbers across
machines; regenerate local baselines before deciding whether a change is a
regression.

## Measured results

Environment: darwin/amd64, Intel Core i9-9880H @ 2.30 GHz, Go 1.26.x, three
runs per benchmark (`-count=3`). Numbers are ranges across runs.

| Benchmark | Before | After | Notes |
|---|---|---|---|
| `BenchmarkResolveCommand` | 2.47–2.53 µs/op, 2272 B/op, 10 allocs/op | 0.34–0.38 µs/op, 24 B/op, 1 alloc/op | ~7× faster; one allocation is the returned `strings.Fields` slice |
| Engine lint lookup | ~0.20–0.22 µs/op (`lintCheckerForFile`), 0 allocs/op | 0.039 µs/op (`Engine.lintCheckerForFile`), 0 allocs/op | ~5× faster via precomputed `lintCheckerIndex` |
| `BenchmarkLintCheckerForFile` | 0.19–0.22 µs/op, 0 allocs/op | 0.20–0.22 µs/op, 0 allocs/op | Standalone helper kept unchanged for direct callers |
| `BenchmarkAffectedSites` | 0.35–0.38 µs/op, 176 B/op, 5 allocs/op | unchanged | Measured baseline; not part of this pass |
| `BenchmarkPublish` | 22–25 ns/op, 0 B/op, 0 allocs/op | 22–25 ns/op, 0 B/op, 0 allocs/op | Copy-on-write subscriptions add no cost to publish |
| `BenchmarkPatternFilter` | 42–44 ns/op, 0 allocs/op | unchanged | Measured baseline |
| `BenchmarkCachingLintChecker` | 20.2–21.0 µs/op, 1209 B/op, 11 allocs/op | unchanged | Cache-hit path with file stat/read/hash; measured baseline |

`BenchmarkPublish` pre-boxes the event into an `any` before timing so it does
not measure the interface conversion in the benchmark itself. Subscription
slices are replaced copy-on-write; `Publish` takes a read lock to snapshot the
slice and invokes handlers outside the lock with zero allocations.

## Changes

### Command resolution

`resolveCommand` previously built a slice of every `commandsPerPattern` entry
and sorted it by pattern length on every file. It now performs one map pass,
tracking the longest matching suffix, and only allocates the final argument
slice from `strings.Fields`. Matching semantics are unchanged: the longest
configured suffix wins and an unmatched file falls back to `cr`.

### Engine lint lookup

The engine resolves a `core.LintChecker` for each changed file before linting.
`lintCheckerIndex` (built once per `Engine` with `sync.Once`) groups configured
keys at construction time:

- compound suffixes (e.g. `.html.twig`, `.info.yml`) are indexed by their final
  extension and checked longest-first;
- simple dotted extensions (e.g. `.php`) are resolved by direct map lookup;
- non-dotted keys are checked afterwards;
- legacy `.info` files fall back to the `.yml` checker.

The precomputed index replaces a full scan of the checker map per file and is
safe for concurrent lookups. Configure `LintCheckers` before starting the
engine; callers that mutate the map must create a new `Engine`.
`TestLintCheckerIndexMatchesLinearLookup` verifies that the indexed lookup
returns the same checker as the original linear helper for every extension
shape.

### Memory and allocation notes

The benchmark suite reports allocations via `-benchmem` so regressions in the
per-file hot path are visible. `BenchmarkPublish`, `BenchmarkPatternFilter`,
and both lint lookup benchmarks should remain at 0 allocs/op. If a change adds
allocations, run the orchestrator, eventbus, and adapters benchmarks with
`-count=5` before and after to quantify the impact.
