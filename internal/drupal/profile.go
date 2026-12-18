// Package drupal detects Drupal, Drush, PHP and environment details for a
// project so defaults and linting can adapt across Drupal 7 through 12.
package drupal

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Profile describes the detected environment of a Drupal project.
type Profile struct {
	Version      string // Detected Drupal version (e.g. "11.2.1"), may be empty.
	Major        int    // Drupal major version (7..12), 0 when unknown.
	PHPVersion   string
	DrushVersion string
	DrushMajor   int
	Runner       string // "", "ddev", or "lando"
}

var (
	cacheMu sync.RWMutex
	cache   = make(map[string]Profile)
)

// ResetCache clears the cached profiles (useful for tests).
func ResetCache() {
	cacheMu.Lock()
	cache = make(map[string]Profile)
	cacheMu.Unlock()
}

var (
	drupalConstRe  = regexp.MustCompile(`const\s+VERSION\s*=\s*['"]([^'"]+)['"]`)
	drupalDefineRe = regexp.MustCompile(`define\(\s*['"]VERSION['"]\s*,\s*['"]([^'"]+)['"]`)
	leadingMajorRe = regexp.MustCompile(`(\d+)`)
	drushVersionRe = regexp.MustCompile(`(?i)drush(?:\s+commandline\s+tool|\s+version)?\s*:?\s*([0-9]+(?:\.[0-9]+)*)`)
	phpVersionRe   = regexp.MustCompile(`(\d+\.\d+(?:\.\d+)?)`)
	docrootCands   = []string{"docroot", "web", "public", "html", "drupal"}
)

// Detect inspects a project root (and its common docroot subdirectories)
// and returns a cached Profile.
func Detect(projectRoot string) Profile {
	abs, err := filepath.Abs(projectRoot)
	if err != nil {
		abs = projectRoot
	}

	cacheMu.RLock()
	if p, ok := cache[abs]; ok {
		cacheMu.RUnlock()
		return p
	}
	cacheMu.RUnlock()

	p := detect(projectRoot, abs)

	cacheMu.Lock()
	cache[abs] = p
	cacheMu.Unlock()
	return p
}

func detect(projectRoot, abs string) Profile {
	var p Profile
	p.Runner = DetectRunner(abs)

	// 1. Try to read the version from core files, starting at the project
	// root and then common docroots.
	var version string
	if v := versionFromCoreFiles(abs); v != "" {
		version = v
	} else {
		for _, cand := range docrootCands {
			if v := versionFromCoreFiles(filepath.Join(abs, cand)); v != "" {
				version = v
				break
			}
		}
	}

	// 2. Fall back to Composer metadata.
	if version == "" {
		version = versionFromComposer(abs)
	}

	p.Version = version
	p.Major = majorFromVersion(version)
	return p
}

func versionFromCoreFiles(dir string) string {
	// Drupal 8+ (including 11 and 12).
	if data, err := os.ReadFile(filepath.Join(dir, "core", "lib", "Drupal.php")); err == nil {
		if m := drupalConstRe.FindSubmatch(data); len(m) > 1 {
			return string(m[1])
		}
	}
	// Drupal 7.
	if data, err := os.ReadFile(filepath.Join(dir, "includes", "bootstrap.inc")); err == nil {
		if m := drupalDefineRe.FindSubmatch(data); len(m) > 1 {
			return string(m[1])
		}
		if m := drupalConstRe.FindSubmatch(data); len(m) > 1 {
			return string(m[1])
		}
	}
	return ""
}

type composerLock struct {
	Packages    []composerPackage `json:"packages"`
	PackagesDev []composerPackage `json:"packages-dev"`
}

type composerPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func versionFromComposer(root string) string {
	if data, err := os.ReadFile(filepath.Join(root, "composer.lock")); err == nil {
		var lock composerLock
		if err := json.Unmarshal(data, &lock); err == nil {
			for _, pkg := range append(lock.Packages, lock.PackagesDev...) {
				switch pkg.Name {
				case "drupal/core", "drupal/core-recommended":
					if v := normalizeVersion(pkg.Version); v != "" {
						return v
					}
				}
			}
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "composer.json")); err == nil {
		var cj struct {
			Require map[string]string `json:"require"`
		}
		if err := json.Unmarshal(data, &cj); err == nil {
			for _, name := range []string{"drupal/core-recommended", "drupal/core"} {
				if constraint, ok := cj.Require[name]; ok {
					if v := normalizeVersion(constraint); v != "" {
						return v
					}
				}
			}
		}
	}
	return ""
}

// normalizeVersion turns strings like "11.2.0", "v10.3.1", "8.9.x-dev",
// "^11.0", ">=10.3" into a dotted numeric version when possible.
func normalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return ""
	}
	// Strip common constraint operators.
	v = strings.TrimLeft(v, "^~><=! ")
	if idx := strings.IndexAny(v, " ,|"); idx >= 0 {
		v = v[:idx]
	}
	if m := leadingMajorRe.FindString(v); m != "" {
		// For bare constraints like "^11" or "11.*", return the major only.
		if !strings.Contains(v, ".") {
			return m
		}
		return v
	}
	return ""
}

func majorFromVersion(version string) int {
	if version == "" {
		return 0
	}
	// Grab the first number in the string (handles "11.2.1", "8.9.x-dev").
	s := strings.TrimPrefix(version, "v")
	idx := strings.IndexAny(s, ".-")
	if idx == 0 {
		s = s[1:]
	}
	start := 0
	for start < len(s) && (s[start] < '0' || s[start] > '9') {
		start++
	}
	end := start
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if start == end {
		return 0
	}
	n, err := strconv.Atoi(s[start:end])
	if err != nil {
		return 0
	}
	return n
}

// DetectRunner walks upwards from dir looking for DDEV or Lando project files.
func DetectRunner(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	for i := 0; i < 4; i++ {
		if fileExists(filepath.Join(abs, ".ddev", "config.yaml")) {
			return "ddev"
		}
		if fileExists(filepath.Join(abs, ".lando.yml")) {
			return "lando"
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			break
		}
		abs = parent
	}
	return ""
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// DetectPHPVersion returns the local PHP version, or "" when unavailable.
func DetectPHPVersion() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "php", "-r", "echo PHP_VERSION;").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ParseDrushVersion extracts the version and major version from
// `drush --version` output.
func ParseDrushVersion(out string) (string, int) {
	m := drushVersionRe.FindStringSubmatch(out)
	if len(m) < 2 {
		return "", 0
	}
	v := m[1]
	return v, majorFromVersion(v)
}

// ParsePHPVersion extracts a PHP version from `php -v` output.
func ParsePHPVersion(out string) string {
	if m := phpVersionRe.FindString(out); m != "" {
		return m
	}
	return ""
}

// DefaultDrushBase returns the base command for running drush for a runner.
func DefaultDrushBase(runner string) string {
	switch runner {
	case "ddev":
		return "ddev drush"
	case "lando":
		return "lando drush"
	default:
		return ""
	}
}

// DocrootBase returns the Drupal root path when running from projectRoot.
func DocrootBase(projectRoot, drupalRoot string) string {
	if filepath.IsAbs(drupalRoot) {
		return drupalRoot
	}
	return filepath.Join(projectRoot, drupalRoot)
}
