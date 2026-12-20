# Contributing

Thanks for your interest in contributing to Drupal Watcher.

## Getting started

Requires Go 1.26+. Clone the repo and run:

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
golangci-lint run ./...
go build -o drupal-watcher ./cmd/drupal-watcher
```

If you touch `bin/install.php`, run the PHP checks:

```bash
php -l bin/install.php
php -l bin/install_test.php
php bin/install_test.php
```

Benchmark commands and baseline results are documented in
[docs/PERFORMANCE.md](docs/PERFORMANCE.md). The release workflow, checksum
generation, and installer behavior are documented in
[docs/RELEASE.md](docs/RELEASE.md).

## Architecture

See the [Architecture section in README.md](README.md#architecture) for the ports & adapters layout, DI container, and EventBus flow.

Key points:

- `cmd/drupal-watcher/` — production binary entry point
- `internal/app/` — DI setup via `samber/do/v2`, EventBus, module registration and lifecycle
- `internal/app/modules/` — orchestrator and UI modules; config/watcher/executor services are registered in `modules/register.go`
- `pkg/core/` — domain interfaces (`Watcher`, `CommandExecutor`, `EventFilter`, `LintChecker`) and models
- `pkg/adapters/` — adapter implementations (fsnotify, polling, hybrid watchers, drush executor, lint checkers, filters)
- `internal/config/`, `internal/drupal/`, `internal/drush/`, `internal/validate/`, `internal/ui/` — config, detection, execution, validation, and TUI

## Adding a feature

New services should be registered with `samber/do/v2` from a module `Register(i do.Injector) error` function (see `internal/app/modules/register.go` and `internal/app/modules/orchestrator/register.go`):

```go
do.ProvideValue(i, service)
```

Dependencies are resolved with `do.MustInvoke[T](i)`. Long-running services implement `Shutdowner` / `Shutdown()` so `app.Shutdown` can stop them gracefully. New consumers should subscribe to EventBus topics rather than depending on other modules directly.

## Guidelines

- **All user-facing messages in English**
- Functions accept an optional `root` parameter for testability (defaults to `os.Getwd()`)
- Use the `Get*` prefix for interface methods to avoid conflicts with struct fields
- Caches are per-root via `map[string]*cacheEntry`; use `InvalidateConfigCache(root)` to reset
- Tests live next to the code as `_test.go` files; use `testdata/` fixtures where needed

## Before submitting

1. Run `go vet ./...` — no warnings
2. Run `golangci-lint run ./...` — 0 issues
3. Run `go test -race -count=1 ./...` — all tests pass
4. If you touched `bin/install.php`, run `php bin/install_test.php` — all assertions pass
5. Run `./scripts/project_map.sh` and commit `project_map.md` if the source tree changed
6. If you added a flag, update the CLI docs in `README.md` and `docs/CLI.md`
7. If you added a config field, update the config docs in `README.md`
8. For hot-path changes, compare benchmarks with `-count=5` and update `docs/PERFORMANCE.md`

## Commit style

Use conventional commit messages when possible:

```
feat: add twig debug mode toggling
fix: handle empty routes in config
docs: update watch mode documentation
refactor: extract drush path resolution
```

## Code of Conduct

This project follows the [Contributor Covenant](CODE_OF_CONDUCT.md). By participating, you agree to uphold its guidelines.
