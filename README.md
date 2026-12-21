# Drupal Watcher

File watcher for Drupal development. Monitors custom modules and themes and auto-runs `drush` cache clears whenever a file changes. Works with DDEV, Lando, and any local environment.

## Requirements

- **PHP 8.1+** (for Composer-based install)
- **Drush** installed in your Drupal project (or available through DDEV/Lando)
- **Drupal 7 through 12** are supported; versions, drush binaries, and cache commands are detected/adapted automatically

> Go is **not required**. The binary is auto-downloaded during `composer install`.

> **Development tool only.** Install with `--dev` to exclude from production deployments via `composer install --no-dev`.

## Installation

```bash
composer require --dev irving-frias/drupal-watcher
vendor/bin/drupal-watcher help
```

On first run, the PHP launcher downloads the correct binary for your OS/architecture from GitHub Releases. No compilation needed. Downloads are verified against the SHA-256 checksum published with each release, and installation aborts if verification fails. The installer uses `extra.drupal-watcher-version` from the installed package as the default release tag; set `DRUPAL_WATCHER_VERSION=1.2.96` to override it for pinning or rollback. `DRUPAL_WATCHER_SKIP_CHECKSUM=1` disables verification only for legacy releases that do not publish checksums and is not recommended.

> If `vendor/bin/drupal-watcher` doesn't exist (e.g. on Windows), use the full path: `vendor/irving-frias/drupal-watcher/bin/drupal-watcher`

### Manual download

Download the binary for your platform from [GitHub Releases](https://github.com/irving-frias/drupal-watcher/releases), make it executable, and run it from your Drupal project root. Each release includes per-asset `.sha256` files and a combined `SHA256SUMS` file for manual verification.

## Quick Start

```bash
cd /path/to/drupal/project
vendor/bin/drupal-watcher start
```

On first run, a `configs/config.yaml` is auto-created with defaults. To create it explicitly (for example, before committing it or before the first start), run `vendor/bin/drupal-watcher init`; use `init --force` to overwrite an existing file. Edit it to customize routes, patterns, and cache clear commands. Supported settings can also be overridden via environment variables (e.g. `DRUPAL_WATCHER_DEBOUNCE=150`).

You can validate your configuration and environment with:

```bash
vendor/bin/drupal-watcher validate
```

This checks YAML syntax, Drupal root, detected Drupal/PHP/Drush versions, runner (DDEV/Lando), watched routes, drush, PHPCS, sites, `commandsPerPattern`, `lintCommands` (including extension key format and executable availability), `postClearCommands` (including shell syntax where `sh` is available), and explicit runtime config values (`watchMode` enum; positive `debounce`, `pollInterval`, `lintTimeoutMs`, and `eventBufferSize`). Use `vendor/bin/drupal-watcher validate --json` for machine-readable output in CI, and `validate --strict` to treat warnings (such as a legacy JSON config without `configs/config.yaml` or an undetected Drupal version) as failures.

The TUI opens automatically. Events appear in real-time, and you can type commands at the prompt:

```
  ● drupal-watcher  PID: 12345  Uptime: 5m
  Memory: 2.1 MB ▂▃▄▅▆▇█  |  Changes: 14  |  Clears: 3  |  ⚡ x5  ▓▓▓▓░░░░  |  site1: 2  site2: 1

  ┌──────────────────────────────────────────────────────────────┐
  │ 10:00:01  ℹ  Waiting for file changes...                     │
  │ 10:02:15  ℹ  Change detected: docroot/modules/custom/foo.module │
  │ 10:02:16  ✔  drush cc plugin (312ms, exit 0)                │
  │ 10:03:22  ✖  Error in docroot/modules/custom/bad.php:       │
  │            PHP Parse error: syntax error, unexpected ...     │
  └──────────────────────────────────────────────────────────────┘

  ┌──────────────────────────────────────────────────────────────┐
  > help                                                         │
  └──────────────────────────────────────────────────────────────┘
```

The watcher opens the TUI for both `start` and `watch`.

## Commands

| Command              | Description                              |
|----------------------|------------------------------------------|
| `start` / `watch`    | Start watching and open the TUI          |
| `validate [root]`    | Validate config, paths, drush, PHPCS, and lint commands (`--json`, `--strict`) |
| `init [root]`        | Create `configs/config.yaml` with detected defaults (`--force` overwrites) |
| `version`            | Show version and Go runtime              |
| `help`               | Show usage information                   |

## Options

| Argument or flag       | Description                                      |
|------------------------|--------------------------------------------------|
| `[root]`               | Project root when passed as the first argument (default: current directory) |
| `--no-tui` / `--plain` | Disable the TUI and stream plain-text events     |
| `--json`               | Stream events as NDJSON (implies `--no-tui`) or print `validate`/`init` output as JSON |
| `--dry-run`            | Simulate cache clears without executing drush or post-clear commands |
| `--strict`             | Treat `validate` warnings as errors (`validate` only) |
| `--force`              | Overwrite an existing `configs/config.yaml` (`init` only) |
| `--no-color`           | Disable colors (also honors `NO_COLOR`)          |
| `--help` / `-h`        | Show help                                        |
| `--version` / `-V`     | Show version and Go runtime                      |

See [docs/CLI.md](docs/CLI.md) for the complete CLI contract (flags, exit codes, plain-text/NDJSON event schema, and `validate --json`).

### Headless mode

When stdout is not a terminal, or when `--no-tui`/`--json` is passed, the watcher skips the TUI and streams events as plain text or NDJSON (one JSON object per line) — useful for CI, Docker, and scripted workflows:

```bash
vendor/bin/drupal-watcher start --json
```

```json
{"type":"change","time":"2026-01-02T15:04:05Z","file":"web/modules/custom/foo/foo.module","changes":1}
{"type":"clear","time":"2026-01-02T15:04:05Z","commands":"cc plugin","durationMs":312}
```

Add `--dry-run` to simulate cache clears while exercising file watching and routing; drush and `postClearCommands` are never executed, and clear events are marked `"dryRun":true` (plain text shows `(dry-run, exit 0)`):

```bash
vendor/bin/drupal-watcher start --json --dry-run
```

Watcher behavior is configured in `configs/config.yaml` and through the supported environment variables below. To run against another project, pass its root directly:

```bash
vendor/bin/drupal-watcher /var/www/html
```

Set `notify: true` in `configs/config.yaml` to send a native desktop notification after each successful cache clear. Notifications use the `beeep` Go library on macOS, Linux, and Windows.

## TUI Commands

While the TUI is running, type commands at the prompt:

| Command                       | Description                               |
|-------------------------------|-------------------------------------------|
| `status`                      | Show PID, counts, errors, filters, log state, root, and memory |
| `stats`                       | Show cache clear counts per site          |
| `filter <site>`               | Filter events by site name (legacy shorthand) |
| `filter site <name>`          | Filter events by site name                |
| `filter ext <.ext>`           | Filter events by file extension (e.g. `.twig`) |
| `filter type <kind>`          | Filter by event type: `change`, `clear`, `error` |
| `filter clear` / `filter`     | Remove all active filters                 |
| `clear`                       | Clear the event log                       |
| `copy`                        | Copy the last error, last clear output, or event to the clipboard |
| `pause` / `resume`            | Pause or resume event log updates         |
| `lint on` / `lint off` / `lint` | Enable/disable linting for this session (or show state) |
| `twig:debug on` / `twig:debug off` | Toggle Twig debug mode via `drush twig:debug` |
| `help`                        | Show available commands and keybinds      |
| `star`                        | Open GitHub repo in browser               |
| `dismiss`                     | Hide the star banner permanently          |
| `powermode`                   | Toggle PowerMode visual effects           |
| `logo`                        | Toggle Drupal logo side panel             |
| `stop` / `quit` / `exit`      | Stop the watcher                          |

### TUI keybinds

| Key       | Description                                |
|-----------|--------------------------------------------|
| `Ctrl+C` / `Ctrl+D` | Quit                              |
| `?`       | Toggle help / Esc to close                 |
| `↑` / `↓` | Navigate command history                   |
| `PgUp` / `PgDn` | Page up/down in event log              |
| `Home`    | Scroll to top (when input is empty)        |
| `End`     | Toggle auto-scroll (when input is empty)   |
| `Tab`     | Complete commands / site names             |
| `Insert`  | File system path scan for autocomplete     |
| `Delete`  | Cancel pending completions                 |
| `F2`      | Open extension filter panel                |
| `F4`      | Toggle PowerMode visual effects            |
| `r`       | Context-aware training suggestion (empty input) |
| `p`       | Pause/resume event log (empty input)       |
| `Ctrl+X`  | Disable Xdebug for the project runtime     |

Xdebug detection uses the project runtime (DDEV, Lando, or host PHP). `Ctrl+X` runs `ddev xdebug off` for DDEV projects or `phpenmod` for host PHP; if Xdebug cannot be disabled automatically (for example in Lando or when `phpenmod` is unavailable), the TUI shows the error instead of claiming success.

The status line shows memory usage with a live sparkline, change/clear counters, error count, last clear duration, active filters, log pause state, and per-site clear breakdowns when multiple sites are active. On narrow terminals (under 60 columns) the logo side panel auto-hides so the event log stays readable.

## PowerMode — Overheat System 🔥

PowerMode adds energetic visual feedback when the watcher detects rapid file changes. Inspired by the VS Code Power Mode extension, it turns bursts of activity into a dynamic overheating effect — as if the watcher is working so hard it's about to catch fire.

When multiple file changes or cache clears arrive within a short window (2s), a combo counter builds up and the UI progressively **overheats**:

| Combo | Level | Visual Effects |
|---|---|---|
| 0-2 | Normal | No effects |
| 3-5 | Warm | Status bar border turns orange, combo counter (`⚡`) and energy bar appear |
| 6-10 | Hot | Border shifts to deep orange, **sparks** (✦ ✧ ⚡) fly upward, screen pulses, combo icon becomes 🔥 |
| 11+ | 🔥 Power | Red animated border, **fire explosions** (🔥 💥) burst on each level-up, embers float up, intense screen pulse, combo icon becomes 💥 |

The **combo counter** (⚡ x5 / 🔥 x8 / 💥 x12) and **energy bar** (`▓▓▓▓░░░░`) appear on the status line when activity ramps up. Energy decays during idle periods, cooling the system down.

### Particle system

| Particle type | Behavior | Characters |
|---|---|---|
| Sparks | Fast, short-lived, fly upward at random angles | ✦ ✧ ⚡ ★ ♦ |
| Fire | Medium-lived, wobbling upward trajectory | 🔥 💥 ⚡ |
| Smoke | Slow, rising, expands horizontally, long fade | · ‧ ∘ ° ≈ |

On each level transition (Warm→Hot, Hot→Power) a **radial explosion** bursts particles outward in all directions — 15 sparks at Hot, 25 at Power. The energy bar pulses yellow-white while the glow effect is active.

### Cooldown ❄

When events stop arriving and energy decays, the system enters **cooldown mode**:
- Status bar border turns **blue**
- Combo icon changes to ❄ (snowflake)
- Energy bar pulses with a blue draining animation
- **Smoke particles rise from the bottom** as the system cools — more smoke at higher levels
- Status line shows a "❄ cooling" indicator
- Cooldown tapers off gradually over ~30 ticks
- A new event immediately cancels cooldown and resumes heating

### Massive batch — 💀 Skull of Death

When 50+ files change in a single batch (e.g. `drush cex`, git checkout, composer install), PowerMode triggers a **skull event**:
- Combo icon becomes 💀, status line shows "💀 MASSIVE BATCH"
- Border flashes white/red rapidly
- Energy maxes out instantly, particles explode
- Large 💀 particles float upward for several seconds
- At 100+ files: 2 skulls; at 200+ files: 3 skulls
- Skull timer lasts ~20 ticks

Toggle PowerMode on/off at any time with `F4` or the `powermode` command.

## Drupal Logo — Side Panel

An animated ASCII Drupal drop logo rotates in a side panel on the right of the events viewport. The logo cycles through 6 frames at 1 frame per second (6-second full rotation).

The side panel appears when `showLogo` is enabled (default: `true`). On narrow terminals (< 60 cols), the logo auto-hides to preserve readability.

```bash
logo    # toggle the side panel on/off
```

The preference is persisted to `configs/config.yaml` and survives restarts. Override with `DRUPAL_WATCHER_SHOW_LOGO=false`.

## Configuration

Config is read from `configs/config.yaml` (auto-created on first run). Falls back to `watcher.config.json` for legacy setups.

While the watcher is running, edits to `configs/config.yaml` (or legacy `watcher.config.json`) are detected and live fields such as `routes`, `patterns`, `excludePatterns`, `debounce`, `commandsPerPattern`, `lintCommands`, `lintTimeoutMs`, `phpCsStandard`, `skipLint`, and drush/notification settings are applied without restarting. Changes to `watchMode`, `pollInterval`, and `eventBufferSize` require a restart and are reported as `(restart required: ...)`. Invalid edits leave the previous configuration active and surface a `config` reload error event.

```yaml
routes:
  - docroot/modules/custom
  - docroot/themes/custom
patterns:
  - .php
  - .module
  - .install
  - .profile
  - .engine
  - .inc
  - .yml
  - .html.twig
  - .twig
  - .css
  - .js
debounce: 800
commandsPerPattern:
  .html.twig: cc render
  .twig: cc render
  .theme: cc theme-registry
  .module: cc plugin
  .install: cc plugin
  .profile: cc plugin
  .engine: cc plugin
  .inc: cc plugin
  .php: cc plugin
  .yml: cc plugin
  .info.yml: cr
  .services.yml: cr
  .routing.yml: cr
  .permissions.yml: cr
  .links.menu.yml: cr
  .libraries.yml: cr
  .breakpoints.yml: cr
  .recipe.yml: cr
  .css: cc css-js
  .js: cc css-js
skipLint: false
lintCommands:
  .php: php -l
  .module: php -l
  .install: php -l
  .theme: php -l
  .inc: php -l
  .profile: php -l
  .engine: php -l
  .yml: yaml
  .yaml: yaml
lintTimeoutMs: 30000
phpCsStandard: ""
watchMode: auto
pollInterval: 2000
eventBufferSize: 500
```

The following settings can be overridden via environment variables with the `DRUPAL_WATCHER_` prefix:

| Env var | Config key | Example |
|---|---|---|
| `DRUPAL_WATCHER_DEBOUNCE` | `debounce` | `DRUPAL_WATCHER_DEBOUNCE=500` |
| `DRUPAL_WATCHER_DRUSH_CMD` | `drushCmd` | `DRUPAL_WATCHER_DRUSH_CMD=vendor/bin/drush` |
| `DRUPAL_WATCHER_DRUSH_COMMAND` | `drushCommand` | `DRUPAL_WATCHER_DRUSH_COMMAND=cr` |
| `DRUPAL_WATCHER_DRUPAL_ROOT` | `drupalRoot` | `DRUPAL_WATCHER_DRUPAL_ROOT=web` |
| `DRUPAL_WATCHER_NOTIFY` | `notify` | `DRUPAL_WATCHER_NOTIFY=true` |
| `DRUPAL_WATCHER_PHP_CS_STANDARD` | `phpCsStandard` | `DRUPAL_WATCHER_PHP_CS_STANDARD=Drupal` |
| `DRUPAL_WATCHER_SKIP_LINT` | `skipLint` | `DRUPAL_WATCHER_SKIP_LINT=true` |
| `DRUPAL_WATCHER_LINT_TIMEOUT_MS` | `lintTimeoutMs` | `DRUPAL_WATCHER_LINT_TIMEOUT_MS=15000` |
| `DRUPAL_WATCHER_WATCH_MODE` | `watchMode` | `DRUPAL_WATCHER_WATCH_MODE=poll` |
| `DRUPAL_WATCHER_POLL_INTERVAL` | `pollInterval` | `DRUPAL_WATCHER_POLL_INTERVAL=1000` |
| `DRUPAL_WATCHER_EVENT_BUFFER_SIZE` | `eventBufferSize` | `DRUPAL_WATCHER_EVENT_BUFFER_SIZE=1000` |
| `DRUPAL_WATCHER_SHOW_LOGO` | `showLogo` | `DRUPAL_WATCHER_SHOW_LOGO=false` |

| Field                 | Description                                                  |
|-----------------------|--------------------------------------------------------------|
| `routes`              | Directories to watch (relative to the project root)          |
| `patterns`            | File extensions to trigger cache clears on                   |
| `debounce`            | Milliseconds to wait before running drush after a change     |
| `drushCmd`            | Custom path to the drush binary (auto-detected per project if omitted) |
| `drushCommand`        | Default drush command (default: `cr`)                        |
| `drushArgs`           | Extra arguments to pass to drush                             |
| `commandsPerPattern`  | Maps file extensions to specific drush commands              |
| `excludePatterns`     | Path substrings to exclude from watching                     |
| `sites`               | Site names to watch in multi-site setups (resolved via Drush site aliases) |
| `notify`              | Send a desktop notification after a successful cache clear   |
| `skipLint`            | Start with lint checking disabled before cache clear (`lint on` in the TUI enables it for the session) |
| `lintCommands`        | Per-extension lint commands (default: `php -l` for PHP, built-in YAML parser via `yaml`). Keys must be dotted extensions such as `.php`, `.html.twig`, or `.info.yml`. Custom commands run from the project root and receive the file path via `{file}` or as the final argument when the placeholder is omitted. Relative executables are resolved against the project root and its parent before `PATH`. Compound suffixes (e.g. `.html.twig`, `.info.yml`) take precedence over shorter extensions. User entries are merged over defaults; set an empty value (`""`) to disable linting for an extension. Only checks files inside `routes`. |
| `lintTimeoutMs`       | Maximum time in milliseconds for each lint command before it is cancelled (default: `30000`). |
| `phpCsStandard`       | PHPCS standard for PHP linting, e.g. `"auto"`, `"Drupal"`, `"DrupalStrict"`, or a project ruleset path. When set, PHP files are checked with `php -l` followed by `phpcs`. `"auto"` prefers `phpcs.xml`, `phpcs.xml.dist`, `.phpcs.xml`, or `.phpcs.xml.dist`, then selects `Drupal` if installed. Empty string (default) keeps `php -l` only. |
| `postClearCommands`   | Shell commands executed after each successful cache clear (leave empty to disable). `validate` checks shell syntax when `sh` is available. |
| `eventBufferSize`     | Buffered engine events waiting for the TUI (default: 500). A full buffer applies backpressure instead of silently dropping events. |
| `watchMode`           | File watching mode: `auto`, `fsnotify`, `poll`, `hybrid`     |
| `pollInterval`        | Polling interval in ms (default 2000, only used in poll/hybrid modes) |
| `showLogo`            | Show animated Drupal logo in side panel (default: `true`). Toggle with `logo` command. |

**commandsPerPattern** maps file extensions to drush commands. The most specific match wins (e.g., `.info.yml` matches before `.yml`). Falls back to `cr` if no pattern matches.

`postClearCommands` and custom `lintCommands` execute commands from your configuration with your user privileges (`postClearCommands` through the platform shell). Configuration files and bound environment variables are trusted input; see [SECURITY.md](SECURITY.md#trust-model-for-configurable-commands) before running the watcher on an untrusted project.

### Version detection & compatibility (Drupal 7–12)

On startup and during `validate`, the watcher detects the Drupal version (`core/lib/Drupal.php`, Drupal 7 `includes/bootstrap.inc`, or `composer.lock`/`composer.json`), the Drush binary and version, PHP, and whether the project uses DDEV or Lando:

- **Drupal 7 / Drush 8**: defaults switch to `sites/all/modules/custom`, `sites/all/themes/custom`, D7 patterns (`.tpl.php`, `.module`, `.info`, …), and D7 cache commands (`cc registry`, `cc theme-registry`, `cc css-js`, `cc all`).
- **Drupal 8–10**: granular `cc render`, `cc plugin`, `cc theme-registry`, `cc css-js` plus `cr` for config changes.
- **Drupal 11–12**: same modern defaults including `.install`, `.profile`, `.engine`, `.libraries.yml`, `.breakpoints.yml`, and `.recipe.yml`. If a granular `cc <type>` fails because a cache bin was renamed or removed, the watcher automatically retries once with `drush cr`.
- **Recipes**: if a `recipes/` directory exists under the Drupal docroot or the project root (Drupal 8+), it is automatically added to the watched routes and `.recipe.yml` changes trigger `cr`.
- **Runners**: projects with `.ddev/config.yaml` run `ddev drush`; projects with `.lando.yml` run `lando drush`. Otherwise the project's `vendor/bin/drush` takes precedence over a global `drush` in `PATH`.

### Watch modes

| Mode | Description |
|---|---|
| `auto` (default) | Uses fsnotify, or polling if the native watcher cannot be created |
| `fsnotify` | Native file system events only (lowest latency) |
| `poll` | Periodic file tree scan at `pollInterval` (works around OS limits) |
| `hybrid` | Runs both fsnotify and polling simultaneously; events are deduplicated within a 1s window. Provides the reliability of polling with the low latency of fsnotify. |

Config via `watchMode` in `configs/config.yaml` (or legacy `watcher.config.json`) or override per session with `DRUPAL_WATCHER_WATCH_MODE=poll`. Polling mode is useful in large projects that exceed `fs.inotify.max_user_watches` on Linux, or when running in shared filesystems like NFS.

## How it works

1. `drupal-watcher start` loads config, detects the Drupal docroot, and writes a PID file
2. Uses `fsnotify` to watch all subdirectories under the configured routes (falls back to polling if the native watcher cannot be created, or use hybrid mode for both)
3. When files change, debounces (default 800ms) collecting all changes into a batch. File changes appear instantly in the TUI event log — only the cache clear waits for the debounce window.
4. **PHP and YAML files are linted** before running drush (`php -l` or `phpcs` for all PHP extensions `.php`, `.module`, `.install`, `.theme`, `.inc`, `.profile`, `.engine`; Go YAML parser plus lightweight Drupal schema checks for `.info.yml` (`name` + valid `type`), `.recipe.yml` (`name` + `type: recipe`, list/mapping shapes), `.services.yml`, `.libraries.yml`, `.permissions.yml`, and `.breakpoints.yml`). Lint results are cached with a SHA-1 content hash and 5-minute TTL — unchanged files are not re-checked. Only files inside watched `routes` are checked. If linting fails, the cache clear is skipped and the error (with file path) is displayed in the TUI.

   When `phpCsStandard` is set in the config, PHP files are checked with `php -l` followed by `phpcs`. The `auto` setting uses the project's PHPCS ruleset when present and otherwise selects the installed `Drupal` standard. Requires `drupal/coder` and `squizlabs/php_codesniffer` installed via Composer.

   Custom lint commands configured in `lintCommands` replace the built-in linter for that extension. Commands support quoted arguments and run from the project root, for example:

   ```yaml
   lintCommands:
     .php: "vendor/bin/phpstan analyse --no-progress --error-format=raw {file}"
     .twig: "vendor/bin/twig-lint lint {file}"
     .module: "php -l"
     .theme: ""
   ```

   Relative executables such as `vendor/bin/phpstan` are resolved against the project root and its parent, then `PATH`. `php -l` and `yaml` keep using the built-in checkers (including `phpCsStandard` behavior for PHP). An empty value disables linting for that extension, and `drupal-watcher validate` reports invalid extension keys, malformed commands, or missing executables. Each lint command is cancelled after `lintTimeoutMs` (default 30s) so a stuck analyzer cannot block cache clears.
5. Compatible cache clear commands are merged into a single `drush` call (e.g. `drush cc render,plugin,css-js`)
6. If any change requires a full rebuild (`cr`), it applies a **lazy rebuild** — a separate 2-second debounce timer accumulates all changes and executes a single `drush cr` at the end of the burst, avoiding redundant full rebuilds
7. Drush output is displayed in the TUI or printed to the terminal
8. A health file is written to `~/.cache/drupal-watcher/health` every 30s (cleaned up on shutdown)
9. Metrics (changes, clears, errors per minute) are tracked in-memory for the training mode and `stats` command
10. `Ctrl+C` (or `SIGTERM`) cancels the context, stops all modules with a 10s timeout, removes PID and health files

### Drush optimizations

The watcher applies several optimizations to minimize overhead:

| Optimization | Description |
|---|---|
| **Binary caching** | Resolved `drush` paths cached per project working directory, avoiding repeated lookups without sharing one project's binary with another |
| **Batch cache clears** | Multiple `cc <type>` commands merged into a single `drush cc type1,type2,...` call |
| **`cr` overrides** | If any change requires `drush cr`, a 2-second lazy rebuild timer accumulates all changes first |
| **Lint cache** | SHA-1 content hash avoids re-linting unchanged files (5-minute TTL, max 1000 entries) |
| **Parallel multi-site** | Per-site `drush` runs in a worker pool (up to 3 concurrent) for multi-site projects |
| **Quiet mode** | Drush runs with `--quiet --no-ansi` by default for minimal output overhead |
| **`cr` fallback** | Unsupported `cc <type>` bins on newer Drupal versions automatically retry with `drush cr` |
| **Post-clear commands** | Optional `postClearCommands` hooks run after a successful clear |

On large debounce windows, rapid changes to different file types share a single PHP bootstrap instead of spawning separate processes.

### Drupal root detection

The watcher scans for `docroot/`, `web/`, `public/`, or `html/` directories containing `core/`, `modules/`, `themes/`, or `index.php`. The detected root is used to build the default watched routes. When a `recipes/` directory exists under the docroot or project root, it is also watched automatically.

### Cache clear per pattern

| Extension          | Drush command       |
|--------------------|---------------------|
| `.html.twig`       | `cc render`         |
| `.twig`            | `cc render`         |
| `.theme`           | `cc theme-registry` |
| `.module`          | `cc plugin`         |
| `.install`         | `cc plugin`         |
| `.profile`         | `cc plugin`         |
| `.engine`          | `cc plugin`         |
| `.inc`             | `cc plugin`         |
| `.php`             | `cc plugin`         |
| `.yml`             | `cc plugin`         |
| `.info.yml`        | `cr`                |
| `.services.yml`    | `cr`                |
| `.routing.yml`     | `cr`                |
| `.permissions.yml` | `cr`                |
| `.links.menu.yml`  | `cr`                |
| `.libraries.yml`   | `cr`                |
| `.breakpoints.yml` | `cr`                |
| `.recipe.yml`      | `cr`                |
| `.css`             | `cc css-js`         |
| `.js`              | `cc css-js`         |

Drupal 7 projects use adapted defaults (`cc registry`, `cc theme-registry`, `cc css-js`, `cc all`) automatically.

### Twig debug mode (development only)

Enable Twig development mode without touching settings.php:

```bash
drush twig:debug on   # enables Twig debug + auto-disable cache
drush twig:debug off  # restores production settings
```

From the TUI you can run the same through drush without leaving the watcher:

```
twig:debug on
twig:debug off
```

Available since Drush 12.1+. Handles `twig.config` settings automatically — no manual cache clears needed.

## Multi-site

Drupal Watcher supports [multi-site](https://www.drupal.org/docs/developing/multisite-drupal) setups with a single watcher process. When multiple sites are detected under `sites/`, drush runs in parallel goroutines for each site on every file change.

### Auto-detection

The watcher checks for directories under `sites/` beyond `default/` that contain `settings.php`. If only `sites/default/` exists, single-site mode is used (no changes to existing workflows).

### Site aliases (required for multi-site)

When multiple sites are detected, you **must** configure site aliases so the watcher knows each site's URI. The watcher supports both formats Drush accepts:

#### Combined file: `drush/sites.yml`

```yaml
# docroot/drush/sites.yml
site1:
  uri: 'https://site1.local'
site2:
  uri: 'https://site2.local'
```

#### Per-site files: `drush/sites/{name}.site.yml`

```
drush/
├── drush.yml
└── sites
    ├── site1.site.yml
    ├── site2.site.yml
    └── site3.site.yml
```

Each `{name}.site.yml` file defines one site alias. For example:

```yaml
# drush/sites/site1.site.yml
site1:
  uri: 'https://site1.local'
```

```yaml
# drush/sites/site2.site.yml
site2:
  uri: 'https://site2.local'
```

The per-site directory format is discovered automatically by scanning `drush/sites/*.site.yml`. The two formats are mutually exclusive — if `drush/sites.yml` exists, the directory is ignored.

The watcher does **not** guess URIs from directory names — a site alias can differ from its directory name. See [Drush site aliases docs](https://www.drush.org/latest/using-drush/site-aliases/) for details.

If multi-site is detected and neither `drush/sites.yml` nor `drush/sites/*.site.yml` exists, the watcher exits with an error and instructions.

### Selecting sites

Set `sites` in `configs/config.yaml` to limit execution to specific sites:

```yaml
sites:
  - site1
  - site2
```

The names are resolved against the configured Drush site aliases on startup. Each selected site receives its own `--uri` argument. Site events can be filtered in the TUI with `filter <site>`; use `filter` without a name to clear the filter.

### TUI display

Events in the TUI are tagged with the site name:

```
10:00:01  ✔  drush cc plugin [site1] (312ms, exit 0)
10:00:01  ✔  drush cc plugin [site2] (289ms, exit 0)
```

## PID management

The watcher writes a PID file to `~/.cache/drupal-watcher/.drupal-watcher-<project-hash>.pid` (`0600` permissions) to prevent multiple instances. The file is acquired atomically; starting a second watcher for the same project exits with code `1` and reports the running PID without touching its PID file. The filename includes a hash of the project root, so you can run the watcher in multiple projects without conflicts. If the process crashes, stale PID files are cleaned up automatically on the next `start`.

## Architecture

The codebase uses a **hexagonal (ports & adapters)** architecture:

```
cmd/
  drupal-watcher/        → Binary (modular entry point with DI container + EventBus)

internal/
  app/
    app.go               → DI setup (Setup/Shutdown via samber/do/v2)
    types.go             → Typed string wrappers (WorkDir, DrupalRoot)
    eventbus/
      bus.go             → Pub/sub event bus (synchronous, ordered, with consumer backpressure)
    modules/
      register.go        → Config, watcher, and executor service registration
      orchestrator/      → Orchestrator module (engine with EventBus, starts in goroutine)
      ui/                → UI module (EventBus bridge and Bubble Tea TUI lifecycle)

  config/                → Config management (YAML + env vars), Drupal root detection, PID files
  health/                → Liveness check (timestamp file every 30s)
  drush/                 → Drush resolution, execution, health checks
  metrics/               → Runtime statistics (changes, clears, errors per minute)
  training/              → Context-aware training suggestions (training.json)
  validate/              → Config and environment validation (`validate` command)
  xdebug/                → Xdebug detection and disable (Ctrl+X)
  utils/                 → Color helpers, format utilities

pkg/
  core/
    interfaces.go        → Watcher, CommandExecutor, EventFilter, LintChecker
    models.go            → FileEvent, ExecutionResult, EngineEvent, SiteInfo
  adapters/
    fsnotify_watcher.go  → core.Watcher via fsnotify
    polling_watcher.go   → core.Watcher via periodic file tree scan
    hybrid_watcher.go    → core.Watcher (fsnotify + polling, deduped)
    drush_executor.go    → core.CommandExecutor via drush
    regex_filter.go      → Pattern/Exclude/Dotfile filters
    php_lint.go          → core.LintChecker via php -l
    yaml_lint.go         → core.LintChecker via Go yaml parser
    lint_cache.go        → Caching wrapper for LintChecker (SHA-1, 5min TTL)
    phpcs_lint.go        → core.LintChecker via phpcs (Drupal standards)
    slog_logger.go       → Structured logger factory
```

### Key domain interfaces

```go
// pkg/core/interfaces.go

type Watcher interface {
    Start(ctx context.Context) (<-chan FileEvent, <-chan error)
    Add(path string) error
    Remove(path string) error
    Close() error
}

type CommandExecutor interface {
    Execute(ctx context.Context, commands []string, dir string) ExecutionResult
}

type EventFilter interface {
    ShouldProcess(event FileEvent) bool
}

type LintChecker interface {
    Lint(filePath string) *LintResult
}

type LintResult struct {
    File  string
    Error string
}
```

### Engine event loop

The orchestrator (`internal/app/modules/orchestrator/engine.go`) runs the central pipeline:

1. Watcher emits raw `FileEvent` on a channel (via fsnotify, polling, or hybrid)
2. All `EventFilter` implementations decide if the event should be processed
3. Debounce timer groups rapid changes into a single batch
4. **Lint check**: changed files are checked by their `LintChecker` with at most four concurrent checks (`.php` → `php -l`, `.yml` → Go YAML parser). If a file fails, the cache clear is skipped, an `error` event is published, and the file remains pending for the next batch.
5. Matching file extensions are resolved to drush commands via `CommandsPerPattern`
6. `CommandExecutor` runs the resolved commands with the active context and working directory; executions are serialized to avoid overlapping Drush runs.
7. `EngineEvent` is published synchronously to the EventBus on `file.change` and `cache.clear` topics. The TUI consumes a buffered stream; a full buffer slows publishers rather than discarding events.

---

## Development (requires Go 1.26+)

```bash
go test -count=1 ./...
go test -race -count=1 -covermode=atomic -coverprofile=coverage.out ./...
go vet ./...
golangci-lint run ./...
go build -o drupal-watcher ./cmd/drupal-watcher
php -l bin/install.php && php -l bin/install_test.php && php bin/install_test.php
./scripts/project_map.sh
```

Benchmark commands and before/after results are documented in [docs/PERFORMANCE.md](docs/PERFORMANCE.md). Release stages, checksum verification, and installer tests are documented in [docs/RELEASE.md](docs/RELEASE.md).

### Cross-compilation

```bash
GOOS=linux   GOARCH=amd64 go build -o drupal-watcher-linux-amd64   ./cmd/drupal-watcher
GOOS=linux   GOARCH=arm64 go build -o drupal-watcher-linux-arm64   ./cmd/drupal-watcher
GOOS=darwin  GOARCH=amd64 go build -o drupal-watcher-darwin-amd64  ./cmd/drupal-watcher
GOOS=darwin  GOARCH=arm64 go build -o drupal-watcher-darwin-arm64  ./cmd/drupal-watcher
GOOS=windows GOARCH=amd64 go build -o drupal-watcher-windows-amd64.exe ./cmd/drupal-watcher
```

CI builds all platforms automatically on push to `main` and publishes releases.

## License

MIT
