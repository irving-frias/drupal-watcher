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

$installDir = __DIR__;
$packageJson = $installDir . '/../composer.json';
$binaryPath = $installDir . '/drupal-watcher-go';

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
		if ($parent === $dir) break;
		$dir = $parent;
	}
}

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

$composerMeta = json_decode(file_get_contents($packageJson), true);
$expectedVersion = $composerMeta['extra']['drupal-watcher-version'] ?? '1.0.0';

$needsDownload = true;
if (file_exists($binaryPath) && is_executable($binaryPath)) {
	$versionFile = $installDir . '/.binary-version';
	if (file_exists($versionFile) && trim(file_get_contents($versionFile)) === $expectedVersion) {
		$needsDownload = false;
	}
}

if (!$needsDownload) {
	return;
}

$repo = 'irving-frias/drupal-watcher';

$version = getenv('DRUPAL_WATCHER_VERSION');
if (!$version) {
	$apiUrl = "https://api.github.com/repos/{$repo}/releases/latest";
	$apiCtx = stream_context_create(['http' => ['header' => "User-Agent: Composer\r\n", 'timeout' => 5]]);
	$apiData = @file_get_contents($apiUrl, false, $apiCtx);
	if ($apiData) {
		$release = json_decode($apiData, true);
		if (isset($release['tag_name'])) {
			$version = $release['tag_name'];
		}
	}
}
if (!$version) {
	$version = $expectedVersion;
}

$osMap = [
	'Linux'    => 'linux',
	'Darwin'   => 'darwin',
	'WINNT'    => 'windows',
	'CYGWIN'   => 'windows',
	'FreeBSD'  => 'freebsd',
];
$goos = $osMap[PHP_OS] ?? strtolower(PHP_OS);

$archMap = [
	'x86_64'  => 'amd64',
	'amd64'   => 'amd64',
	'aarch64' => 'arm64',
	'arm64'   => 'arm64',
	'x86'     => '386',
	'i386'    => '386',
	'i686'    => '386',
];
$goarch = $archMap[php_uname('m')] ?? php_uname('m');

$supportedPlatforms = [
	'linux-amd64'   => true,
	'linux-arm64'   => true,
	'darwin-amd64'  => true,
	'darwin-arm64'  => true,
	'windows-amd64' => true,
];
$platform = "{$goos}-{$goarch}";
if (!isset($supportedPlatforms[$platform])) {
	echo "Error: no prebuilt drupal-watcher binary for {$goos}/{$goarch}.\n";
	echo "Download manually from https://github.com/{$repo}/releases or build from source.\n";
	return;
}

$binaryName = "drupal-watcher-{$goos}-{$goarch}";
$isWindows = $goos === 'windows';

if ($isWindows) {
	$archiveName = $binaryName . '.exe.zip';
} else {
	$archiveName = $binaryName . '.gz';
}

$url = "https://github.com/{$repo}/releases/download/{$version}/{$archiveName}";
echo "Downloading {$archiveName}...\n";

$context = stream_context_create([
	'http' => [
		'method' => 'GET',
		'timeout' => 30,
		'follow_location' => 1,
		'header' => "Accept: application/octet-stream\r\n",
	],
	'ssl' => [
		'verify_peer' => true,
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

$skipChecksum = filter_var(getenv('DRUPAL_WATCHER_SKIP_CHECKSUM'), FILTER_VALIDATE_BOOLEAN);
if ($skipChecksum) {
	echo "Warning: checksum verification disabled by DRUPAL_WATCHER_SKIP_CHECKSUM.\n";
} else {
	$checksumUrl = $url . '.sha256';
	$checksumContext = stream_context_create([
		'http' => [
			'method' => 'GET',
			'timeout' => 15,
			'follow_location' => 1,
			'header' => "Accept: text/plain\r\n",
		],
		'ssl' => [
			'verify_peer' => true,
			'verify_peer_name' => true,
		],
	]);
	$checksumData = @file_get_contents($checksumUrl, false, $checksumContext);
	$expectedHash = '';
	if ($checksumData !== false) {
		$parts = preg_split('/\s+/', trim($checksumData));
		if (isset($parts[0])) {
			$expectedHash = strtolower($parts[0]);
		}
	}
	if (!preg_match('/^[a-f0-9]{64}$/', $expectedHash)) {
		echo "Error: could not fetch a valid checksum from {$checksumUrl}\n";
		echo "Refusing to install an unverified binary.\n";
		echo "If you intentionally use a legacy release without checksums, set DRUPAL_WATCHER_SKIP_CHECKSUM=1.\n";
		return;
	}
	$actualHash = hash('sha256', $data);
	if (!hash_equals($expectedHash, $actualHash)) {
		echo "Error: checksum mismatch for {$archiveName}.\n";
		echo "  expected: {$expectedHash}\n";
		echo "  actual:   {$actualHash}\n";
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
	$zip = new ZipArchive;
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

echo "Installed drupal-watcher {$version} ({$goos}/{$goarch})\n";
