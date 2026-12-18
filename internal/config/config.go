package config

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/drupal"
	"github.com/irving-frias/drupal-watcher/internal/utils"
	"github.com/irving-frias/drupal-watcher/pkg/core"
	"github.com/pterm/pterm"
	"github.com/spf13/viper"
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
		"phpCsStandard":   "DRUPAL_WATCHER_PHP_CS_STANDARD",
		"watchMode":       "DRUPAL_WATCHER_WATCH_MODE",
		"pollInterval":    "DRUPAL_WATCHER_POLL_INTERVAL",
		"eventBufferSize": "DRUPAL_WATCHER_EVENT_BUFFER_SIZE",
		"showLogo":        "DRUPAL_WATCHER_SHOW_LOGO",
	}
	for key, env := range envKeys {
		v.BindEnv(key, env)
	}
}

func (m *Manager) loadViper(root string) (Config, bool, error) {
	r := getRoot(root)
	// Drupal file extensions contain dots; do not treat them as nested keys.
	v := viper.NewWithOptions(viper.KeyDelimiter("::"))
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(filepath.Join(r, "configs"))
	v.SetEnvPrefix("DRUPAL_WATCHER")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()
	bindEnv(v)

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
			m.SaveConfig(parsed, r)
		}
	}

	cfg := m.ValidateConfig(parsed, r)

	// Save config if migration fixed outdated commands, so the fix persists
	if commandsNeedMigration(parsed.CommandsPerPattern) {
		m.SaveConfig(cfg, r)
	}

	m.setCachedConfig(r, &cfg)
	return cfg, nil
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

func (m *Manager) SaveConfig(cfg Config, root string) error {
	r := getRoot(root)
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(m.configPath(r), b, 0644); err != nil {
		return err
	}
	m.setCachedConfig(r, nil)
	return nil
}

func (m *Manager) saveYamlConfig(cfg Config, root string) error {
	r := getRoot(root)
	yp := m.yamlConfigPath(r)
	dir := filepath.Dir(yp)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	v := viper.New()
	v.Set("routes", cfg.Routes)
	v.Set("patterns", cfg.Patterns)
	v.Set("excludePatterns", cfg.ExcludePatterns)
	v.Set("debounce", cfg.Debounce)
	v.Set("drushCmd", cfg.DrushCmd)
	v.Set("drushCommand", cfg.DrushCommand)
	v.Set("drushArgs", cfg.DrushArgs)
	v.Set("postClearCommands", cfg.PostClearCommands)
	v.Set("commandsPerPattern", cfg.CommandsPerPattern)
	v.Set("drupalRoot", cfg.DrupalRoot)
	v.Set("notify", cfg.Notify)
	v.Set("sites", cfg.Sites)
	v.Set("skipLint", cfg.SkipLint)
	v.Set("lintCommands", cfg.LintCommands)
	v.Set("phpCsStandard", cfg.PhpCsStandard)
	v.Set("watchMode", cfg.WatchMode)
	v.Set("pollInterval", cfg.PollInterval)
	v.Set("eventBufferSize", cfg.EventBufferSize)
	v.Set("showLogo", cfg.ShowLogo)
	if err := v.WriteConfigAs(yp); err != nil {
		return err
	}
	return nil
}

func (m *Manager) InvalidateConfigCache(root string) {
	r := getRoot(root)
	delete(m.cache, r)
}

// SaveLogoPreference persists the showLogo toggle to the config file.
func SaveLogoPreference(root string, show bool) error {
	r := getRoot(root)
	m := &Manager{}
	yp := m.yamlConfigPath(r)
	v := viper.New()
	v.SetConfigFile(yp)
	if err := v.ReadInConfig(); err != nil {
		return err
	}
	v.Set("showLogo", show)
	return v.WriteConfigAs(yp)
}

// --- PID file ---

func GetPidFile(root string) string {
	return pidPath(root)
}

func WritePid(root string) error {
	if err := os.WriteFile(pidPath(root), []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
		return err
	}
	return WriteStarttime(root)
}

func RemovePid(root string) error {
	err := os.Remove(pidPath(root))
	if err != nil && !os.IsNotExist(err) {
		pterm.Warning.Printfln("Failed to remove PID file: %v", err)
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
	proc, err := os.FindProcess(pid)
	if err != nil {
		return "stale", nil
	}
	if err := proc.Signal(os.Signal(syscall.Signal(0))); err != nil {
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
