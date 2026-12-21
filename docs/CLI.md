# CLI Reference

Complete contract for the `drupal-watcher` binary: commands, flags, exit codes,
headless/NDJSON streaming, and `validate --json`.

## Synopsis

```text
drupal-watcher [root] [flags]              Start the watcher (TUI or headless)
drupal-watcher start [flags]               Same as above (current directory)
drupal-watcher watch [flags]               Same as above (current directory)
drupal-watcher validate [root] [--json]    Validate config and environment
drupal-watcher version                     Print version and Go runtime
drupal-watcher help                        Show usage
```

`root` defaults to the current directory. To watch a different project, pass
its path as the first positional argument: `drupal-watcher /path/to/project`.
`start` and `watch` select the default watcher command when passed alone.

## Options

| Flag | Description |
|---|---|
| `--no-tui`, `--plain` | Disable the TUI and stream plain-text events |
| `--json` | Implies `--no-tui`; stream events as NDJSON, or make `validate` print JSON |
| `--no-color` | Disable colored output (also honors `NO_COLOR`) |
| `-h`, `--help`, `help` | Show usage and exit |
| `-V`, `--version`, `version` | Print version and Go runtime and exit |

Flags may appear before or after the command/root. `TERM=dumb` forces headless
mode, and stdout that is not a terminal (pipes, files, CI) automatically falls
back to headless mode.

When `--json` is active, internal status output is suppressed so stdout stays
clean for NDJSON events or `validate` JSON. Errors are written to stderr.

## Exit codes

| Code | Meaning |
|---:|---|
| `0` | `help`/`version` completed, `validate` passed, or the watcher stopped normally |
| `1` | `validate` reported at least one failed check, another watcher instance is already running for the project, or app initialization failed (`Init: ...` on stderr) |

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
  warning output from drush (indented per line)
[15:04:05] error web/modules/custom/foo/foo.php: Lint: syntax error
```

- `change`: a file change; batched changes (>1 file) use `change N files (last: path)`.
- `clear`: a cache clear result; site name is shown in `[site]` when known, `exit N` is the drush exit code, and trimmed stderr is indented underneath.
- `error`: an engine/watcher/lint error, with the file path when available.

### NDJSON (`--json`)

One JSON object per line on stdout (`headlessEvent` in
`internal/app/modules/ui/headless.go`):

```json
{"type":"change","time":"2026-01-02T15:04:05Z","file":"web/modules/custom/foo/foo.php","changes":1}
{"type":"clear","time":"2026-01-02T15:04:05Z","site":"site1","commands":"cc plugin","durationMs":312}
{"type":"error","time":"2026-01-02T15:04:05Z","file":"web/modules/custom/foo/foo.php","error":"lint failed"}
```

| Field | Type | Notes |
|---|---|---|
| `type` | string | `change`, `clear`, or `error` |
| `time` | string | RFC3339Nano timestamp |
| `file` | string | Path; omitted when empty |
| `site` | string | Site name; omitted when empty |
| `changes` | number | Batch size; omitted when `0` |
| `commands` | string | Drush command(s) for a clear; omitted when empty |
| `exitCode` | number | Drush exit code; omitted when `0` (failed clears show a non-zero code) |
| `durationMs` | number | Clear duration in milliseconds; omitted when `0` |
| `stderr` | string | Trimmed drush stderr; omitted when empty |
| `error` | string | Error message; omitted when empty |

## `validate`

`validate [root] [--json]` loads config and checks:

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

Exit code is `0` when `pass` is `true`, otherwise `1`.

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
