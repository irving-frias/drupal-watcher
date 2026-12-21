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
- **Fresh test**: `go test -count=1 ./...`
- **Race + coverage**: `go test -race -count=1 -covermode=atomic -coverprofile=coverage.out ./...`
- **Vet**: `go vet ./...`
- **Lint**: `golangci-lint run ./...` (`.golangci.yml`, standard linters; CI pins v2.16.0)
- **Build**: `go build -o drupal-watcher ./cmd/drupal-watcher`
- **Run**: `./bin/drupal-watcher <command>` or `go run ./cmd/drupal-watcher <command>`
- **Benchmarks**: `go test -run '^$' -bench . -benchmem ./internal/app/modules/orchestrator ./internal/app/eventbus ./pkg/adapters`
- **PHP installer tests**: `php -l bin/install.php && php -l bin/install_test.php && php bin/install_test.php`
- **Project map**: `./scripts/project_map.sh` (regenerates `project_map.md`; CI fails on drift)
- **Vulnerability check**: `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...` (requires a patched Go 1.26.x toolchain)

## Project map
- `project_map.md` — Full dependency graph, file tree, and exported functions index. **AI agents should read this first** for project orientation
- `scripts/project_map.sh` — Regenerates `project_map.md` from source

## Project structure
- `bin/drupal-watcher` — PHP launcher (`#!/usr/bin/env php`); runs `install.php` on every launch (quick marker check, no network when current) then execs Go binary
- `bin/install.php` — Binary downloader (vendor/bin entry managed by Composer via the `bin` field in `composer.json`); selects the release tag from `DRUPAL_WATCHER_VERSION`, the package's `extra.drupal-watcher-version`, or the latest GitHub release; verifies the release `.sha256` before downloading/installing, installs atomically (temp extraction on Windows), and validates supported platforms. `DRUPAL_WATCHER_SKIP_CHECKSUM=1` is only for legacy releases without checksums. Defines `DRUPAL_WATCHER_INSTALL_LIB_ONLY` to load functions without downloading.
- `bin/install_test.php` — Standalone PHP assertions for `install.php` (no PHPUnit/network needed): platform mapping, checksum parsing/matching, skip flag, version marker, vendor bin discovery, cleanup.
- `cmd/drupal-watcher/main.go` — Modular entry point with DI container + module system; supports `--json`/`--no-tui`/`--no-color`/`--dry-run`, `validate --json/--strict`, `init [--force]`, and headless streaming (writes to the provided stdout writer)
- `internal/app/` — DI setup (`Setup()`/`Shutdown()` via `samber/do/v2`), typed wrappers (`app.WorkDir`, `app.DrupalRoot`, `app.DryRun`), `EventBus`
- `internal/app/modules/register.go` — Provides `app.DryRun`, `*config.Config`, `core.Watcher`, and `core.CommandExecutor` (swaps in `adapters.DryRunExecutor` for `--dry-run`)
- `internal/app/modules/orchestrator/engine.go` — Engine with EventBus, `EngineConfig`, `NewEngine`, lint toggle (`LintAvailable`, `LintEnabled`, `SetLintEnabled`), per-file lint timeout, lazy rebuild; `resolveCommand` single-pass longest-suffix lookup; `lintCheckerIndex` precomputed per-Engine lint checker lookup; hot config reload (`ReloadedConfig`, `ReloadConfig`, `cfgMu`, `ConfigReloader`/`ConfigReloadInterval` polling)
- `internal/app/modules/orchestrator/register.go` — Provides `*orchestrator.Engine`, builds lint checkers even when `skipLint` starts disabled, and wires `newConfigReloader` (content-signature polling, field diff, dry-run preservation)
- `internal/app/modules/ui/headless.go` — `RunHeadlessTo`/`RunHeadlessOn` stream engine events as plain text or NDJSON (dry-run clears show `dry-run` and `dryRun:true`; config reloads use type `config` with `message` or `error`)
- `internal/app/modules/ui/register.go` — Provides the Bubble Tea TUI and bridges EventBus topics to the UI
- `internal/config/config.go`, `internal/config/pid_*.go` — `Manager` struct with per-root cache, `LoadConfig`/`LoadConfigFresh` (fresh read without cache or side effects, for hot reload), config load/save (YAML camelCase via yaml.v3), atomic writes (`writeFileAtomic`), `RawConfigSettings`, `SaveConfig`, `SaveLogoPreference`, Drupal root detection, atomic single-instance PID management (`WritePid` returns `ErrAlreadyRunning`), `LintCommands`, `LintTimeoutMs`, `PostClearCommands`
- `internal/drupal/profile.go` — Drupal/Drush/PHP/runner detection (Drupal 7–12)
- `internal/drush/` — Drush resolution/execution (`drush.go`), `DrushConfig` interface, post-clear commands and multi-site aliases (`sites.go`)
- `internal/health/`, `internal/metrics/`, `internal/training/` — Liveness heartbeat, runtime statistics, and context-aware training suggestions
- `internal/ui/` — Bubble Tea TUI (model, view, update, styles, messages, powermode, drupal_logo); commands include `copy`, `lint on|off`, `twig:debug on|off`
- `internal/utils/` — Colors and formatting helpers
- `internal/validate/` — `validate` command checks config, Drupal/PHP/drush/PHPCS, sites, `commandsPerPattern`, `lintCommands` (extension format + command), and `postClearCommands` (shell syntax when `sh` exists); `ValidateWithOptions`/`Options{Strict}` treats `Entry.Warning` entries as errors
- `docs/CLI.md` — CLI contract: commands, flags, exit codes, plain/NDJSON event schema, and `validate --json` output
- `docs/PERFORMANCE.md` — Benchmark commands, before/after results, and lint lookup index design notes
- `docs/RELEASE.md` — Version source of truth, CI build/release stages, checksums, installer verification, and post-release checklist
- `internal/app/version.go` — `PkgVersion()` returns the version injected at build time (`-ldflags -X ...internal/app.buildVersion=...`) or falls back to `composer.json`; release binaries report the tag outside a project root
- `internal/xdebug/detect.go` — Runner-aware Xdebug detection/disable (DDEV, Lando, host PHP) returning real errors when automatic disable is unavailable
- `pkg/core/` — Domain interfaces (`Watcher`, `CommandExecutor`, `EventFilter`, `LintChecker`) and models
- `pkg/adapters/` — Adapter implementations (fsnotify, polling_watcher, hybrid_watcher, drush_executor, dry_run_executor, regex_filter, php_lint, phpcs_lint, yaml_lint, yaml_schema, command_lint, lint_cache, slog_logger)
- `.github/workflows/build.yml` — CI tests with `-race` + coverage, 60% coverage threshold, `test-macos` job (`macos-15-intel`), `project_map.md` drift check, `go vet`, `golangci-lint`, `govulncheck`, binary smoke test, PHP installer lint/tests; release builds, SHA-256 generation (`.sha256` per asset + `SHA256SUMS`), publishing and automatic patch bump
- `.github/dependabot.yml` — Weekly grouped PRs for Go modules and GitHub Actions, plus Composer metadata
- `.golangci.yml` — v2 config using the standard linter set

## Test structure
- No `tests/` directory: all Go tests are colocated with their package as `_test.go`, using `testdata/` fixtures where needed.
- Representative test files:
  - `cmd/drupal-watcher/main_test.go` — CLI flags, `validate --json/--strict`, `init`, `--dry-run` streaming, exit codes, headless fallback
  - `internal/app/app_test.go` — `Shutdown` returns nil when there are no shutdown errors
  - `internal/app/eventbus/bus_test.go` — publish ordering, backpressure, concurrency
  - `internal/app/modules/orchestrator/engine_test.go` — engine/lint/toggle/timeout/lifecycle tests, `lintCheckerIndex` parity and concurrency tests, `ReloadConfig`/config polling tests
  - `internal/app/modules/orchestrator/engine_bench_test.go` — command/lint/site resolution benchmarks
  - `internal/app/modules/orchestrator/register_test.go` — `buildLintCheckers`/`lintCommands` tests, `diffConfigFields`/`newConfigReloader` tests
  - `internal/app/eventbus/bus_bench_test.go` — publish hot-path benchmark (pre-boxed event)
  - `internal/app/modules/ui/headless_test.go` — plain/NDJSON event formatting (including dry-run and config reload) and unsubscribe-on-exit tests
  - `internal/app/modules/ui/headless_integration_test.go` — integration test: fake watcher/executor → Engine → EventBus → NDJSON
  - `internal/config/config_test.go` — config load/save, migrations, Drupal 7–12 defaults
  - `internal/drupal/profile_test.go` — version/runner detection and parsing
  - `internal/drush/` — executor, notifications, post-clear commands and site resolution
  - `internal/health/`, `internal/metrics/`, `internal/training/`, `internal/utils/`, `internal/validate/` — package behavior tests (validation, strict warnings, multi-site)
  - `internal/ui/model_test.go` — command tests (`copy`, `lint on/off`, `twig:debug`, filters) and config reload event rendering
  - `internal/ui/powermode_test.go` — PowerMode state and particles
  - `pkg/adapters/*_test.go` — watcher (including dynamic `Add`/`Remove` routes), lint checker, cache, filter and command runner tests; `regex_filter_bench_test.go` and `lint_cache_bench_test.go` benchmarks
  - `bin/install_test.php` — standalone installer assertions (run with `php bin/install_test.php`)

## Guidelines
- **All user-facing messages in English**
- Functions accept optional `root` parameter for testability (defaults to `os.Getwd()`)
- Caches are per-root via `map[string]*cacheEntry`; use `InvalidateConfigCache(root)` to reset
- Config writes (`SaveConfig`, YAML saves, `SaveLogoPreference`) use `writeFileAtomic` (temp file + rename) so crashes cannot leave partial configs
- `validate` checks explicit raw config values (`watchMode` enum and positive `debounce`/`pollInterval`/`lintTimeoutMs`/`eventBufferSize`) via `RawConfigSettings` without changing runtime defaults; command-bearing fields trust model is documented in `SECURITY.md`
- Use `Get*` prefix for interface methods to avoid naming conflict with struct fields
- New features should register services via `do.ProvideValue` / `do.Provide` in module `Register(i do.Injector)` functions
- DI uses `samber/do/v2` — type-safe, no reflection, no codegen. `do.Injector` is the container interface. `app.Shutdown` converts the `*do.ShutdownReport` to `nil` when there are no shutdown errors.
- EventBus (`internal/app/eventbus/`) decouples modules — new consumers subscribe to topics; use `SubscribeCancelable` when a consumer has a bounded lifetime and must unsubscribe on exit
- PID/starttime files stored in `~/.cache/drupal-watcher/.drupal-watcher-<hash>.pid` with `0600` perms (hash based on project absolute path, supports multiple projects)
- `lintCommands` keys must be dotted extensions (`.php`, `.html.twig`); entries merge over defaults and `""` disables an extension. `validate` checks key format and executable resolution.
- `postClearCommands` run via shell after a successful clear; `validate` checks shell syntax when `sh` is available.
- Hot-path helpers stay allocation-free where practical (`EventBus.Publish`, `PatternFilter.ShouldProcess`, Engine lint lookup); `resolveCommand` uses a single pass with no per-call sort. Re-run benchmarks before committing performance-sensitive changes and update `docs/PERFORMANCE.md`.
- `Engine.lintCheckerForFile` caches its `lintCheckerIndex` under `cfgMu`; `ReloadConfig` resets it when `LintCheckers` changes. Live config fields (`Routes`, `Patterns`, `ExcludePatterns`, `CommandsPerPattern`, `LintCheckers`, `LintTimeout`, `SkipLint`, `ResolvedSites`, `DrupalRoot`, `Executor`, `SiteExecutorFactory`) are read under `cfgMu.RLock()` and replaced under `cfgMu.Lock()`.
- Config hot reload polls `configs/config.yaml`/`watcher.config.json` by SHA-256 signature (`newConfigReloader`), applies live fields, updates watcher routes via `Add`/`Remove`, and publishes `config.reload`. `watchMode`, `pollInterval`, and `eventBufferSize` are restart-required; `showLogo` is ignored; invalid config reports one error per content signature and keeps the previous config. A manual `lint on/off` toggle is preserved unless `skipLint` changed.
- `--dry-run` swaps in `adapters.DryRunExecutor` (no drush, no `postClearCommands`); lint checks still run. `init` refuses to overwrite existing `configs/config.yaml` or a legacy `watcher.config.json` unless `--force` is passed and writes atomically via `Manager.SaveYAMLConfig`.
- **Releases**: before each release, update `composer.json` → `extra.drupal-watcher-version`. The `build.yml` workflow reads that version, builds all platforms with `-ldflags -X ...internal/app.buildVersion=<version>`, generates `.sha256` files + `SHA256SUMS` for the five archives, creates the tag/release, and auto-bumps the patch post-release. `bin/install.php` refuses checksumless or mismatched downloads. See `docs/RELEASE.md` for the full checklist.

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
- `config.reload` — Configuration reloaded successfully or failed

## Key types
- `config.Config` — Main configuration struct with all watcher settings (includes `SkipLint`, `LintCommands`, `LintTimeoutMs`, `PostClearCommands`, `PhpCsStandard`, `WatchMode`, `PollInterval`, `EventBufferSize`, `ShowLogo`)
- `config.Manager` — Config cache and file operations; `SaveConfig`, `SaveLogoPreference` (preserves YAML comments/casing/unknown fields)
- `drush.DrushConfig` — Interface for drush operations (satisfied by config.Config)
- `drush.DrushResult` — Result of a drush command execution
- `orchestrator.EngineConfig` — Dependency injection struct for the engine (includes `LintCheckers`, `LintTimeout`, `SkipLint`, `ConfigReloader`, `ConfigReloadInterval`)
- `orchestrator.Engine` — Engine with `LintAvailable()`, `LintEnabled()`, `SetLintEnabled(bool)`, `ReloadConfig(ReloadedConfig)`; starts disabled when `SkipLint` is true
- `orchestrator.ReloadedConfig` — Live config payload applied by `ReloadConfig` (`Changed`/`RestartRequired` field lists, optional `SkipLint`)
- `validate.Result` / `validate.Entry` — JSON-serializable validation output (`validate --json`)
- `ui.LintController` — optional `EngineInfo` extension implemented by `*orchestrator.Engine` for TUI lint toggling
- `ui.EngineInfo` — interface used by the TUI for stats, start time, and optional lint control
- `core.EngineEvent` — Event emitted on file changes / cache clears / config reloads (includes `Changes int` for batch size, used by PowerMode skull detection, `DryRun bool` for simulated clears, and `Message string` for config reload summaries)
- `core.ExecutionResult` — Executor result including `DryRun bool`
- `app.DryRun` — typed DI flag set by `modules.RegisterDryRun(dryRun)`; when true `RegisterExecutor` and the multi-site `SiteExecutorFactory` use `adapters.DryRunExecutor`
- `validate.Options` / `validate.Entry.Warning` — `validate --strict` treats warning entries as failures; JSON warning field is `warning:true` (omitempty)
- `initResult` in `cmd/drupal-watcher/main.go` — `init --json` schema (`path`, `created`, `overwritten`, `drupalRoot`, `drupalVersion`, `runner`)
- `core.LintChecker` — Interface for syntax checking before cache clear
- `core.LintResult` — Result of a lint check (file path + error)
- `adapters.CommandLintChecker` — Custom lint command runner
- `headlessEvent` in `internal/app/modules/ui/headless.go` — NDJSON event schema (`type`, `time`, `file`, `site`, `changes`, `commands`, `exitCode`, `durationMs`, `stderr`, `dryRun`, `message`, `error`); `type` is `change`, `clear`, `error`, or `config`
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
