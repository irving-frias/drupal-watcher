#!/usr/bin/env php
<?php
/**
 * Lightweight tests for bin/install.php (no PHPUnit dependency).
 * Run with: php bin/install_test.php
 */

define('DRUPAL_WATCHER_INSTALL_LIB_ONLY', true);
require __DIR__ . '/install.php';

$assertions = 0;
$failures = [];

function check_true(string $name, bool $condition, string $detail = ''): void
{
	global $assertions, $failures;
	$assertions++;
	if (!$condition) {
		$failures[] = $detail === '' ? $name : "{$name}: {$detail}";
	}
}

function check_same(string $name, $expected, $actual): void
{
	check_true($name, $expected === $actual, 'expected ' . var_export($expected, true) . ', got ' . var_export($actual, true));
}

function remove_dir(string $dir): void
{
	if (!is_dir($dir)) {
		return;
	}
	foreach (scandir($dir) ?: [] as $entry) {
		if ($entry === '.' || $entry === '..') {
			continue;
		}
		$path = $dir . '/' . $entry;
		if (is_dir($path) && !is_link($path)) {
			remove_dir($path);
		} else {
			@unlink($path);
		}
	}
	@rmdir($dir);
}

function make_temp_dir(string $prefix): string
{
	$dir = sys_get_temp_dir() . '/' . $prefix . '-' . getmypid() . '-' . bin2hex(random_bytes(4));
	if (!mkdir($dir, 0755, true)) {
		throw new RuntimeException("failed to create temp dir {$dir}");
	}
	return $dir;
}

function run_process(array $command): array
{
	$descriptors = [
		0 => ['pipe', 'r'],
		1 => ['pipe', 'w'],
		2 => ['pipe', 'w'],
	];
	$process = proc_open($command, $descriptors, $pipes);
	if (!is_resource($process)) {
		throw new RuntimeException('failed to start process');
	}
	fclose($pipes[0]);
	$stdout = stream_get_contents($pipes[1]);
	fclose($pipes[1]);
	$stderr = stream_get_contents($pipes[2]);
	fclose($pipes[2]);
	$code = proc_close($process);
	return [$code, $stdout . $stderr];
}

// Platform resolution
$platform = dw_resolve_platform('Linux', 'x86_64');
check_same('linux/amd64 platform', 'linux-amd64', $platform['platform']);
check_true('linux/amd64 supported', $platform['supported']);
check_true('linux/amd64 not windows', !$platform['isWindows']);
check_same('linux/amd64 archive', 'drupal-watcher-linux-amd64.gz', $platform['archiveName']);

$platform = dw_resolve_platform('Darwin', 'arm64');
check_same('darwin/arm64 platform', 'darwin-arm64', $platform['platform']);
check_true('darwin/arm64 supported', $platform['supported']);
check_same('darwin/arm64 binary', 'drupal-watcher-darwin-arm64', $platform['binaryName']);

$platform = dw_resolve_platform('WINNT', 'amd64');
check_same('windows platform', 'windows-amd64', $platform['platform']);
check_same('windows archive', 'drupal-watcher-windows-amd64.zip', $platform['archiveName']);
check_true('windows flag', $platform['isWindows']);

$platform = dw_resolve_platform('FreeBSD', 'x86_64');
check_same('freebsd platform', 'freebsd-amd64', $platform['platform']);
check_true('freebsd unsupported', !$platform['supported']);

$platform = dw_resolve_platform('Linux', 'riscv64');
check_same('unknown arch passthrough', 'riscv64', $platform['goarch']);
check_true('unknown arch unsupported', !$platform['supported']);

check_same('supported platform count', 5, count(dw_supported_platforms()));

// Archive names must match the assets published by the release workflow.
$releaseArchives = [
	'linux-amd64'   => ['drupal-watcher-linux-amd64.gz', 'Linux', 'x86_64'],
	'linux-arm64'   => ['drupal-watcher-linux-arm64.gz', 'Linux', 'aarch64'],
	'darwin-amd64'  => ['drupal-watcher-darwin-amd64.gz', 'Darwin', 'x86_64'],
	'darwin-arm64'  => ['drupal-watcher-darwin-arm64.gz', 'Darwin', 'arm64'],
	'windows-amd64' => ['drupal-watcher-windows-amd64.zip', 'WINNT', 'amd64'],
];
foreach ($releaseArchives as $platformName => [$archive, $phpOs, $machine]) {
	$resolved = dw_resolve_platform($phpOs, $machine);
	check_same("release archive for {$platformName}", $archive, $resolved['archiveName']);
}

// Checksums
$digest = str_repeat('a', 64);
check_same('parse plain checksum', $digest, dw_parse_checksum($digest));
check_same('parse uppercase checksum', $digest, dw_parse_checksum(strtoupper($digest)));
check_same('parse checksum with filename', $digest, dw_parse_checksum("  {$digest}  drupal-watcher-linux-amd64.gz\n"));
check_same('parse short checksum rejected', null, dw_parse_checksum('abc123'));
check_same('parse non-hex checksum rejected', null, dw_parse_checksum(str_repeat('z', 64)));
check_same('parse empty checksum rejected', null, dw_parse_checksum(" \n "));

$payload = 'binary payload';
$payloadHash = hash('sha256', $payload);
check_true('matching checksum', dw_checksum_matches($payload, $payloadHash));
check_true('matching checksum case-insensitive', dw_checksum_matches($payload, strtoupper($payloadHash)));
check_true('mismatched checksum rejected', !dw_checksum_matches($payload, str_repeat('0', 64)));

// Checksum skip flag
$previousSkip = getenv('DRUPAL_WATCHER_SKIP_CHECKSUM');
putenv('DRUPAL_WATCHER_SKIP_CHECKSUM=1');
check_true('skip flag true for 1', dw_skip_checksum());
putenv('DRUPAL_WATCHER_SKIP_CHECKSUM=true');
check_true('skip flag true for true', dw_skip_checksum());
putenv('DRUPAL_WATCHER_SKIP_CHECKSUM=0');
check_true('skip flag false for 0', !dw_skip_checksum());
putenv('DRUPAL_WATCHER_SKIP_CHECKSUM');
if ($previousSkip !== false) {
	putenv('DRUPAL_WATCHER_SKIP_CHECKSUM=' . $previousSkip);
}

// Package version and download marker
$tmp = make_temp_dir('dw-install-test');
try {
	$composerJson = $tmp . '/composer.json';
	file_put_contents($composerJson, json_encode(['extra' => ['drupal-watcher-version' => '9.8.7']]));
	check_same('reads expected version', '9.8.7', dw_read_expected_version($composerJson));

	file_put_contents($composerJson, '{invalid');
	check_same('invalid composer.json has no expected version', '', dw_read_expected_version($composerJson));

	check_same('missing composer.json has no expected version', '', dw_read_expected_version($tmp . '/missing.json'));

	file_put_contents($composerJson, json_encode(['extra' => ['drupal-watcher-version' => '']]));
	check_same('empty composer version has no expected version', '', dw_read_expected_version($composerJson));

	// Version precedence: env > package metadata > GitHub latest > fallback.
	check_same('env version wins', '9.9.9', dw_select_version('9.9.9', '1.2.3', '1.2.4'));
	check_same('package version beats latest', '1.2.3', dw_select_version('', '1.2.3', '1.2.4'));
	check_same('latest used without package version', '1.2.4', dw_select_version('', '', '1.2.4'));
	check_same('fallback version when nothing is known', '1.0.0', dw_select_version('', '', ''));

	$installDir = $tmp . '/install';
	mkdir($installDir, 0755, true);
	$binaryPath = $installDir . '/drupal-watcher-go';
	check_true('missing binary needs download', dw_needs_download($installDir, $binaryPath, '1.2.3'));

	file_put_contents($binaryPath, '#!/bin/sh\n');
	chmod($binaryPath, 0755);
	check_true('binary without marker needs download', dw_needs_download($installDir, $binaryPath, '1.2.3'));

	file_put_contents($installDir . '/.binary-version', "1.2.3\n");
	check_true('binary with matching marker is current', !dw_needs_download($installDir, $binaryPath, '1.2.3'));
	check_true('binary with stale marker needs download', dw_needs_download($installDir, $binaryPath, '1.2.4'));

	chmod($binaryPath, 0644);
	check_true('non-executable binary needs download', dw_needs_download($installDir, $binaryPath, '1.2.3'));
} finally {
	remove_dir($tmp);
}

// Vendor binary discovery
$tmp = make_temp_dir('dw-vendor-test');
$previousRuntimeBin = getenv('COMPOSER_RUNTIME_BIN_DIR');
try {
	putenv('COMPOSER_RUNTIME_BIN_DIR');
	$installDir = $tmp . '/package/bin';
	mkdir($installDir, 0755, true);
	mkdir($tmp . '/package/vendor/bin', 0755, true);

	$found = dw_find_vendor_bin($installDir);
	check_same('discovers ancestor vendor/bin', realpath($tmp . '/package/vendor/bin'), $found);

	$override = $tmp . '/runtime-bin';
	mkdir($override, 0755, true);
	putenv('COMPOSER_RUNTIME_BIN_DIR=' . $override);
	check_same('uses COMPOSER_RUNTIME_BIN_DIR', $override, dw_find_vendor_bin($installDir));

	putenv('COMPOSER_RUNTIME_BIN_DIR=' . $tmp . '/does-not-exist');
	check_same('ignores invalid runtime bin env', realpath($tmp . '/package/vendor/bin'), dw_find_vendor_bin($installDir));
} finally {
	putenv('COMPOSER_RUNTIME_BIN_DIR');
	if ($previousRuntimeBin !== false) {
		putenv('COMPOSER_RUNTIME_BIN_DIR=' . $previousRuntimeBin);
	}
	remove_dir($tmp);
}

// Missing package cleanup removes stale proxy and binary.
$tmp = make_temp_dir('dw-cleanup-test');
try {
	$installDir = $tmp . '/package/bin';
	mkdir($installDir, 0755, true);
	$proxy = $tmp . '/package/vendor/bin/drupal-watcher';
	mkdir(dirname($proxy), 0755, true);
	file_put_contents($proxy, 'proxy');
	$binary = $installDir . '/drupal-watcher-go';
	file_put_contents($binary, 'binary');

	$previousRuntimeBin = getenv('COMPOSER_RUNTIME_BIN_DIR');
	putenv('COMPOSER_RUNTIME_BIN_DIR');
	try {
		dw_main($installDir);
	} finally {
		putenv('COMPOSER_RUNTIME_BIN_DIR');
		if ($previousRuntimeBin !== false) {
			putenv('COMPOSER_RUNTIME_BIN_DIR=' . $previousRuntimeBin);
		}
	}
	check_true('missing package.json removes proxy', !file_exists($proxy));
	check_true('missing package.json removes binary', !file_exists($binary));
} finally {
	remove_dir($tmp);
}

// Launcher re-runs installer checks on every launch.
if (PHP_OS_FAMILY !== 'Windows') {
	$previousVersion = getenv('DRUPAL_WATCHER_VERSION');
	putenv('DRUPAL_WATCHER_VERSION');
	$tmp = make_temp_dir('dw-launcher-test');
	try {
		$package = $tmp . '/package';
		$bin = $package . '/bin';
		mkdir($bin, 0755, true);
		copy(__DIR__ . '/install.php', $bin . '/install.php');
		copy(__DIR__ . '/drupal-watcher', $bin . '/drupal-watcher');
		chmod($bin . '/drupal-watcher', 0755);
		$binary = $bin . '/drupal-watcher-go';
		$dummy = "#!/bin/sh\necho \"DUMMY $*\"\nexit 0\n";

		// Without composer.json, install.php deletes the stale binary even when
		// it already exists, proving the launcher invokes the installer.
		file_put_contents($binary, $dummy);
		chmod($binary, 0755);
		[$code, $output] = run_process([PHP_BINARY, $bin . '/drupal-watcher', 'version']);
		check_same('launcher exits 1 when installer removes binary', 1, $code);
		check_true('launcher reports missing binary', strpos($output, 'binary not found') !== false, $output);
		check_true('launcher installer removed stale binary', !file_exists($binary));

		// With matching package metadata and marker, the launcher runs the
		// existing binary without downloading anything.
		file_put_contents($package . '/composer.json', json_encode(['extra' => ['drupal-watcher-version' => '9.8.7']]));
		file_put_contents($binary, $dummy);
		chmod($binary, 0755);
		file_put_contents($bin . '/.binary-version', '9.8.7');
		[$code, $output] = run_process([PHP_BINARY, $bin . '/drupal-watcher', 'version']);
		check_same('launcher runs current binary with exit 0', 0, $code);
		check_true('launcher forwards arguments to binary', strpos($output, 'DUMMY version') !== false, $output);
	} finally {
		if ($previousVersion !== false) {
			putenv('DRUPAL_WATCHER_VERSION=' . $previousVersion);
		}
		remove_dir($tmp);
	}
}

if ($failures !== []) {
	fwrite(STDERR, "install.php tests failed:\n - " . implode("\n - ", $failures) . "\n");
	exit(1);
}
echo "install.php tests passed ({$assertions} assertions)\n";
