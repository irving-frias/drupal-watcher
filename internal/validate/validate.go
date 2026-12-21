package validate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/internal/drupal"
	"github.com/irving-frias/drupal-watcher/internal/drush"
	"github.com/irving-frias/drupal-watcher/pkg/adapters"
)

type Result struct {
	Pass    bool    `json:"pass"`
	Entries []Entry `json:"entries"`
}

type Entry struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	OK      bool   `json:"ok"`
	Warning bool   `json:"warning,omitempty"`
}

// Options controls validation behavior.
type Options struct {
	// Strict treats warning entries as failures.
	Strict bool
}

func Validate(root string) Result {
	return ValidateWithOptions(root, Options{})
}

func ValidateWithOptions(root string, opts Options) Result {
	res := Result{Pass: true}
	mgr := config.NewManager()

	cfg, err := mgr.LoadConfig(root)
	if err != nil {
		res.Entries = append(res.Entries, Entry{Field: "config", Message: fmt.Sprintf("Failed to load config: %v", err)})
		res.Pass = false
		return res
	}

	res.Entries = append(res.Entries, Entry{Field: "config", Message: "Config loaded successfully", OK: true})

	// Validate YAML config
	yp := filepath.Join(root, "configs", "config.yaml")
	if _, err := os.Stat(yp); err == nil {
		res.Entries = append(res.Entries, Entry{Field: "config.yaml", Message: "Found", OK: true})
	} else {
		res.Entries = append(res.Entries, Entry{Field: "config.yaml", Message: "Not found (using JSON legacy)", OK: true, Warning: true})
	}

	validateRawConfigValues(&res, mgr, root)

	// Validate Drupal root
	dr := root
	if cfg.DrupalRoot != nil && *cfg.DrupalRoot != "" {
		if filepath.IsAbs(*cfg.DrupalRoot) {
			dr = *cfg.DrupalRoot
		} else {
			dr = filepath.Join(root, *cfg.DrupalRoot)
		}
	}
	if info, err := os.Stat(dr); err == nil && info.IsDir() {
		res.Entries = append(res.Entries, Entry{Field: "drupalRoot", Message: fmt.Sprintf("Found: %s", dr), OK: true})
	} else {
		res.Entries = append(res.Entries, Entry{Field: "drupalRoot", Message: fmt.Sprintf("Not found: %s", dr)})
		res.Pass = false
	}

	// Environment profile: Drupal/PHP/runner.
	profile := drupal.Detect(root)
	if profile.Version != "" {
		res.Entries = append(res.Entries, Entry{Field: "drupal", Message: fmt.Sprintf("Drupal %s (major %d)", profile.Version, profile.Major), OK: true})
	} else if profile.Major > 0 {
		res.Entries = append(res.Entries, Entry{Field: "drupal", Message: fmt.Sprintf("Drupal major %d detected", profile.Major), OK: true})
	} else {
		res.Entries = append(res.Entries, Entry{Field: "drupal", Message: "Version not detected (generic defaults will be used)", OK: true, Warning: true})
	}
	if runner := profile.Runner; runner != "" {
		res.Entries = append(res.Entries, Entry{Field: "runner", Message: fmt.Sprintf("Detected: %s", runner), OK: true})
	}
	if phpVer := drupal.DetectPHPVersion(); phpVer != "" {
		res.Entries = append(res.Entries, Entry{Field: "php", Message: fmt.Sprintf("Found: PHP %s", phpVer), OK: true})
	} else {
		res.Entries = append(res.Entries, Entry{Field: "php", Message: "PHP not found in PATH"})
		res.Pass = false
	}

	// Validate routes
	for i, r := range cfg.Routes {
		full := filepath.Join(root, r)
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			res.Entries = append(res.Entries, Entry{Field: fmt.Sprintf("routes[%d]", i), Message: fmt.Sprintf("Found: %s", r), OK: true})
		} else {
			res.Entries = append(res.Entries, Entry{Field: fmt.Sprintf("routes[%d]", i), Message: fmt.Sprintf("Not found: %s", r)})
			res.Pass = false
		}
	}

	// Validate patterns
	if len(cfg.Patterns) > 0 {
		res.Entries = append(res.Entries, Entry{Field: "patterns", Message: fmt.Sprintf("%d patterns configured", len(cfg.Patterns)), OK: true})
	}

	// Validate drush using the same resolution used at runtime
	// (DDEV/Lando runner, project vendor/bin, then PATH).
	drushBase := drush.GetCmdForDir(cfg, dr)
	drushResult := drush.RunContext(context.Background(), drushBase, []string{"--version"}, dr)
	if drushResult.ExitCode == 0 || strings.TrimSpace(drushResult.Stdout) != "" || strings.TrimSpace(drushResult.Stderr) != "" {
		rawOut := strings.TrimSpace(drushResult.Stdout + drushResult.Stderr)
		drushVer, drushMajor := drupal.ParseDrushVersion(rawOut)
		msg := fmt.Sprintf("Found: %s", drushBase)
		if drushVer != "" {
			msg = fmt.Sprintf("Found: %s (Drush %s, major %d)", drushBase, drushVer, drushMajor)
		}
		if drushResult.ExitCode != 0 {
			res.Entries = append(res.Entries, Entry{Field: "drush", Message: fmt.Sprintf("Not working (%s): %v", drushBase, rawOut)})
			res.Pass = false
		} else {
			res.Entries = append(res.Entries, Entry{Field: "drush", Message: msg, OK: true})
		}
	} else {
		res.Entries = append(res.Entries, Entry{Field: "drush", Message: fmt.Sprintf("Not found or not working (%s)", drushBase)})
		res.Pass = false
	}

	// Validate PHPCS
	if cfg.PhpCsStandard != "" {
		phpcsPath := findPHPCS(root)
		if phpcsPath != "" {
			res.Entries = append(res.Entries, Entry{Field: "phpcs", Message: fmt.Sprintf("Found: %s", phpcsPath), OK: true})
		} else {
			res.Entries = append(res.Entries, Entry{Field: "phpcs", Message: "phpCsStandard configured but phpcs not found"})
			res.Pass = false
		}
	}

	// Validate sites using the same Drupal root and Drush alias resolution as
	// the runtime multi-site resolver.
	validateSites(&res, root, dr, &cfg)

	// Validate CommandsPerPattern
	for _, pattern := range sortedMapKeys(cfg.CommandsPerPattern) {
		cmd := cfg.CommandsPerPattern[pattern]
		if ok := validateCommand(cmd); !ok {
			res.Entries = append(res.Entries, Entry{Field: fmt.Sprintf("commandsPerPattern[%s]", pattern), Message: fmt.Sprintf("Unknown command: %s", cmd)})
			res.Pass = false
		} else {
			res.Entries = append(res.Entries, Entry{Field: fmt.Sprintf("commandsPerPattern[%s]", pattern), Message: cmd, OK: true})
		}
	}

	// Validate LintCommands
	for _, ext := range sortedMapKeys(cfg.LintCommands) {
		field := fmt.Sprintf("lintCommands[%s]", ext)
		if !validLintExtension(ext) {
			res.Entries = append(res.Entries, Entry{Field: field, Message: fmt.Sprintf("Invalid lint extension %q (expected format like .php or .html.twig)", ext)})
			res.Pass = false
			continue
		}
		cmd := cfg.LintCommands[ext]
		ok, msg := validateLintCommand(cmd, root)
		if ok {
			res.Entries = append(res.Entries, Entry{Field: field, Message: msg, OK: true})
		} else {
			res.Entries = append(res.Entries, Entry{Field: field, Message: msg})
			res.Pass = false
		}
	}

	// Validate PostClearCommands
	for i, cmd := range cfg.PostClearCommands {
		field := fmt.Sprintf("postClearCommands[%d]", i)
		ok, msg := validatePostClearCommand(cmd)
		if ok {
			res.Entries = append(res.Entries, Entry{Field: field, Message: msg, OK: true})
		} else {
			res.Entries = append(res.Entries, Entry{Field: field, Message: msg})
			res.Pass = false
		}
	}

	finalizeResult(&res, opts.Strict)
	return res
}

func finalizeResult(res *Result, strict bool) {
	hasWarnings := false
	for _, entry := range res.Entries {
		if entry.Warning {
			hasWarnings = true
			break
		}
	}
	if res.Pass && strict && hasWarnings {
		res.Pass = false
		res.Entries = append(res.Entries, Entry{Field: "summary", Message: "Some checks failed (warnings treated as errors by --strict)"})
		return
	}
	if res.Pass {
		res.Entries = append(res.Entries, Entry{Field: "summary", Message: "All checks passed", OK: true})
		return
	}
	res.Entries = append(res.Entries, Entry{Field: "summary", Message: "Some checks failed"})
}

var knownCommands = map[string]bool{
	"cr": true, "cache:rebuild": true,
	"cc": true, "cache:clear": true,
	"cc render": true, "cc theme-registry": true,
	"cc plugin": true, "cc css-js": true,
	"cc router": true, "cc entity": true,
	"cc theme": true, "cc registry": true,
	"cc menu": true, "cc all": true,
	"cc block": true, "cc node-types": true,
}

var cacheTypeRe = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func validateCommand(cmd string) bool {
	cmd = strings.TrimSpace(cmd)
	if knownCommands[cmd] {
		return true
	}
	if strings.HasPrefix(cmd, "cc ") {
		parts := strings.Fields(cmd)
		if len(parts) < 2 {
			return false
		}
		for _, t := range strings.Split(parts[1], ",") {
			if t == "" || !cacheTypeRe.MatchString(t) {
				return false
			}
		}
		return true
	}
	return strings.HasPrefix(cmd, "php ") || cmd == "php -l" || cmd == "yaml"
}

var lintExtensionRe = regexp.MustCompile(`^\.[A-Za-z0-9][A-Za-z0-9_-]*(\.[A-Za-z0-9][A-Za-z0-9_-]*)*$`)

func validLintExtension(ext string) bool {
	return lintExtensionRe.MatchString(ext)
}

// validatePostClearCommand checks that a post-clear shell command is not
// empty garbage and, when a POSIX shell is available, parses without syntax
// errors.
func validatePostClearCommand(cmd string) (bool, string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return true, "Ignored (empty command)"
	}
	if strings.ContainsRune(cmd, '\x00') {
		return false, "Invalid post-clear command: contains a NUL byte"
	}
	if sh, err := exec.LookPath("sh"); err == nil {
		out, err := exec.Command(sh, "-n", "-c", cmd).CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return false, fmt.Sprintf("Invalid shell syntax: %s", msg)
		}
	}
	return true, cmd
}

func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func validateLintCommand(cmd, root string) (bool, string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return true, "Disabled"
	}
	if cmd == "yaml" {
		return true, cmd
	}
	tokens, err := adapters.SplitCommand(cmd)
	if err != nil {
		return false, fmt.Sprintf("Invalid lint command: %v", err)
	}
	if len(tokens) == 0 {
		return true, "Disabled"
	}
	if _, ok := adapters.ResolveCommandBinary(tokens[0], root); !ok {
		return false, fmt.Sprintf("Lint command not found: %s", tokens[0])
	}
	return true, cmd
}

func findPHPCS(root string) string {
	candidates := []string{
		filepath.Join(root, "vendor", "bin", "phpcs"),
		filepath.Join(root, "..", "vendor", "bin", "phpcs"),
	}
	for _, c := range candidates {
		if p, _ := exec.LookPath(c); p != "" {
			return p
		}
	}
	if p, _ := exec.LookPath("phpcs"); p != "" {
		return p
	}
	return ""
}

func validateSites(res *Result, projectRoot, drupalRoot string, cfg *config.Config) {
	multiSite := drush.HasMultiSite(drupalRoot)
	if !multiSite && len(cfg.Sites) == 0 {
		return
	}

	aliases, aliasErr := drush.LoadSitesYml(drupalRoot, projectRoot)
	if aliasErr == nil && len(aliases) == 0 {
		aliasErr = errors.New("no usable Drush site aliases found")
	}
	if aliasErr != nil {
		res.Entries = append(res.Entries, Entry{
			Field:   "sites",
			Message: fmt.Sprintf("Site aliases not available: %v", aliasErr),
		})
		res.Pass = false
	}

	names := cfg.Sites
	if len(names) == 0 && multiSite {
		names = drush.MultiSiteNames(drupalRoot)
	}
	for _, name := range names {
		field := fmt.Sprintf("sites/%s", name)
		settings := filepath.Join(drupalRoot, "sites", name, "settings.php")
		hasSettings := false
		if info, err := os.Stat(settings); err == nil && !info.IsDir() {
			hasSettings = true
		}

		if aliasErr == nil {
			site, ok := aliases[name]
			if !ok {
				res.Entries = append(res.Entries, Entry{
					Field:   field,
					Message: fmt.Sprintf("Site alias %q not found in Drush sites configuration", name),
				})
				res.Pass = false
				continue
			}
			if !hasSettings {
				res.Entries = append(res.Entries, Entry{
					Field:   field,
					Message: fmt.Sprintf("settings.php not found at %s", settings),
				})
				res.Pass = false
				continue
			}
			msg := "settings.php found"
			if site.URI != "" {
				msg += fmt.Sprintf(" (alias %s -> %s)", name, site.URI)
			}
			res.Entries = append(res.Entries, Entry{Field: field, Message: msg, OK: true})
			continue
		}

		if hasSettings {
			res.Entries = append(res.Entries, Entry{Field: field, Message: "settings.php found"})
		} else {
			res.Entries = append(res.Entries, Entry{Field: field, Message: fmt.Sprintf("settings.php not found at %s", settings)})
		}
		res.Pass = false
	}
}

var validWatchModes = map[string]bool{
	"auto":     true,
	"fsnotify": true,
	"poll":     true,
	"hybrid":   true,
}

var positiveConfigIntFields = []struct {
	key   string
	field string
}{
	{"debounce", "debounce"},
	{"pollinterval", "pollInterval"},
	{"linttimeoutms", "lintTimeoutMs"},
	{"eventbuffersize", "eventBufferSize"},
}

func rawConfigInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case uint64:
		return int(v), true
	case float64:
		return int(v), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err == nil {
			return n, true
		}
	}
	return 0, false
}

// validateRawConfigValues reports invalid explicitly configured runtime values
// that LoadConfig would otherwise replace with defaults.
func validateRawConfigValues(res *Result, mgr *config.Manager, root string) {
	raw, err := mgr.RawConfigSettings(root)
	if err != nil {
		res.Entries = append(res.Entries, Entry{
			Field:   "configValues",
			Message: fmt.Sprintf("Failed to inspect raw config values: %v", err),
		})
		res.Pass = false
		return
	}
	if len(raw) == 0 {
		return
	}

	if value, ok := raw["watchmode"]; ok {
		mode, isString := value.(string)
		if !isString {
			res.Entries = append(res.Entries, Entry{
				Field:   "watchMode",
				Message: fmt.Sprintf("Invalid watchMode %v (expected auto, fsnotify, poll, or hybrid)", value),
			})
			res.Pass = false
		} else if mode != "" {
			if !validWatchModes[mode] {
				res.Entries = append(res.Entries, Entry{
					Field:   "watchMode",
					Message: fmt.Sprintf("Invalid watchMode %q (expected auto, fsnotify, poll, or hybrid)", mode),
				})
				res.Pass = false
			} else {
				res.Entries = append(res.Entries, Entry{Field: "watchMode", Message: fmt.Sprintf("Found: %s", mode), OK: true})
			}
		}
	}

	for _, spec := range positiveConfigIntFields {
		value, ok := raw[spec.key]
		if !ok {
			continue
		}
		n, valid := rawConfigInt(value)
		if !valid {
			res.Entries = append(res.Entries, Entry{
				Field:   spec.field,
				Message: fmt.Sprintf("Invalid %s value %v (expected a positive integer)", spec.field, value),
			})
			res.Pass = false
			continue
		}
		if n <= 0 {
			res.Entries = append(res.Entries, Entry{
				Field:   spec.field,
				Message: fmt.Sprintf("Invalid %s value %d (expected a positive integer)", spec.field, n),
			})
			res.Pass = false
			continue
		}
		res.Entries = append(res.Entries, Entry{
			Field:   spec.field,
			Message: fmt.Sprintf("Found: %d", n),
			OK:      true,
		})
	}
}

// ErrValidation is returned by RunValidate on failure.
var ErrValidation = errors.New("validation failed")
