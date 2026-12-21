package config

import (
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/drupal"
	"github.com/irving-frias/drupal-watcher/internal/utils"
	"github.com/irving-frias/drupal-watcher/pkg/core"
	"github.com/pterm/pterm"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

func nowMs() int64 { return time.Now().UnixMilli() }

type Config struct {
	Routes             []string          `json:"routes" mapstructure:"routes"`
	Patterns           []string          `json:"patterns" mapstructure:"patterns"`
	ExcludePatterns    []string          `json:"excludePatterns" mapstructure:"excludePatterns"`
	Debounce           int               `json:"debounce" mapstructure:"debounce"`
	DrushCmd           *string           `json:"drushCmd" mapstructure:"drushCmd"`
	DrushCommand       string            `json:"drushCommand" mapstructure:"drushCommand"`
	DrushArgs          []string          `json:"drushArgs" mapstructure:"drushArgs"`
	PostClearCommands  []string          `json:"postClearCommands" mapstructure:"postClearCommands"`
	CommandsPerPattern map[string]string `json:"commandsPerPattern" mapstructure:"commandsPerPattern"`
	DrupalRoot         *string           `json:"drupalRoot" mapstructure:"drupalRoot"`
	Notify             bool              `json:"-" mapstructure:"notify"`
	Sites              []string          `json:"sites,omitempty" mapstructure:"sites"`
	SkipLint           bool              `json:"skipLint,omitempty" mapstructure:"skipLint"`
	LintCommands       map[string]string `json:"lintCommands,omitempty" mapstructure:"lintCommands"`
	LintTimeoutMs      int               `json:"lintTimeoutMs,omitempty" mapstructure:"lintTimeoutMs"`
	PhpCsStandard      string            `json:"phpCsStandard,omitempty" mapstructure:"phpCsStandard"`
	WatchMode          string            `json:"watchMode,omitempty" mapstructure:"watchMode"`
	PollInterval       int               `json:"pollInterval,omitempty" mapstructure:"pollInterval"`
	EventBufferSize    int               `json:"eventBufferSize,omitempty" mapstructure:"eventBufferSize"`
	ShowLogo           bool              `json:"showLogo,omitempty" mapstructure:"showLogo"`
	resolvedSites      []core.SiteInfo
}

func (c Config) GetDrushCmd() *string                     { return c.DrushCmd }
func (c Config) GetDrushCommand() string                  { return c.DrushCommand }
func (c Config) GetDrushArgs() []string                   { return c.DrushArgs }
func (c Config) GetDrupalRoot() *string                   { return c.DrupalRoot }
func (c Config) GetRoutes() []string                      { return c.Routes }
func (c Config) GetPatterns() []string                    { return c.Patterns }
func (c Config) GetExcludePatterns() []string             { return c.ExcludePatterns }
func (c Config) GetDebounce() int                         { return c.Debounce }
func (c Config) GetCommandsPerPattern() map[string]string { return c.CommandsPerPattern }
func (c Config) GetNotify() bool                          { return c.Notify }
func (c Config) GetPostClearCommands() []string           { return c.PostClearCommands }
func (c Config) GetResolvedSites() []core.SiteInfo        { return c.resolvedSites }
func (c Config) GetSkipLint() bool                        { return c.SkipLint }
func (c Config) GetLintCommands() map[string]string       { return c.LintCommands }
func (c Config) GetLintTimeoutMs() int                    { return c.LintTimeoutMs }
func (c Config) GetWatchMode() string                     { return c.WatchMode }
func (c Config) GetPollInterval() int                     { return c.PollInterval }
func (c Config) GetEventBufferSize() int                  { return c.EventBufferSize }
func (c Config) GetPhpCsStandard() string                 { return c.PhpCsStandard }
func (c Config) GetShowLogo() bool                        { return c.ShowLogo }

func (c *Config) SetResolvedSites(sites []core.SiteInfo) { c.resolvedSites = sites }

type Manager struct {
	cache            map[string]*cacheEntry
	customConfigPath string
}

type cacheEntry struct {
	Root   *string `json:"root,omitempty"`
	Config *Config `json:"config,omitempty"`
}

func (m *Manager) setCachedRoot(root string, drupalRoot *string) {
	entry := m.cache[root]
	if entry == nil {
		entry = &cacheEntry{}
		m.cache[root] = entry
	}
	entry.Root = drupalRoot
}

func (m *Manager) setCachedConfig(root string, cfg *Config) {
	entry := m.cache[root]
	if entry == nil {
		entry = &cacheEntry{}
		m.cache[root] = entry
	}
	entry.Config = cfg
}

func NewManager() *Manager {
	return &Manager{cache: make(map[string]*cacheEntry)}
}

func getRoot(r string) string {
	if r != "" {
		return r
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

func (m *Manager) SetCustomConfigPath(p string) {
	m.customConfigPath = p
}

func (m *Manager) configPath(root string) string {
	if m.customConfigPath != "" {
		return m.customConfigPath
	}
	return filepath.Join(getRoot(root), "watcher.config.json")
}

func (m *Manager) yamlConfigPath(root string) string {
	return filepath.Join(getRoot(root), "configs", "config.yaml")
}

func cacheDir() string {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = "/tmp"
	}
	dir := filepath.Join(cache, "drupal-watcher")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return filepath.Join(cache, "drupal-watcher")
	}
	return dir
}

func projectKey(root string) string {
	p := root
	if p == "" || p == "." {
		exe, err := os.Executable()
		if err == nil {
			p = filepath.Dir(exe)
		} else if wd, err := os.Getwd(); err == nil {
			p = wd
		}
	}
	abs, _ := filepath.Abs(p)
	h := md5.Sum([]byte(abs))
	return fmt.Sprintf("%x", h[:8])
}

func pidPath(root string) string {
	return filepath.Join(cacheDir(), ".drupal-watcher-"+projectKey(root)+".pid")
}

func starttimePath(root string) string {
	return filepath.Join(cacheDir(), ".drupal-watcher-"+projectKey(root)+".starttime")
}

func (m *Manager) DetectDrupalRoot(root string) *string {
	r := getRoot(root)
	if e, ok := m.cache[r]; ok && e.Root != nil {
		return e.Root
	}

	if dirExists(filepath.Join(r, "core")) ||
		dirExists(filepath.Join(r, "modules")) ||
		dirExists(filepath.Join(r, "themes")) ||
		fileExists(filepath.Join(r, "index.php")) {
		m.setCachedRoot(r, &r)
		return &r
	}

	for _, dir := range utils.PossibleDocroots {
		fullPath := filepath.Join(r, dir)
		info, err := os.Stat(fullPath)
		if err != nil || !info.IsDir() {
			continue
		}
		if dirExists(filepath.Join(fullPath, "core")) ||
			dirExists(filepath.Join(fullPath, "modules")) ||
			dirExists(filepath.Join(fullPath, "themes")) ||
			fileExists(filepath.Join(fullPath, "index.php")) {
			m.setCachedRoot(r, &dir)
			return &dir
		}
	}

	m.setCachedRoot(r, nil)
	return nil
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func (m *Manager) GetDefaultConfig(root string) Config {
	drupalRoot := "docroot"
	if d := m.DetectDrupalRoot(root); d != nil {
		drupalRoot = *d
	}

	profile := drupal.Detect(getRoot(root))
	patterns := append([]string(nil), utils.DefaultPatterns...)
	routes := []string{
		filepath.ToSlash(filepath.Join(drupalRoot, "modules/custom")),
		filepath.ToSlash(filepath.Join(drupalRoot, "themes/custom")),
	}
	commandsPerPattern := defaultCommandsModern()
	drushCommand := "cr"

	if profile.Major == 7 {
		patterns = defaultPatternsD7()
		commandsPerPattern = defaultCommandsD7()
		drushCommand = "cc all"
		routes = defaultRoutesD7(root, drupalRoot)
	} else if route := recipesRoute(root, drupalRoot); route != "" {
		routes = append(routes, route)
	}

	return Config{
		Routes:             routes,
		Patterns:           patterns,
		Debounce:           800,
		DrushCmd:           nil,
		DrushCommand:       drushCommand,
		DrushArgs:          []string{"--quiet", "--no-ansi"},
		CommandsPerPattern: commandsPerPattern,
		DrupalRoot:         &drupalRoot,
		LintCommands:       defaultLintCommands(),
		LintTimeoutMs:      30000,
		WatchMode:          "auto",
		PollInterval:       2000,
		EventBufferSize:    500,
		ShowLogo:           true,
	}
}

func defaultLintCommands() map[string]string {
	return map[string]string{
		".php":     "php -l",
		".module":  "php -l",
		".install": "php -l",
		".theme":   "php -l",
		".inc":     "php -l",
		".profile": "php -l",
		".engine":  "php -l",
		".yml":     "yaml",
		".yaml":    "yaml",
	}
}

func defaultCommandsModern() map[string]string {
	return map[string]string{
		".html.twig":       "cc render",
		".twig":            "cc render",
		".theme":           "cc theme-registry",
		".module":          "cc plugin",
		".install":         "cc plugin",
		".profile":         "cc plugin",
		".engine":          "cc plugin",
		".inc":             "cc plugin",
		".php":             "cc plugin",
		".yml":             "cc plugin",
		".info.yml":        "cr",
		".services.yml":    "cr",
		".routing.yml":     "cr",
		".permissions.yml": "cr",
		".links.menu.yml":  "cr",
		".libraries.yml":   "cr",
		".breakpoints.yml": "cr",
		".recipe.yml":      "cr",
		".css":             "cc css-js",
		".js":              "cc css-js",
	}
}

func defaultPatternsD7() []string {
	return []string{
		".tpl.php", ".php", ".module", ".inc", ".install", ".theme", ".info",
		".css", ".js",
	}
}

func defaultCommandsD7() map[string]string {
	return map[string]string{
		".tpl.php": "cc theme-registry",
		".theme":   "cc theme-registry",
		".php":     "cc registry",
		".module":  "cc registry",
		".inc":     "cc registry",
		".install": "cc registry",
		".info":    "cc registry",
		".css":     "cc css-js",
		".js":      "cc css-js",
	}
}

// recipesRoute returns the route for a project's recipes directory when it
// exists under the Drupal docroot or the project root.
func recipesRoute(root, drupalRoot string) string {
	base := getRoot(root)
	if abs, err := filepath.Abs(base); err == nil {
		base = abs
	}
	dr := drupalRoot
	if dr == "" {
		dr = base
	} else if !filepath.IsAbs(dr) {
		dr = filepath.Join(base, dr)
	}
	candidates := []string{
		filepath.Join(dr, "recipes"),
		filepath.Join(base, "recipes"),
	}
	for _, cand := range candidates {
		if info, err := os.Stat(cand); err != nil || !info.IsDir() {
			continue
		}
		if rel, err := filepath.Rel(base, cand); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
		return filepath.ToSlash(cand)
	}
	return ""
}

// defaultRoutesD7 returns Drupal 7 module/theme routes. When the project root
// is itself the Drupal root, routes stay relative to the project.
func defaultRoutesD7(root, drupalRoot string) []string {
	base := getRoot(root)
	same := false
	if absBase, err := filepath.Abs(base); err == nil {
		if absDr, err2 := filepath.Abs(drupalRoot); err2 == nil {
			same = absBase == absDr
		} else if absDr, err2 := filepath.Abs(filepath.Join(base, drupalRoot)); err2 == nil {
			same = absBase == absDr
		}
	}
	if same || filepath.IsAbs(drupalRoot) {
		return []string{"sites/all/modules/custom", "sites/all/themes/custom"}
	}
	return []string{
		filepath.ToSlash(filepath.Join(drupalRoot, "sites/all/modules/custom")),
		filepath.ToSlash(filepath.Join(drupalRoot, "sites/all/themes/custom")),
	}
}

func bindEnv(v *viper.Viper) {
	envKeys := map[string]string{
		"debounce":        "DRUPAL_WATCHER_DEBOUNCE",
		"drushCmd":        "DRUPAL_WATCHER_DRUSH_CMD",
		"drushCommand":    "DRUPAL_WATCHER_DRUSH_COMMAND",
		"drupalRoot":      "DRUPAL_WATCHER_DRUPAL_ROOT",
		"notify":          "DRUPAL_WATCHER_NOTIFY",
		"skipLint":        "DRUPAL_WATCHER_SKIP_LINT",
		"lintTimeoutMs":   "DRUPAL_WATCHER_LINT_TIMEOUT_MS",
		"phpCsStandard":   "DRUPAL_WATCHER_PHP_CS_STANDARD",
		"watchMode":       "DRUPAL_WATCHER_WATCH_MODE",
		"pollInterval":    "DRUPAL_WATCHER_POLL_INTERVAL",
		"eventBufferSize": "DRUPAL_WATCHER_EVENT_BUFFER_SIZE",
		"showLogo":        "DRUPAL_WATCHER_SHOW_LOGO",
	}
	for key, env := range envKeys {
		_ = v.BindEnv(key, env)
	}
}

func newConfigViper(root string) *viper.Viper {
	// Drupal file extensions contain dots; do not treat them as nested keys.
	v := viper.NewWithOptions(viper.KeyDelimiter("::"))
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(filepath.Join(root, "configs"))
	v.SetEnvPrefix("DRUPAL_WATCHER")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()
	bindEnv(v)
	return v
}

func (m *Manager) loadViper(root string) (Config, bool, error) {
	r := getRoot(root)
	v := newConfigViper(r)

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			return Config{}, false, nil
		}
		return Config{}, false, fmt.Errorf("read YAML config: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, false, fmt.Errorf("decode YAML config: %w", err)
	}

	return cfg, true, nil
}

// RawConfigSettings returns the effective raw configuration values before
// defaults, normalization, and migrations are applied. Keys are lowercased
// to match viper's handling of YAML. Environment overrides bound for YAML
// config are included. It returns nil when no config file exists; for legacy
// JSON configs it returns the decoded JSON object.
func (m *Manager) RawConfigSettings(root string) (map[string]any, error) {
	r := getRoot(root)
	v := newConfigViper(r)
	err := v.ReadInConfig()
	if err == nil {
		settings := v.AllSettings()
		out := make(map[string]any, len(settings))
		for k, val := range settings {
			out[strings.ToLower(k)] = val
		}
		return out, nil
	}
	if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
		return nil, fmt.Errorf("read YAML config: %w", err)
	}

	cp := m.configPath(r)
	data, err := os.ReadFile(cp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	out := make(map[string]any, len(parsed))
	for k, val := range parsed {
		out[strings.ToLower(k)] = val
	}
	return out, nil
}

func (m *Manager) LoadConfig(root string) (Config, error) {
	r := getRoot(root)
	if e, ok := m.cache[r]; ok && e.Config != nil {
		return *e.Config, nil
	}

	// Try YAML + Viper first
	if cfg, ok, err := m.loadViper(r); err != nil {
		return Config{}, err
	} else if ok {
		cfg = m.ValidateConfig(cfg, r)
		m.setCachedConfig(r, &cfg)
		return cfg, nil
	}

	// Fallback to JSON
	cp := m.configPath(r)
	data, err := os.ReadFile(cp)
	if err != nil {
		def := m.GetDefaultConfig(r)
		if err := m.saveYamlConfig(def, r); err != nil {
			return def, fmt.Errorf("failed to create config: %w", err)
		}
		pterm.Info.Printfln("Created %s with defaults.", utils.Cyan("configs/config.yaml"))
		m.setCachedConfig(r, &def)
		return def, nil
	}

	var parsed Config
	if err := json.Unmarshal(data, &parsed); err != nil {
		pterm.Error.Printfln("Failed to read %s. Using defaults.", utils.Cyan("watcher.config.json"))
		def := m.GetDefaultConfig(r)
		m.setCachedConfig(r, &def)
		return def, nil
	}

	if parsed.DrupalRoot == nil {
		if d := m.DetectDrupalRoot(r); d != nil {
			parsed.DrupalRoot = d
			// Update routes with new docroot
			for i, route := range parsed.Routes {
				parts := strings.SplitN(route, "/", 2)
				if len(parts) > 0 {
					for _, dr := range utils.PossibleDocroots {
						if parts[0] == dr && parts[0] != *d {
							parsed.Routes[i] = strings.Replace(route, parts[0], *d, 1)
							break
						}
					}
				}
			}
			_ = m.SaveConfig(parsed, r)
		}
	}

	cfg := m.ValidateConfig(parsed, r)

	// Save config if migration fixed outdated commands, so the fix persists
	if commandsNeedMigration(parsed.CommandsPerPattern) {
		_ = m.SaveConfig(cfg, r)
	}

	m.setCachedConfig(r, &cfg)
	return cfg, nil
}

// LoadConfigFresh reads and validates the configuration from disk without
// reading or mutating the manager cache and without creating default files or
// persisting migrations. It supports configs/config.yaml (with environment
// overrides) and the legacy watcher.config.json. It returns an error when no
// config file exists or when the configuration is invalid.
func (m *Manager) LoadConfigFresh(root string) (Config, error) {
	r := getRoot(root)
	if cfg, ok, err := m.loadViper(r); err != nil {
		return Config{}, err
	} else if ok {
		return m.ValidateConfig(cfg, r), nil
	}

	cp := m.configPath(r)
	data, err := os.ReadFile(cp)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, fmt.Errorf("config not found: %s", filepath.Join(r, "configs", "config.yaml"))
		}
		return Config{}, fmt.Errorf("read legacy config %s: %w", cp, err)
	}
	var parsed Config
	if err := json.Unmarshal(data, &parsed); err != nil {
		return Config{}, fmt.Errorf("decode legacy config %s: %w", cp, err)
	}
	return m.ValidateConfig(parsed, r), nil
}

func (m *Manager) ValidateConfig(cfg Config, root string) Config {
	def := m.GetDefaultConfig(root)
	if len(cfg.Routes) == 0 {
		cfg.Routes = def.Routes
	}
	if len(cfg.Patterns) == 0 {
		cfg.Patterns = def.Patterns
	}
	if cfg.ExcludePatterns == nil {
		cfg.ExcludePatterns = def.ExcludePatterns
	}
	if cfg.Debounce <= 0 {
		cfg.Debounce = def.Debounce
	}
	if cfg.DrushCommand == "" {
		cfg.DrushCommand = def.DrushCommand
	}
	if cfg.DrushArgs == nil {
		cfg.DrushArgs = def.DrushArgs
	}
	if cfg.PostClearCommands == nil {
		cfg.PostClearCommands = def.PostClearCommands
	}
	if cfg.CommandsPerPattern == nil {
		cfg.CommandsPerPattern = def.CommandsPerPattern
	} else {
		// Deep merge: defaults first, then user overrides
		merged := make(map[string]string)
		for k, v := range def.CommandsPerPattern {
			merged[k] = v
		}
		for k, v := range cfg.CommandsPerPattern {
			merged[k] = v
		}
		cfg.CommandsPerPattern = merged
	}
	if cfg.DrupalRoot == nil {
		cfg.DrupalRoot = def.DrupalRoot
	}
	if cfg.LintCommands == nil {
		cfg.LintCommands = def.LintCommands
	} else {
		// Deep merge: defaults first, then user overrides. An explicit empty
		// value disables linting for that extension.
		merged := make(map[string]string)
		for k, v := range def.LintCommands {
			merged[k] = v
		}
		for k, v := range cfg.LintCommands {
			merged[k] = v
		}
		cfg.LintCommands = merged
	}
	if cfg.LintTimeoutMs <= 0 {
		cfg.LintTimeoutMs = def.LintTimeoutMs
	}
	if cfg.WatchMode == "" {
		cfg.WatchMode = "auto"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = def.PollInterval
	}
	if cfg.EventBufferSize <= 0 {
		cfg.EventBufferSize = def.EventBufferSize
	}
	if cfg.DrupalRoot != nil && drupal.Detect(getRoot(root)).Major != 7 {
		if route := recipesRoute(root, *cfg.DrupalRoot); route != "" {
			found := false
			for _, r := range cfg.Routes {
				if filepath.ToSlash(strings.TrimRight(filepath.Clean(r), "/")) == route {
					found = true
					break
				}
			}
			if !found {
				cfg.Routes = append(cfg.Routes, route)
			}
		}
	}
	// Normalize routes
	for i, r := range cfg.Routes {
		cfg.Routes[i] = strings.TrimRight(filepath.ToSlash(filepath.Clean(r)), "/")
	}
	// Auto-migrate known outdated commands
	cfg.CommandsPerPattern = migrateCommands(cfg.CommandsPerPattern)
	return cfg
}

var commandMigrations = map[string]string{
	"cc twig":     "cc render",
	"cc bin twig": "cc render",
	"cc all":      "cr",
}

func commandsNeedMigration(cmds map[string]string) bool {
	if cmds == nil {
		return false
	}
	for _, cmd := range cmds {
		if replacement, ok := commandMigrations[cmd]; ok && replacement != cmd {
			return true
		}
	}
	return false
}

func migrateCommands(cmds map[string]string) map[string]string {
	if cmds == nil {
		return cmds
	}
	migrated := false
	for pattern, cmd := range cmds {
		if replacement, ok := commandMigrations[cmd]; ok && replacement != cmd {
			cmds[pattern] = replacement
			pterm.Info.Printfln("  %s → %s", cmd, replacement)
			migrated = true
		}
	}
	if migrated {
		pterm.Info.Println("Auto-migrated outdated CommandsPerPattern.")
		pterm.Info.Printfln("Delete %s for fresh defaults.", utils.Cyan("watcher.config.json"))
	}
	return cmds
}

// writeFileAtomic writes data to path via a temporary file in the same
// directory and renames it into place so readers never observe partial writes.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// SaveYAMLConfig writes cfg to configs/config.yaml for root using an atomic
// write, creating the configs directory when needed.
func (m *Manager) SaveYAMLConfig(cfg Config, root string) error {
	return m.saveYamlConfig(cfg, root)
}

func (m *Manager) SaveConfig(cfg Config, root string) error {
	r := getRoot(root)
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(m.configPath(r), b, 0644); err != nil {
		return err
	}
	m.setCachedConfig(r, nil)
	return nil
}

// yamlConfig mirrors Config with camelCase YAML keys. Encoding with yaml.v3
// avoids viper lowercasing keys when writing configs/config.yaml.
type yamlConfig struct {
	Routes             []string          `yaml:"routes"`
	Patterns           []string          `yaml:"patterns"`
	ExcludePatterns    []string          `yaml:"excludePatterns"`
	Debounce           int               `yaml:"debounce"`
	DrushCmd           *string           `yaml:"drushCmd"`
	DrushCommand       string            `yaml:"drushCommand"`
	DrushArgs          []string          `yaml:"drushArgs"`
	PostClearCommands  []string          `yaml:"postClearCommands"`
	CommandsPerPattern map[string]string `yaml:"commandsPerPattern"`
	DrupalRoot         *string           `yaml:"drupalRoot"`
	Notify             bool              `yaml:"notify"`
	Sites              []string          `yaml:"sites"`
	SkipLint           bool              `yaml:"skipLint"`
	LintCommands       map[string]string `yaml:"lintCommands"`
	LintTimeoutMs      int               `yaml:"lintTimeoutMs"`
	PhpCsStandard      string            `yaml:"phpCsStandard"`
	WatchMode          string            `yaml:"watchMode"`
	PollInterval       int               `yaml:"pollInterval"`
	EventBufferSize    int               `yaml:"eventBufferSize"`
	ShowLogo           bool              `yaml:"showLogo"`
}

func (m *Manager) saveYamlConfig(cfg Config, root string) error {
	r := getRoot(root)
	yp := m.yamlConfigPath(r)
	dir := filepath.Dir(yp)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	doc := yamlConfig{
		Routes:             cfg.Routes,
		Patterns:           cfg.Patterns,
		ExcludePatterns:    cfg.ExcludePatterns,
		Debounce:           cfg.Debounce,
		DrushCmd:           cfg.DrushCmd,
		DrushCommand:       cfg.DrushCommand,
		DrushArgs:          cfg.DrushArgs,
		PostClearCommands:  cfg.PostClearCommands,
		CommandsPerPattern: cfg.CommandsPerPattern,
		DrupalRoot:         cfg.DrupalRoot,
		Notify:             cfg.Notify,
		Sites:              cfg.Sites,
		SkipLint:           cfg.SkipLint,
		LintCommands:       cfg.LintCommands,
		LintTimeoutMs:      cfg.LintTimeoutMs,
		PhpCsStandard:      cfg.PhpCsStandard,
		WatchMode:          cfg.WatchMode,
		PollInterval:       cfg.PollInterval,
		EventBufferSize:    cfg.EventBufferSize,
		ShowLogo:           cfg.ShowLogo,
	}
	if doc.ExcludePatterns == nil {
		doc.ExcludePatterns = []string{}
	}
	if doc.PostClearCommands == nil {
		doc.PostClearCommands = []string{}
	}
	if doc.Sites == nil {
		doc.Sites = []string{}
	}
	if doc.LintCommands == nil {
		doc.LintCommands = map[string]string{}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return writeFileAtomic(yp, out, 0644)
}

func (m *Manager) InvalidateConfigCache(root string) {
	r := getRoot(root)
	delete(m.cache, r)
}

// SaveLogoPreference persists the showLogo toggle to the config file while
// preserving comments, key casing, and any unknown fields.
func SaveLogoPreference(root string, show bool) error {
	r := getRoot(root)
	m := &Manager{}
	yp := m.yamlConfigPath(r)
	data, err := os.ReadFile(yp)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	if err := setYAMLMappingValue(&doc, "showLogo", &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!bool",
		Value: strconv.FormatBool(show),
	}); err != nil {
		return err
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return err
	}
	return writeFileAtomic(yp, out, 0644)
}

func setYAMLMappingValue(doc *yaml.Node, key string, value *yaml.Node) error {
	if doc.Kind == yaml.DocumentNode {
		if len(doc.Content) == 0 {
			doc.Content = []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}
		}
		doc = doc.Content[0]
	}
	if doc.Kind != yaml.MappingNode {
		return fmt.Errorf("expected YAML mapping at document root")
	}
	for i := 0; i+1 < len(doc.Content); i += 2 {
		if strings.EqualFold(doc.Content[i].Value, key) {
			doc.Content[i+1] = value
			return nil
		}
	}
	doc.Content = append(doc.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		value,
	)
	return nil
}

// --- PID file ---

func GetPidFile(root string) string {
	return pidPath(root)
}

// ErrAlreadyRunning is returned by WritePid when another live watcher owns
// the PID file for the same project root.
var ErrAlreadyRunning = errors.New("another drupal-watcher instance is already running")

// WritePid atomically acquires the per-project PID file. If an existing PID
// belongs to a live process it returns an error wrapping ErrAlreadyRunning.
// Stale PID files left by crashed processes are removed and replaced.
func WritePid(root string) error {
	path := pidPath(root)
	pid := []byte(strconv.Itoa(os.Getpid()))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	for attempt := 0; attempt < 3; attempt++ {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			_, writeErr := f.Write(pid)
			closeErr := f.Close()
			if writeErr != nil {
				_ = os.Remove(path)
				return writeErr
			}
			if closeErr != nil {
				_ = os.Remove(path)
				return closeErr
			}
			if err := WriteStarttime(root); err != nil {
				_ = os.Remove(path)
				return err
			}
			return nil
		}
		if !os.IsExist(err) {
			return err
		}
		existing := strings.TrimSpace(readFileString(path))
		existingPID, convErr := strconv.Atoi(existing)
		if convErr == nil && existingPID > 0 && processAlive(existingPID) {
			return fmt.Errorf("%w (PID %d)", ErrAlreadyRunning, existingPID)
		}
		// Stale or malformed PID file: remove it and retry acquisition.
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return fmt.Errorf("%w: could not acquire PID file %s", ErrAlreadyRunning, path)
}

func readFileString(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

// RemovePid removes the PID file only when it belongs to the current process,
// so a rejected second instance never deletes the running instance's PID.
func RemovePid(root string) error {
	path := pidPath(root)
	if data, err := os.ReadFile(path); err == nil {
		if pid, convErr := strconv.Atoi(strings.TrimSpace(string(data))); convErr == nil && pid != os.Getpid() {
			return nil
		}
	}
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		pterm.Warning.Printfln("Failed to remove PID file: %v", err)
		return nil
	}
	_ = RemoveStarttime(root)
	return nil
}

func CheckPid(root string) (interface{}, error) {
	data, err := os.ReadFile(pidPath(root))
	if err != nil {
		return nil, nil // no PID file
	}
	pidStr := strings.TrimSpace(string(data))
	if pidStr == "" {
		return nil, nil
	}
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		return nil, nil
	}
	if !processAlive(pid) {
		return "stale", nil
	}
	return pidStr, nil
}

// --- Start time ---

func WriteStarttime(root string) error {
	return os.WriteFile(starttimePath(root), []byte(strconv.FormatInt(nowMs(), 10)), 0600)
}

func GetStarttime(root string) (int64, error) {
	data, err := os.ReadFile(starttimePath(root))
	if err != nil {
		return 0, nil
	}
	t := strings.TrimSpace(string(data))
	if t == "" {
		return 0, nil
	}
	return strconv.ParseInt(t, 10, 64)
}

func RemoveStarttime(root string) error {
	err := os.Remove(starttimePath(root))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
