# Release Process

Drupal Watcher releases are produced by the `Build` workflow in
`.github/workflows/build.yml` on every push to `main` (and on manual
`workflow_dispatch`).

## Version source of truth

The release version comes from `composer.json`:

```json
{
  "extra": {
    "drupal-watcher-version": "1.2.94"
  }
}
```

`bin/install.php` reads the same field (`extra.drupal-watcher-version`) from the
project's `composer.json` as the default release tag. Version selection uses this
precedence:

1. `DRUPAL_WATCHER_VERSION` environment variable (explicit pin or rollback)
2. `extra.drupal-watcher-version` from the installed Composer package
3. the latest GitHub release, only when the package metadata is unavailable
4. `1.0.0` as a final fallback

The download marker (`.binary-version`) records the selected version, so a
project pinned to an older package version does not re-download a newer release
on every launch. The PHP launcher (`bin/drupal-watcher`) runs `install.php` on
every launch: when the binary and marker are current the check returns
immediately without network access, while `DRUPAL_WATCHER_VERSION` overrides
and package version changes take effect even if a binary already exists.

Before a release, update `extra.drupal-watcher-version` to the version being
released and push `main`. The release job uses that value as the tag name,
release title (`drupal-watcher <version>`), download path, and post-release
patch bump source.

Release builds inject the version into the binary with
`-ldflags "-X github.com/irving-frias/drupal-watcher/internal/app.buildVersion=<version>"`.
As a result, a downloaded binary reports the release tag from
`drupal-watcher version` even when it runs outside a Composer project root.
Local builds without `-ldflags` fall back to reading `composer.json` in the
current directory.

## Workflow stages

1. **test** (Ubuntu, Go 1.26, PHP 8.1)
   - `scripts/project_map.sh` and a drift check on `project_map.md`.
   - `go test -race -count=1 -covermode=atomic -coverprofile=coverage.out ./...`
     with coverage summary and artifact upload.
   - `go vet ./...` and `golangci-lint` (v2.16.0).
   - `govulncheck` via `golang.org/x/vuln/cmd/govulncheck@v1.11.0`.
   - Binary smoke test: builds the binary, checks `version` and `help`, then
     runs `validate --json` against a temporary Drupal fixture and asserts
     `pass == true`.
   - PHP installer tests: `php -l` for both scripts and
     `php bin/install_test.php`.
2. **build** (matrix)
   - Builds `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, and
     `windows/amd64` with `CGO_ENABLED=0` and the release version injected via
     `-ldflags`.
   - Unix targets are gzip-compressed to `drupal-watcher-<os>-<arch>.gz`;
     Windows is zipped to `drupal-watcher-windows-amd64.zip`. Only the
     compressed archives are uploaded as artifacts.
   - Artifacts are uploaded and downloaded by the release job.
3. **release**
   - Skipped when the actor is `github-actions[bot]` so the automatic bump commit
     does not trigger another release.
   - Checks whether the tag already exists before doing any release work.
   - Downloads only `drupal-watcher-*` artifacts (coverage stays a CI artifact)
     and verifies that exactly the five expected archives are present.
   - Generates a `.sha256` file for every archive and a sorted `SHA256SUMS` file,
     then verifies `sha256sum -c SHA256SUMS`.
   - Creates the tag and GitHub release with `softprops/action-gh-release` and
     attaches all archives, their checksums, and `SHA256SUMS`.
   - Bumps the patch version in `composer.json`, commits it as
     `chore: bump version to <next>`, rebases on `origin/main`, and pushes.

## Installer verification

`bin/drupal-watcher` is the PHP launcher. When the Go binary is missing or its
`.binary-version` marker is stale, it requires `bin/install.php`.

`bin/install.php`:

- selects the release tag from `DRUPAL_WATCHER_VERSION`, then the package's
  `extra.drupal-watcher-version`, then the latest GitHub release (only when
  package metadata is absent), then `1.0.0`;
- resolves the host platform and architecture and refuses unsupported targets;
- downloads the release archive and its `.sha256` file from GitHub Releases;
- parses the checksum strictly (64 hex characters) and verifies the archive
  before extracting anything;
- refuses to install when the checksum is missing, invalid, or mismatched,
  unless `DRUPAL_WATCHER_SKIP_CHECKSUM=1` is set for legacy releases;
- extracts the binary via a temporary file/directory and renames it into place;
- writes the install directory marker so subsequent launches skip downloads.

The installer logic is exposed as functions and can be tested without network
access. `bin/install_test.php` loads the library with
`DRUPAL_WATCHER_INSTALL_LIB_ONLY` defined and asserts platform mapping,
supported platform detection, checksum parsing/matching, skip-flag handling,
version marker checks, vendor bin discovery, and cleanup behavior.

Run the PHP checks locally with:

```bash
php -l bin/install.php
php -l bin/install_test.php
php bin/install_test.php
```

## Post-release checks

1. Confirm the `Build` run is green, including the `test`, all five `build`
   jobs, and `release`.
2. Check the release page lists exactly the five archives, each `.sha256`, and
   `SHA256SUMS` (11 assets total).
3. Verify the automatic `chore: bump version to <next>` commit landed on `main`.
4. Optionally verify a manual download:

   ```bash
   sha256sum -c SHA256SUMS
   ./drupal-watcher version   # prints drupal-watcher <tag> (go <version>)
   DRUPAL_WATCHER_VERSION=1.2.96 vendor/bin/drupal-watcher version
   ```

See [PERFORMANCE.md](PERFORMANCE.md) for benchmark commands and results, and
[CLI.md](CLI.md) for the user-facing CLI contract.
