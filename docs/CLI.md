# CLI Reference

Complete contract for the `drupal-watcher` binary: commands, flags, exit codes,
headless/NDJSON streaming, config hot reload, `validate --json/--strict`, and
`init`.

## Synopsis

```text
drupal-watcher [root] [flags]                      Start the watcher (TUI or headless)
drupal-watcher start [flags]                       Same as above (current directory)
drupal-watcher watch [flags]                       Same as above (current directory)
drupal-watcher validate [root] [--json] [--strict] Validate config and environment
drupal-watcher init [root] [--json] [--force]      Create configs/config.yaml with defaults
drupal-watcher version                             Print version and Go runtime
drupal-watcher help                                Show usage
```

`root` defaults to the current directory. To watch a different project, pass
its path as the first positional argument: `drupal-watcher /path/to/project`.
`start` and `watch` select the default watcher command when passed alone.

## Options

| Flag | Description |
|---|---|
| `--no-tui`, `--plain` | Disable the TUI and stream plain-text events |
| `--json` | Implies `--no-tui`; stream events as NDJSON, or make `validate`/`init` print JSON |
| `--dry-run` | Simulate cache clears: drush and `postClearCommands` are not executed |
| `--strict` | Treat `validate` warnings as errors (`validate` only) |
| `--force` | Overwrite an existing `configs/config.yaml` (`init` only) |
| `--no-color` | Disable colored output (also honors `NO_COLOR`) |
| `-h`, `--help`, `help` | Show usage and exit |
| `-V`, `--version`, `version` | Print version and Go runtime and exit |

Flags may appear before or after the command/root. `TERM=dumb` forces headless
mode, and stdout that is not a terminal (pipes, files, CI) automatically falls
back to headless mode. Using `--strict` with anything other than `validate`,
`--force` with anything other than `init`, or `--dry-run` with `validate`/`init`
fails with exit code `1` and an error on stderr.

When `--json` is active, internal status output is suppressed so stdout stays
clean for NDJSON events or `validate` JSON. Errors are written to stderr.

## Exit codes

| Code | Meaning |
|---:|---|
| `0` | `help`/`version` completed, `validate` passed, or the watcher stopped normally |
| `1` | `validate` reported at least one failed check (including warnings with `--strict`), `init` failed (existing config without `--force`, missing root, or write error), a flag was used with an unsupported command, another watcher instance is already running for the project, or app initialization failed (`Init: ...` on stderr) |

Notes on edge cases preserved for compatibility:

- Runtime watcher/UI errors are printed to stderr (`Error: ...`) but still exit `0`.
- Starting a second watcher for the same project prints `Error: another drupal-watcher instance is already running (PID N)` to stderr, exits `1`, and leaves the running instance's PID file intact.
- `Shutdown: ...` or `PID: ...` errors are printed to stderr; other PID write failures still exit `0`.
- `SIGINT`/`SIGTERM` cancels the watcher cleanly and exits `0`.

## Headless event stream

### Plain text (`--no-tui` / `--plain` / non-terminal stdout)

Each event is one or more lines on stdout, with a local `HH:MM:SS` timestamp:

```text
[15:04:05] change web/modules/custom/foo/foo.module
[15:04:05] change 3 files (last: web/modules/custom/foo/foo.php)
[15:04:05] clear drush cc plugin [site1] (312ms, exit 0)
[15:04:05] clear drush cc plugin (dry-run, exit 0)
  warning output from drush (indented per line)
[15:04:05] error web/modules/custom/foo/foo.php: Lint: syntax error
[15:04:05] config reloaded: debounce, routes (restart required: watchMode)
[15:04:05] error configs/config.yaml: decode YAML config: ...
```

- `change`: a file change; batched changes (>1 file) use `change N files (last: path)`.
- `clear`: a cache clear result; site name is shown in `[site]` when known, `exit N` is the drush exit code, and trimmed stderr is indented underneath. In `--dry-run` mode the duration is omitted and the line shows `(dry-run, exit 0)`.
- `error`: an engine/watcher/lint error, with the file path when available.
- `config`: a successful config reload message (`config reloaded: ...`) or, when a reload fails, an `error` line naming `configs/config.yaml`.

### NDJSON (`--json`)

One JSON object per line on stdout (`headlessEvent` in
`internal/app/modules/ui/headless.go`):

```json
{"type":"change","time":"2026-01-02T15:04:05Z","file":"web/modules/custom/foo/foo.php","changes":1}
{"type":"clear","time":"2026-01-02T15:04:05Z","site":"site1","commands":"cc plugin","durationMs":312}
{"type":"clear","time":"2026-01-02T15:04:05Z","commands":"cc plugin","dryRun":true}
{"type":"error","time":"2026-01-02T15:04:05Z","file":"web/modules/custom/foo/foo.php","error":"lint failed"}
{"type":"config","time":"2026-01-02T15:04:05Z","message":"config reloaded: debounce"}
{"type":"config","time":"2026-01-02T15:04:05Z","file":"configs/config.yaml","error":"decode YAML config: ..."}
```

| Field | Type | Notes |
|---|---|---|
| `type` | string | `change`, `clear`, `error`, or `config` |
| `time` | string | RFC3339Nano timestamp |
| `file` | string | Path; omitted when empty |
| `site` | string | Site name; omitted when empty |
| `changes` | number | Batch size; omitted when `0` |
| `commands` | string | Drush command(s) for a clear; omitted when empty |
| `exitCode` | number | Drush exit code; omitted when `0` (failed clears show a non-zero code) |
| `durationMs` | number | Clear duration in milliseconds; omitted when `0` |
| `stderr` | string | Trimmed drush stderr; omitted when empty |
| `dryRun` | bool | `true` for simulated clears in `--dry-run` mode; omitted when false |
| `message` | string | Successful config reload summary; omitted when empty |
| `error` | string | Error message; omitted when empty |

## Config hot reload

While the watcher is running, the engine polls the content signature of
`configs/config.yaml` (and legacy `watcher.config.json`) roughly every 500 ms.
When the parsed configuration changes, live fields are applied without a
restart and a `config` event is published (shown in the TUI, plain stream, and
NDJSON):

- Live fields: `routes` (including multi-site site routes), `patterns`,
  `excludePatterns`, `debounce`, `commandsPerPattern`, `lintCommands`,
  `lintTimeoutMs`, `phpCsStandard`, `skipLint`, `drushCmd`, `drushCommand`,
  `drushArgs`, `postClearCommands`, `notify`, `drupalRoot`, `sites`, and the
  resolved site list. Watcher routes are added/removed dynamically; the
  executor, lint checkers, and filters are rebuilt; `--dry-run` is preserved.
- A manual TUI `lint on|off` toggle survives reloads unless `skipLint` itself
  changed in the file.
- Restart-required fields: `watchMode`, `pollInterval`, and
  `eventBufferSize`. Changes to these are reported in the reload message as
  `(restart required: ...)` and are not applied until the process restarts.
- `showLogo` is ignored for reload purposes (the TUI persists that toggle).
- If the new file cannot be loaded, the previous configuration stays active
  and a single error event is published for that content; the same broken
  content is not reported repeatedly. Fixing the file triggers a normal reload.

## `validate`

`validate [root] [--json] [--strict]` loads config and checks:

- config load and `configs/config.yaml` presence (JSON legacy fallback is allowed)
- Drupal root directory, Drupal version/profile, PHP and drush availability
- configured routes and multi-site entries: site aliases from `drush/sites.yml`
  or `drush/sites/*.site.yml` are resolved like at runtime and `settings.php`
  is checked under the configured Drupal root
- `commandsPerPattern` known commands
- `lintCommands` extension keys and command/binary resolution
- `postClearCommands` shell syntax (when `sh` is available)
- explicit config values: `watchMode` must be `auto`, `fsnotify`, `poll`, or
  `hybrid`, and `debounce`, `pollInterval`, `lintTimeoutMs`, and
  `eventBufferSize` must be positive integers when configured

`validate` never executes lint commands or post-clear commands; it only checks
syntax and resolution. See [SECURITY.md](../SECURITY.md#trust-model-for-configurable-commands)
for the trust model of command-bearing configuration fields.

Some checks can succeed as warnings: using a legacy `watcher.config.json`
without `configs/config.yaml` (`config.yaml` entry), or not detecting a Drupal
version (`drupal` entry, generic defaults apply). Warnings are reported with
`"warning": true` and `ok: true`; with `--strict` any warning fails validation
(exit code `1`) and the summary reports that warnings were treated as errors.

With `--json`, stdout is a single JSON object (`Result` in
`internal/validate/validate.go`):

```json
{"pass":false,"entries":[{"field":"config","message":"Config loaded successfully","ok":true},{"field":"routes[0]","message":"Not found: web/modules/custom"},{"field":"summary","message":"Some checks failed"}]}
```

| Field | Type | Notes |
|---|---|---|
| `pass` | bool | `true` only when every check succeeds |
| `entries` | array | Ordered check results |
| `entries[].field` | string | Check identifier, e.g. `config`, `routes[0]`, `lintCommands[.php]`, `summary` |
| `entries[].message` | string | Human-readable result |
| `entries[].ok` | bool | Always present; omitted fields serialize as `false` |
| `entries[].warning` | bool | `true` for warning entries; omitted when false |

Exit code is `0` when `pass` is `true`, otherwise `1`.

## `init`

`init [root] [--json] [--force]` detects the Drupal root/version and runner and
writes `configs/config.yaml` with the same defaults the watcher would generate
on first run (Drupal 7 through 12 aware routes, patterns, cache-clear commands,
and lint commands). It does not start the watcher.

- Missing project root: error on stderr, exit `1`.
- Existing `configs/config.yaml`, or an existing legacy `watcher.config.json`:
  refused with an error on stderr and exit `1`, leaving existing files intact.
- `--force`: overwrites `configs/config.yaml` (a legacy `watcher.config.json` is
  left in place and becomes lower precedence than the new YAML config).
- `--json`: prints one JSON object on stdout:

```json
{"path":"configs/config.yaml","created":true,"drupalRoot":"web","drupalVersion":"11.2.1","runner":"ddev"}
```

| Field | Type | Notes |
|---|---|---|
| `path` | string | Path to the written config (slash-separated) |
| `created` | bool | `true` when the file was written |
| `overwritten` | bool | `true` when `--force` replaced an existing file; omitted when false |
| `drupalRoot` | string | Detected Drupal root; omitted when empty |
| `drupalVersion` | string | Detected Drupal version; omitted when unknown |
| `runner` | string | Detected runner (`ddev`, `lando`); omitted when host PHP |

## Examples

```bash
# TUI from the current project
vendor/bin/drupal-watcher

# Headless NDJSON from another project root
vendor/bin/drupal-watcher /var/www/html --json

# Plain-text stream without colors
vendor/bin/drupal-watcher --no-tui --no-color

# Validate with JSON output (for scripts/CI)
vendor/bin/drupal-watcher validate . --json

# Fail CI on warnings such as undetected Drupal version
vendor/bin/drupal-watcher validate . --strict

# Create configs/config.yaml without starting the watcher
vendor/bin/drupal-watcher init

# Stream dry-run events (no drush execution)
vendor/bin/drupal-watcher start --json --dry-run

# Version / help
vendor/bin/drupal-watcher version
vendor/bin/drupal-watcher help
```

## Compatibility notes

- Defaults adapt across Drupal 7 through 12 (legacy `.tpl.php`/routes for
  Drupal 7; modern patterns and recipes routes for Drupal 8–12).
- Existing `configs/config.yaml` files remain valid; legacy
  `watcher.config.json` files are still supported and outdated cache commands
  (`cc twig`, `cc bin twig`, `cc all`) are migrated.
