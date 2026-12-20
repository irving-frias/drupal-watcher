# Drupal Watcher — Project Guide

<!-- codebase-memory-mcp:start -->
# Codebase Knowledge Graph (codebase-memory-mcp)

This project uses codebase-memory-mcp to maintain a knowledge graph of the codebase.
ALWAYS prefer MCP graph tools over grep/glob/file-search for code discovery.

## Priority Order
1. `search_graph` — find functions, classes, routes, variables by pattern
2. `trace_path` — trace who calls a function or what it calls
3. `get_code_snippet` — read specific function/class source code
4. `query_graph` — run Cypher queries for complex patterns
5. `get_architecture` — high-level project summary

## When to fall back to grep/glob
- Searching for string literals, error messages, config values
- Searching non-code files (Dockerfiles, shell scripts, configs)
- When MCP tools return insufficient results

## Examples
- Find a handler: `search_graph(name_pattern=".*OrderHandler.*")`
- Who calls it: `trace_path(function_name="OrderHandler", direction="inbound")`
- Read source: `get_code_snippet(qualified_name="pkg/orders.OrderHandler")`
<!-- codebase-memory-mcp:end -->

## Commands
- **Test all**: `go test ./...`
- **Test source only**: `go test ./internal/... ./pkg/...`
- **Test tests/ only**: `go test ./tests/...`
- **Fresh test**: `go test -count=1 ./...`
- **Race + coverage**: `go test -race -count=1 -covermode=atomic -coverprofile=coverage.out ./...`
- **Vet**: `go vet ./...`
- **Lint**: `golangci-lint run ./...` (`.golangci.yml`, standard linters; CI pins v2.16.0)
- **Build**: `go build -o drupal-watcher ./cmd/drupal-watcher`
- **Run**: `./bin/drupal-watcher <command>` or `go run ./cmd/drupal-watcher <command>`

## Project map
- `project_map.md` — Full dependency graph, data flow, file tree, and exported functions index. **AI agents should read this first** for project orientation
- `scripts/project_map.sh` — Regenerates `project_map.md` from source

## Project structure
- `bin/drupal-watcher` — PHP launcher (`#!/usr/bin/env php`), calls `install.php` then execs Go binary
- `bin/install.php` — Binary downloader (vendor/bin entry managed by Composer via the `bin` field in `composer.json`); verifies the release `.sha256` before downloading/installing, installs atomically (temp extraction on Windows), and validates supported platforms. `DRUPAL_WATCHER_SKIP_CHECKSUM=1` is only for legacy releases without checksums.
- `cmd/drupal-watcher/main.go` — Modular entry point with DI container + module system; supports `--json`/`--no-tui`/`--no-color`, `validate --json`, and headless streaming
- `internal/app/` — DI setup (`Setup()`/`Shutdown()` via `samber/do/v2`), typed wrappers (`app.WorkDir`, `app.DrupalRoot`), `EventBus`
- `internal/app/modules/` — Built-in modules (config, watcher, executor, orchestrator, ui)
- `internal/app/modules/orchestrator/engine.go` — Engine with EventBus, `EngineConfig`, `NewEngine`, lint toggle (`LintAvailable`, `LintEnabled`, `SetLintEnabled`), per-file lint timeout, lazy rebuild
- `internal/app/modules/orchestrator/register.go` — `buildLintCheckers` builds custom/integrated lint checkers even when `skipLint` starts disabled
- `internal/app/modules/ui/headless.go` — `RunHeadlessOn` streams engine events as plain text or NDJSON
- `internal/config/config.go` — `Manager` struct with per-root cache, config load/save (YAML camelCase via yaml.v3), Drupal root detection, PID management, `LintCommands`, `LintTimeoutMs`, `PostClearCommands`
- `internal/drush/drush.go` — Drush command resolution and execution, `DrushConfig` interface, `postClearCommands`
- `internal/ui/` — Bubble Tea TUI (model, view, update, styles, messages, powermode, drupal_logo); commands include `copy`, `lint on|off`, `twig:debug on|off`
- `internal/validate/` — `validate` command checks config, Drupal/PHP/drush/PHPCS, sites, `commandsPerPattern`, `lintCommands` (extension format + command), and `postClearCommands` (shell syntax when `sh` exists)
- `pkg/core/` — Domain interfaces (`Watcher`, `CommandExecutor`, `EventFilter`, `LintChecker`)
- `pkg/adapters/` — Adapter implementations (fsnotify, polling_watcher, hybrid_watcher, drush, regex filters, php_lint, phpcs_lint, yaml_lint, command_lint, lint_cache, logger)
- `.github/workflows/build.yml` — CI tests with `-race` + coverage, `go vet`, `golangci-lint`, `php -l bin/install.php`; release builds, SHA-256 generation (`.sha256` per asset + `SHA256SUMS`), publishing and automatic patch bump
- `.golangci.yml` — v2 config using the standard linter set

## Test structure
- `tests/` — External test packages (black-box tests, `package X_test`)
  - `tests/pkg/adapters/` — Adapter tests (drush_executor, fsnotify, php_lint, yaml_lint)
  - `tests/internal/config/` — Config manager tests
  - `tests/internal/drush/` — Drush command tests
  - `tests/internal/health/` — Health check tests
  - `tests/internal/metrics/` — Metrics collection tests
  - `tests/internal/training/` — Training suggestions tests
  - `tests/internal/utils/` — Utility function tests
- White-box tests (access unexported identifiers) stay colocated with source:
  - `pkg/adapters/lint_cache_test.go` — uses unexported `fileChecksum()`
  - `pkg/adapters/phpcs_lint_test.go` — tests `detectDrupalStandardAtRoot*`
  - `internal/app/modules/orchestrator/engine_test.go` — engine/lint/toggle/timeout tests
  - `internal/app/modules/orchestrator/register_test.go` — `buildLintCheckers`/`lintCommands` tests
  - `internal/app/modules/ui/headless_integration_test.go` — integration test: fake watcher/executor → Engine → EventBus → NDJSON
  - `internal/app/app_test.go` — `Shutdown` returns nil when there are no shutdown errors
  - `internal/ui/model_test.go` — command tests (`copy`, `lint on/off`, `twig:debug`, filters)
  - `internal/ui/powermode_test.go` — uses 10 unexported fields/methods
  - `internal/validate/validate_test.go` — uses unexported `validateCommand()`, `validLintExtension()`, `validatePostClearCommand()`, `findPHPCS()`
- Placeholder directories with doc.go templates:
  - `internal/app/modules/executor/adapters/` — future executor adapters (Docker, SSH)
  - `internal/app/modules/watcher/adapters/` — future watcher adapters (inotify, kqueue)
  - `internal/app/modules/ui/providers/cli/` — future non-interactive CLI mode

## Guidelines
- **All user-facing messages in English**
- Functions accept optional `root` parameter for testability (defaults to `os.Getwd()`)
- Caches are per-root via `map[string]*cacheEntry`; use `InvalidateConfigCache(root)` to reset
- Use `Get*` prefix for interface methods to avoid naming conflict with struct fields
- New features should register services via `do.ProvideValue` / `do.Provide` in module `Register(i do.Injector)` functions
- DI uses `samber/do/v2` — type-safe, no reflection, no codegen. `do.Injector` is the container interface. `app.Shutdown` converts the `*do.ShutdownReport` to `nil` when there are no shutdown errors.
- EventBus (`internal/app/eventbus/`) decouples modules — new consumers subscribe to topics
- PID/starttime files stored in `~/.cache/drupal-watcher/.drupal-watcher-<hash>.pid` with `0600` perms (hash based on project absolute path, supports multiple projects)
- `lintCommands` keys must be dotted extensions (`.php`, `.html.twig`); entries merge over defaults and `""` disables an extension. `validate` checks key format and executable resolution.
- `postClearCommands` run via shell after a successful clear; `validate` checks shell syntax when `sh` is available.
- **Releases**: before each release, update `composer.json` → `extra.drupal-watcher-version`. The `build.yml` workflow reads that version, builds all platforms, generates `.sha256` files + `SHA256SUMS`, creates the tag/release, and auto-bumps the patch post-release. `bin/install.php` refuses checksumless or mismatched downloads.

## DI services (samber/do/v2 types)
- `*config.Config` — Config struct (provided by config module)
- `core.Watcher` — FS/Polling/Hybrid watcher (provided by watcher module)
- `core.CommandExecutor` — Drush executor (provided by executor module)
- `*orchestrator.Engine` — Engine with EventBus (provided by orchestrator module, implements `Shutdowner`)
- `*eventbus.EventBus` — Event bus (provided at app setup, before modules)
- `app.WorkDir` — `string` wrapper (project root)
- `app.DrupalRoot` — `string` wrapper (absolute Drupal root path)

## phpcs and command linting
- `PhpCsLintChecker` in `pkg/adapters/phpcs_lint.go` — runs `phpcs` with Drupal standards
- `CommandLintChecker` in `pkg/adapters/command_lint.go` — custom `lintCommands`; supports `{file}` placeholder (or appends file), quoted args, relative binary resolution against project root/parent/`PATH`, and `WaitDelay` on cancellation
- Config fields: `lintCommands`, `lintTimeoutMs` (default 30000), `phpCsStandard`
- `phpCsStandard`: empty = `php -l`, `"auto"` = detect Drupal standard/project ruleset, `"Drupal"` / `"DrupalStrict"` = explicit standard
- Auto-detection reads `composer.json` `require.drupal/core` version constraint
- Falls back to `PhpLintChecker` (`php -l`) if `phpCsStandard` is empty
- PHPCS binary found at `vendor/bin/phpcs`, `../vendor/bin/phpcs`, or `$PATH`
- Lint toggle in TUI: `lint on|off` / `lint`; engine state is race-safe via `atomic.Bool`

## EventBus topics
- `file.change` — File change detected
- `cache.clear` — Drush cache clear executed
- `error` — Watcher or engine error

## Key types
- `config.Config` — Main configuration struct with all watcher settings (includes `SkipLint`, `LintCommands`, `LintTimeoutMs`, `PostClearCommands`, `PhpCsStandard`, `WatchMode`, `PollInterval`, `EventBufferSize`, `ShowLogo`)
- `config.Manager` — Config cache and file operations; `SaveConfig`, `SaveLogoPreference` (preserves YAML comments/casing/unknown fields)
- `drush.DrushConfig` — Interface for drush operations (satisfied by config.Config)
- `drush.DrushResult` — Result of a drush command execution
- `orchestrator.EngineConfig` — Dependency injection struct for the engine (includes `LintCheckers`, `LintTimeout`, `SkipLint`)
- `orchestrator.Engine` — Engine with `LintAvailable()`, `LintEnabled()`, `SetLintEnabled(bool)`; starts disabled when `SkipLint` is true
- `validate.Result` / `validate.Entry` — JSON-serializable validation output (`validate --json`)
- `ui.LintController` — optional `EngineInfo` extension implemented by `*orchestrator.Engine` for TUI lint toggling
- `ui.EngineInfo` — interface used by the TUI for stats, start time, and optional lint control
- `core.EngineEvent` — Event emitted on file changes / cache clears (includes `Changes int` field for batch size, used by PowerMode skull detection)
- `core.LintChecker` — Interface for syntax checking before cache clear
- `core.LintResult` — Result of a lint check (file path + error)
- `adapters.CommandLintChecker` — Custom lint command runner
- `headlessEvent` in `internal/app/modules/ui/headless.go` — NDJSON event schema (`type`, `time`, `file`, `site`, `changes`, `commands`, `exitCode`, `durationMs`, `stderr`, `error`)
- `DrupalLogo` in `internal/ui/drupal_logo.go` — Static "Drupal Watcher" text in Mathematical Bold Fraktur (Pricedown Bold style)
- `PowerMode` in `internal/ui/powermode.go` — Combo counter, energy bar, particle system, overheating levels (Normal→Warm→Hot→Power), cooldown smoke, skull of death at 50+ changes

## Particle types (powermode.go)
- `Spark` — `✦ ⚡ ★` — fast, short life (explosions)
- `Fire` — `🔥 💥 ⚡` — wavy, medium life (overheat)
- `Smoke` — `· ‧ ∘ ° ≈` — slow, long life (cooldown)

## PowerMode levels
- `Normal` (combo 0-2) — idle, no effects
- `Warm` (combo 3-5) — light particles, yellow tint
- `Hot` (combo 6-10) — fire particles, orange border
- `Power` (combo 11+) — explosions, red border
- `Cooldown` — 3s idle → blue border, ❄ icon, smoke rises
- `Skull` — 50+ changes/batch → 💀 icon, white/red flash, skull particles
