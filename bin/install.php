#!/usr/bin/env php
<?php
/**
 * Drupal Watcher — binary downloader
 *
 * Called via:
 *   - Composer post-install-cmd / post-update-cmd
 *   - bin/drupal-watcher (PHP launcher, via require)
 *
 * Uses return instead of exit so it can be safely require'd.
 */

function dw_platform_map(): array
{
	return [
		'Linux'   => 'linux',
		'Darwin'  => 'darwin',
		'WINNT'   => 'windows',
		'CYGWIN'  => 'windows',
		'FreeBSD' => 'freebsd',
	];
}

function dw_arch_map(): array
{
	return [
		'x86_64'  => 'amd64',
		'amd64'   => 'amd64',
		'aarch64' => 'arm64',
		'arm64'   => 'arm64',
		'x86'     => '386',
		'i386'    => '386',
		'i686'    => '386',
	];
}

function dw_supported_platforms(): array
{
	return [
		'linux-amd64'   => true,
		'linux-arm64'   => true,
		'darwin-amd64'  => true,
		'darwin-arm64'  => true,
		'windows-amd64' => true,
	];
}

/**
 * Resolve Go platform identifiers, asset names, and support for a host.
 */
function dw_resolve_platform(string $phpOs, string $unameMachine): array
{
	$osMap = dw_platform_map();
	$goos = $osMap[$phpOs] ?? strtolower($phpOs);

	$archMap = dw_arch_map();
	$goarch = $archMap[$unameMachine] ?? $unameMachine;
	$platform = "{$goos}-{$goarch}";

	$supportedPlatforms = dw_supported_platforms();
	$supported = isset($supportedPlatforms[$platform]);
	$isWindows = $goos === 'windows';

	return [
		'goos'        => $goos,
		'goarch'      => $goarch,
		'platform'    => $platform,
		'supported'   => $supported,
		'isWindows'   => $isWindows,
		'binaryName'  => "drupal-watcher-{$goos}-{$goarch}",
		'archiveName' => $isWindows
			? "drupal-watcher-{$goos}-{$goarch}.exe.zip"
			: "drupal-watcher-{$goos}-{$goarch}.gz",
	];
}

function dw_find_vendor_bin(string $installDir): ?string
{
	$vendorBin = getenv('COMPOSER_RUNTIME_BIN_DIR');
	if ($vendorBin === false || !is_dir($vendorBin)) {
		$vendorBin = null;
		$dir = $installDir;
		for ($i = 0; $i < 10; $i++) {
			$candidate = realpath($dir . '/vendor/bin');
			if ($candidate !== false && is_dir($candidate)) {
				$vendorBin = $candidate;
				break;
			}
			$parent = dirname($dir);
			if ($parent === $dir) {
				break;
			}
			$dir = $parent;
		}
	}
	return $vendorBin === false ? null : $vendorBin;
}

/**
 * Read the package version from composer.json. Returns an empty string when
 * the file is missing, invalid, or does not declare a version.
 */
function dw_read_expected_version(string $packageJson): string
{
	$raw = @file_get_contents($packageJson);
	$composerMeta = is_string($raw) ? json_decode($raw, true) : null;
	if (is_array($composerMeta) && isset($composerMeta['extra']['drupal-watcher-version'])) {
		return trim((string) $composerMeta['extra']['drupal-watcher-version']);
	}
	return '';
}

/**
 * Select the release tag to install. Explicit environment override wins over
 * the package version so installs stay pinned to the Composer package; the
 * GitHub "latest" value is only used when neither is available.
 */
function dw_select_version(string $envVersion, string $expectedVersion, string $latestVersion): string
{
	foreach ([$envVersion, $expectedVersion, $latestVersion] as $candidate) {
		if ($candidate !== '') {
			return $candidate;
		}
	}
	return '1.0.0';
}

/**
 * Resolve the latest published release tag, or an empty string when the GitHub
 * API is unavailable or returns an unexpected response.
 */
function dw_latest_release_version(string $repo): string
{
	$apiUrl = "https://api.github.com/repos/{$repo}/releases/latest";
	$apiCtx = stream_context_create(['http' => ['header' => "User-Agent: Composer\r\n", 'timeout' => 5]]);
	$apiData = @file_get_contents($apiUrl, false, $apiCtx);
	if (!is_string($apiData) || $apiData === '') {
		return '';
	}
	$release = json_decode($apiData, true);
	if (is_array($release) && isset($release['tag_name']) && is_string($release['tag_name'])) {
		return trim($release['tag_name']);
	}
	return '';
}

function dw_needs_download(string $installDir, string $binaryPath, string $expectedVersion): bool
{
	if (!file_exists($binaryPath) || !is_executable($binaryPath)) {
		return true;
	}
	$versionFile = $installDir . '/.binary-version';
	if (!file_exists($versionFile)) {
		return true;
	}
	return trim((string) @file_get_contents($versionFile)) !== $expectedVersion;
}

/**
 * Extract the lowercase SHA-256 digest from a checksum response, or null when
 * no valid 64-hex-character digest is present.
 */
function dw_parse_checksum(string $checksumData): ?string
{
	$parts = preg_split('/\s+/', trim($checksumData));
	if (!isset($parts[0])) {
		return null;
	}
	$expectedHash = strtolower($parts[0]);
	if (!preg_match('/^[a-f0-9]{64}$/', $expectedHash)) {
		return null;
	}
	return $expectedHash;
}

function dw_checksum_matches(string $data, string $expectedHash): bool
{
	return hash_equals(strtolower($expectedHash), hash('sha256', $data));
}

function dw_skip_checksum(): bool
{
	return (bool) filter_var(getenv('DRUPAL_WATCHER_SKIP_CHECKSUM'), FILTER_VALIDATE_BOOLEAN);
}

function dw_main(string $installDir): void
{
	$packageJson = $installDir . '/../composer.json';
	$binaryPath = $installDir . '/drupal-watcher-go';

	$vendorBin = dw_find_vendor_bin($installDir);

	if (!file_exists($packageJson)) {
		if ($vendorBin) {
			$proxyPath = $vendorBin . '/drupal-watcher';
			if (is_file($proxyPath) || is_link($proxyPath)) {
				@unlink($proxyPath);
			}
		}
		if (file_exists($binaryPath)) {
			@unlink($binaryPath);
		}
		return;
	}

	$repo = 'irving-frias/drupal-watcher';

	$envVersion = trim((string) getenv('DRUPAL_WATCHER_VERSION'));
	$expectedVersion = dw_read_expected_version($packageJson);
	$latestVersion = '';
	if ($envVersion === '' && $expectedVersion === '') {
		$latestVersion = dw_latest_release_version($repo);
	}
	$version = dw_select_version($envVersion, $expectedVersion, $latestVersion);
	if (!dw_needs_download($installDir, $binaryPath, $version)) {
		return;
	}

	$platform = dw_resolve_platform(PHP_OS, php_uname('m'));
	if (!$platform['supported']) {
		echo "Error: no prebuilt drupal-watcher binary for {$platform['goos']}/{$platform['goarch']}.\n";
		echo "Download manually from https://github.com/{$repo}/releases or build from source.\n";
		return;
	}

	$binaryName = $platform['binaryName'];
	$archiveName = $platform['archiveName'];
	$isWindows = $platform['isWindows'];

	$url = "https://github.com/{$repo}/releases/download/{$version}/{$archiveName}";
	echo "Downloading {$archiveName}...\n";

	$context = stream_context_create([
		'http' => [
			'method'          => 'GET',
			'timeout'         => 30,
			'follow_location' => 1,
			'header'          => "Accept: application/octet-stream\r\n",
		],
		'ssl' => [
			'verify_peer'      => true,
			'verify_peer_name' => true,
		],
	]);

	$data = @file_get_contents($url, false, $context);
	if ($data === false) {
		echo "Warning: download failed from {$url}\n";
		echo "To resolve: install Go locally or download the binary manually from:\n";
		echo "  https://github.com/{$repo}/releases\n";
		return;
	}

	if (dw_skip_checksum()) {
		echo "Warning: checksum verification disabled by DRUPAL_WATCHER_SKIP_CHECKSUM.\n";
	} else {
		$checksumUrl = $url . '.sha256';
		$checksumContext = stream_context_create([
			'http' => [
				'method'          => 'GET',
				'timeout'         => 15,
				'follow_location' => 1,
				'header'          => "Accept: text/plain\r\n",
			],
			'ssl' => [
				'verify_peer'      => true,
				'verify_peer_name' => true,
			],
		]);
		$checksumData = @file_get_contents($checksumUrl, false, $checksumContext);
		$expectedHash = $checksumData !== false ? dw_parse_checksum($checksumData) : null;
		if ($expectedHash === null) {
			echo "Error: could not fetch a valid checksum from {$checksumUrl}\n";
			echo "Refusing to install an unverified binary.\n";
			echo "If you intentionally use a legacy release without checksums, set DRUPAL_WATCHER_SKIP_CHECKSUM=1.\n";
			return;
		}
		if (!dw_checksum_matches($data, $expectedHash)) {
			echo "Error: checksum mismatch for {$archiveName}.\n";
			echo "  expected: {$expectedHash}\n";
			echo "  actual:   " . hash('sha256', $data) . "\n";
			return;
		}
		echo "Checksum verified.\n";
	}

	if ($isWindows) {
		if (!class_exists('ZipArchive')) {
			echo "Error: Zip extension required. Unzip manually from: {$url}\n";
			return;
		}
		$tmpDir = $installDir . '/.drupal-watcher-tmp-' . getmypid();
		$zipPath = $tmpDir . '/archive.zip';
		if (!@mkdir($tmpDir, 0700, true) || file_put_contents($zipPath, $data) === false) {
			@unlink($zipPath);
			@rmdir($tmpDir);
			echo "Error: failed to write temporary archive in {$tmpDir}\n";
			return;
		}
		$zip = new ZipArchive();
		$entry = $binaryName . '.exe';
		$extracted = $tmpDir . '/' . $entry;
		if ($zip->open($zipPath) === true) {
			$zip->extractTo($tmpDir, [$entry]);
			$zip->close();
		} else {
			@unlink($zipPath);
			@rmdir($tmpDir);
			echo "Error: failed to open downloaded archive {$archiveName}\n";
			return;
		}
		if (!is_file($extracted) || !@rename($extracted, $binaryPath)) {
			@unlink($extracted);
			@unlink($zipPath);
			@rmdir($tmpDir);
			echo "Error: failed to install {$entry}\n";
			return;
		}
		@unlink($zipPath);
		@rmdir($tmpDir);
	} else {
		$decompressed = gzdecode($data);
		if ($decompressed === false) {
			echo "Error: failed to decompress {$archiveName}\n";
			return;
		}
		$tmpPath = $binaryPath . '.tmp-' . getmypid();
		if (file_put_contents($tmpPath, $decompressed) === false) {
			@unlink($tmpPath);
			echo "Error: failed to write temporary binary {$tmpPath}\n";
			return;
		}
		@chmod($tmpPath, 0755);
		if (!@rename($tmpPath, $binaryPath)) {
			@unlink($tmpPath);
			echo "Error: failed to move temporary binary into place\n";
			return;
		}
	}

	@chmod($binaryPath, 0755);

	file_put_contents($installDir . '/.binary-version', $version);

	echo "Installed drupal-watcher {$version} ({$platform['goos']}/{$platform['goarch']})\n";
}

if (!defined('DRUPAL_WATCHER_INSTALL_LIB_ONLY')) {
	dw_main(__DIR__);
}
