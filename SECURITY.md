# Security Policy

## Supported versions

| Version | Supported          |
|---------|--------------------|
| latest  | :white_check_mark: |
| < latest | :x:               |

Only the latest published release receives security updates.

## Reporting a vulnerability

Report security vulnerabilities to **irving.frias+security@gmail.com**.

Do not use public GitHub issues for security reports.

You can expect:

- **Acknowledgement** within 48 hours
- **Status update** within 5 business days
- A fix will be released as soon as a patch is ready

Reports are kept confidential until a fix is published.

## Trust model for configurable commands

Drupal Watcher is a local developer tool that runs with the privileges of the
user who starts it. Configuration files (`configs/config.yaml` or legacy
`watcher.config.json`), bound environment variables, and files in the watched
project are treated as trusted input. Do not run Drupal Watcher on a project
or configuration you have not reviewed.

Several configuration fields intentionally execute commands:

- `postClearCommands` — executed through the platform shell (`sh -c` on Unix,
  `cmd /C` on Windows) from the Drupal root after each successful cache clear.
  These commands get full shell expansion (pipes, redirects, substitutions)
  and should be reviewed like any other shell script.
- `lintCommands` — each command is split into arguments (quotes and backslashes
  are honored) and executed directly without a shell, from the project root.
  Relative executables resolve against the project root, its parent, and
  `PATH`. An entry can reference any executable the current user can run.
- `drushCmd`, `drushCommand`, `drushArgs`, and `commandsPerPattern` — assembled
  into the drush invocation and executed directly without a shell. `validate`
  checks that `commandsPerPattern` uses known drush commands, but the configured
  drush binary and arguments still run as your user.
- `phpCsStandard` — selects the PHPCS standard or ruleset used by the bundled
  PHP linter.

`validate` is a diagnostic aid, not a sandbox: it checks command syntax for
`postClearCommands` (when `sh` is available), executable availability for
`lintCommands`, and known command names in `commandsPerPattern`, and it never
executes those configured commands. Passing `validate` does not make an
untrusted configuration safe. Protect configuration and environment variables
in CI with the same access controls you use for build scripts, and require
review for changes to command-bearing fields.
