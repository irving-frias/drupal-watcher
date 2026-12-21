# Drupal Watcher — Project Map

> Auto-generated dependency and structure map.
> Regenerate with: `./scripts/project_map.sh`

## Entry Point

```
cmd/drupal-watcher/main.go
  └─ main() → crea App con 5 módulos:
       config → watcher → executor → orchestrator → ui
     Escribe PID, corre health check, arranca App
```

## File Tree
```
./cmd/drupal-watcher/main.go
./internal/app/app.go
./internal/app/eventbus/bus.go
./internal/app/modules/orchestrator/engine.go
./internal/app/modules/orchestrator/register.go
./internal/app/modules/register.go
./internal/app/modules/ui/headless.go
./internal/app/modules/ui/register.go
./internal/app/types.go
./internal/app/version.go
./internal/config/config.go
./internal/config/pid_unix.go
./internal/config/pid_windows.go
./internal/drupal/profile.go
./internal/drush/drush.go
./internal/drush/sites.go
./internal/health/check.go
./internal/metrics/metrics.go
./internal/training/training.go
./internal/ui/drupal_logo.go
./internal/ui/messages.go
./internal/ui/model.go
./internal/ui/powermode.go
./internal/ui/styles.go
./internal/ui/tui.go
./internal/ui/update.go
./internal/ui/view.go
./internal/utils/utils.go
./internal/validate/validate.go
./internal/xdebug/detect.go
./pkg/adapters/command_lint.go
./pkg/adapters/drush_executor.go
./pkg/adapters/dry_run_executor.go
./pkg/adapters/fsnotify_watcher.go
./pkg/adapters/hybrid_watcher.go
./pkg/adapters/lint_cache.go
./pkg/adapters/php_lint.go
./pkg/adapters/phpcs_lint.go
./pkg/adapters/polling_watcher.go
./pkg/adapters/regex_filter.go
./pkg/adapters/slog_logger.go
./pkg/adapters/yaml_lint.go
./pkg/adapters/yaml_schema.go
./pkg/core/interfaces.go
./pkg/core/lint.go
./pkg/core/models.go
```

## Package Dependencies
```
internal/app/modules/orchestrator: internal/app, internal/app/eventbus, internal/app/modules, internal/config, internal/metrics, pkg/adapters, pkg/core
internal/app/modules/ui: internal/app, internal/app/eventbus, internal/app/modules/orchestrator, internal/config, internal/ui, pkg/core
internal/app/modules: internal/app, internal/config, internal/drush, pkg/adapters, pkg/core
internal/app: internal/app/eventbus
internal/config: internal/drupal, internal/utils, pkg/core
internal/drush: internal/drupal
internal/training: internal/metrics
internal/ui: internal/config, internal/drupal, internal/drush, internal/training, internal/utils, internal/xdebug, pkg/core
internal/validate: internal/config, internal/drupal, internal/drush, pkg/adapters
internal/xdebug: internal/drupal
pkg/adapters: internal/drush, pkg/core
```

## Interfaces
```
internal/drush/drush.go → type DrushConfig interface {
internal/drush/drush.go → type postClearConfig interface {
internal/ui/model.go → type EngineInfo interface {
internal/ui/model.go → type LintController interface {
internal/utils/utils.go → type SectionItem interface{}
internal/xdebug/detect.go → type commandRunner interface {
pkg/adapters/drush_executor.go → type DrushConfig interface {
pkg/core/interfaces.go → type CommandExecutor interface {
pkg/core/interfaces.go → type EventFilter interface {
pkg/core/interfaces.go → type Watcher interface {
pkg/core/lint.go → type ContextLintChecker interface {
pkg/core/lint.go → type LintChecker interface {
```

## Key Types
```
internal/app/app.go → type RegisterFn func(i do.Injector) error
internal/app/eventbus/bus.go → type EventBus struct {
internal/app/modules/orchestrator/engine.go → type Engine struct {
internal/app/modules/orchestrator/engine.go → type EngineConfig struct {
internal/app/modules/orchestrator/engine.go → type ReloadedConfig struct {
internal/app/types.go → type DrupalRoot string
internal/app/types.go → type DryRun bool
internal/app/types.go → type WorkDir string
internal/config/config.go → type Config struct {
internal/config/config.go → type Manager struct {
internal/drupal/profile.go → type Profile struct {
internal/drush/drush.go → type DrushResult struct {
internal/drush/sites.go → type Site struct {
internal/metrics/metrics.go → type SnapshotData struct {
internal/metrics/metrics.go → type Stats struct {
internal/training/training.go → type Suggestion struct {
internal/ui/drupal_logo.go → type DrupalLogo struct{}
internal/ui/model.go → type Model struct {
internal/ui/powermode.go → type Particle struct {
internal/ui/powermode.go → type ParticleType int
internal/ui/powermode.go → type PowerLevel int
internal/ui/powermode.go → type PowerMode struct {
internal/utils/utils.go → type MemStats struct {
internal/validate/validate.go → type Entry struct {
internal/validate/validate.go → type Options struct {
internal/validate/validate.go → type Result struct {
pkg/adapters/command_lint.go → type CommandLintChecker struct {
pkg/adapters/drush_executor.go → type DrushExecutor struct {
pkg/adapters/drush_executor.go → type SiteAwareDrushExecutor struct {
pkg/adapters/dry_run_executor.go → type DryRunExecutor struct{}
pkg/adapters/fsnotify_watcher.go → type FSNotifyWatcher struct {
pkg/adapters/fsnotify_watcher.go → type WatcherOptions struct {
pkg/adapters/hybrid_watcher.go → type HybridWatcher struct {
pkg/adapters/lint_cache.go → type CachingLintChecker struct {
pkg/adapters/php_lint.go → type PhpLintChecker struct{}
pkg/adapters/phpcs_lint.go → type PhpCsLintChecker struct {
pkg/adapters/polling_watcher.go → type PollingWatcher struct {
pkg/adapters/regex_filter.go → type DotfileFilter struct{}
pkg/adapters/regex_filter.go → type ExcludeFilter struct {
pkg/adapters/regex_filter.go → type PatternFilter struct {
pkg/adapters/yaml_lint.go → type YamlLintChecker struct{}
pkg/core/interfaces.go → type SiteInfo struct {
pkg/core/lint.go → type LintResult struct {
pkg/core/models.go → type EngineEvent struct {
pkg/core/models.go → type EngineEventType int
pkg/core/models.go → type ExecutionResult struct {
pkg/core/models.go → type FileEvent struct {
pkg/core/models.go → type Op int
```

## Exported Functions
```
internal/app/app.go → func Setup(fns ...RegisterFn) (do.Injector, error) {
internal/app/app.go → func Shutdown(i do.Injector, ctx context.Context) error {
internal/app/eventbus/bus.go → func New() *EventBus {
internal/app/modules/orchestrator/engine.go → func DefaultDebounce() int {
internal/app/modules/orchestrator/engine.go → func NewEngine(cfg EngineConfig) *Engine {
internal/app/modules/orchestrator/register.go → func Register(i do.Injector) error {
internal/app/modules/orchestrator/register.go → func Run(i do.Injector, ctx context.Context) error {
internal/app/modules/register.go → func NormalizeRoutes(cfg *config.Config, workDir string) {
internal/app/modules/register.go → func RegisterExecutor(i do.Injector) error {
internal/app/modules/register.go → func RegisterWatcher(i do.Injector) error {
internal/app/modules/register.go → func ResolveSites(cfg *config.Config, drupalRoot, workDir string) error {
internal/app/modules/register.go → func(i do.Injector) error {
internal/app/modules/register.go → func(i do.Injector) error {
internal/app/modules/ui/headless.go → func RunHeadless(ctx context.Context, i do.Injector, jsonMode bool) error {
internal/app/modules/ui/headless.go → func RunHeadlessOn(ctx context.Context, bus *eventbus.EventBus, out io.Writer, jsonMode bool) error {
internal/app/modules/ui/headless.go → func RunHeadlessTo(ctx context.Context, i do.Injector, out io.Writer, jsonMode bool) error {
internal/app/modules/ui/register.go → func Register(i do.Injector) error {
internal/app/modules/ui/register.go → func Run(ctx context.Context, i do.Injector) error {
internal/app/version.go → func PkgVersion() string {
internal/config/config.go → func CheckPid(root string) (interface{}, error) {
internal/config/config.go → func GetPidFile(root string) string {
internal/config/config.go → func GetStarttime(root string) (int64, error) {
internal/config/config.go → func NewManager() *Manager {
internal/config/config.go → func RemovePid(root string) error {
internal/config/config.go → func RemoveStarttime(root string) error {
internal/config/config.go → func SaveLogoPreference(root string, show bool) error {
internal/config/config.go → func WritePid(root string) error {
internal/config/config.go → func WriteStarttime(root string) error {
internal/drupal/profile.go → func DefaultDrushBase(runner string) string {
internal/drupal/profile.go → func Detect(projectRoot string) Profile {
internal/drupal/profile.go → func DetectPHPVersion() string {
internal/drupal/profile.go → func DetectRunner(dir string) string {
internal/drupal/profile.go → func DocrootBase(projectRoot, drupalRoot string) string {
internal/drupal/profile.go → func ParseDrushVersion(out string) (string, int) {
internal/drupal/profile.go → func ParsePHPVersion(out string) string {
internal/drupal/profile.go → func ResetCache() {
internal/drush/drush.go → func GetCmd(cfg DrushConfig) string {
internal/drush/drush.go → func GetCmdForDir(cfg DrushConfig, dir string) string {
internal/drush/drush.go → func HealthCheck(cfg DrushConfig) bool {
internal/drush/drush.go → func NotifyOS(title, message string) {
internal/drush/drush.go → func ResetCmdCache() {
internal/drush/drush.go → func Run(drushBase string, args []string) DrushResult {
internal/drush/drush.go → func RunCacheClears(cfg DrushConfig, commands []string) DrushResult {
internal/drush/drush.go → func RunCacheClearsContext(ctx context.Context, cfg DrushConfig, commands []string, dir string) DrushResult {
internal/drush/drush.go → func RunContext(ctx context.Context, drushBase string, args []string, dir string) DrushResult {
internal/drush/sites.go → func FilterSites(all map[string]Site, include, exclude []string) map[string]Site {
internal/drush/sites.go → func HasMultiSite(drupalRoot string) bool {
internal/drush/sites.go → func LoadSitesYml(drupalRoot, projectRoot string) (map[string]Site, error) {
internal/drush/sites.go → func MultiSiteNames(drupalRoot string) []string {
internal/health/check.go → func Run(ctx context.Context) {
internal/metrics/metrics.go → func Init() {
internal/metrics/metrics.go → func RecordChange() {
internal/metrics/metrics.go → func RecordClear(siteName string) {
internal/metrics/metrics.go → func RecordError() {
internal/metrics/metrics.go → func Save(path string) error {
internal/metrics/metrics.go → func Snapshot() SnapshotData {
internal/training/training.go → func Get() []Suggestion {
internal/training/training.go → func Load(path string) error {
internal/training/training.go → func Random() *Suggestion {
internal/ui/drupal_logo.go → func NewDrupalLogo() *DrupalLogo {
internal/ui/model.go → func NewModel(eventChan <-chan core.EngineEvent, info EngineInfo, root string, showLogo bool) *Model {
internal/ui/powermode.go → func NewPowerMode() *PowerMode {
internal/ui/tui.go → func Run(eventChan <-chan core.EngineEvent, info EngineInfo, root string, showLogo bool) error {
internal/ui/tui.go → func RunContext(ctx context.Context, eventChan <-chan core.EngineEvent, info EngineInfo, root string, showLogo bool) error {
internal/utils/utils.go → func Blue(s string) string   { return pterm.FgBlue.Sprint(s) }
internal/utils/utils.go → func Bold(s string) string   { return pterm.Bold.Sprint(s) }
internal/utils/utils.go → func ColorsEnabled() bool { return pterm.PrintColor }
internal/utils/utils.go → func Cyan(s string) string   { return pterm.FgCyan.Sprint(s) }
internal/utils/utils.go → func Dim(s string) string {
internal/utils/utils.go → func FormatDuration(d time.Duration) string {
internal/utils/utils.go → func GetMemStats(watchCount int64) MemStats {
internal/utils/utils.go → func Green(s string) string  { return pterm.FgGreen.Sprint(s) }
internal/utils/utils.go → func PrintHeader(title string) {
internal/utils/utils.go → func PrintMemStats(s MemStats) {
internal/utils/utils.go → func PrintSection(heading string, items []SectionItem) {
internal/utils/utils.go → func Red(s string) string    { return pterm.FgRed.Sprint(s) }
internal/utils/utils.go → func SetColorsEnabled(v bool) {
internal/utils/utils.go → func Timestamp() string {
internal/utils/utils.go → func Yellow(s string) string { return pterm.FgYellow.Sprint(s) }
internal/validate/validate.go → func Validate(root string) Result {
internal/validate/validate.go → func ValidateWithOptions(root string, opts Options) Result {
internal/xdebug/detect.go → func Detect() bool {
internal/xdebug/detect.go → func DetectAt(root string) bool {
internal/xdebug/detect.go → func Disable() error {
internal/xdebug/detect.go → func DisableAt(root string) error {
pkg/adapters/command_lint.go → func NewCommandLintChecker(command, root string) *CommandLintChecker {
pkg/adapters/command_lint.go → func ResolveCommandBinary(name, root string) (string, bool) {
pkg/adapters/command_lint.go → func SplitCommand(command string) ([]string, error) {
pkg/adapters/drush_executor.go → func NewDrushExecutor(cfg DrushConfig) *DrushExecutor {
pkg/adapters/drush_executor.go → func NewSiteAwareDrushExecutor(cfg DrushConfig, siteName, uri string) *SiteAwareDrushExecutor {
pkg/adapters/dry_run_executor.go → func NewDryRunExecutor() *DryRunExecutor {
pkg/adapters/fsnotify_watcher.go → func DefaultSkipDirs() []string {
pkg/adapters/fsnotify_watcher.go → func NewFSNotifyWatcherWithOpts(routes, skipDirs []string, opts WatcherOptions) (*FSNotifyWatcher, error) {
pkg/adapters/hybrid_watcher.go → func NewHybridWatcher(fsnotify *FSNotifyWatcher, poll *PollingWatcher, dedupWindow time.Duration, opts WatcherOptions) *HybridWatcher {
pkg/adapters/lint_cache.go → func NewCachingLintChecker(inner core.LintChecker) *CachingLintChecker {
pkg/adapters/php_lint.go → func NewPhpLintChecker() *PhpLintChecker {
pkg/adapters/phpcs_lint.go → func NewPhpCsLintChecker(standard string) *PhpCsLintChecker {
pkg/adapters/phpcs_lint.go → func NewPhpCsLintCheckerAtRoot(standard, root string) *PhpCsLintChecker {
pkg/adapters/polling_watcher.go → func NewPollingWatcherWithOpts(routes, skipDirs []string, interval time.Duration, opts WatcherOptions) *PollingWatcher {
pkg/adapters/regex_filter.go → func NewDotfileFilter() *DotfileFilter {
pkg/adapters/regex_filter.go → func NewExcludeFilter(excludes []string) *ExcludeFilter {
pkg/adapters/regex_filter.go → func NewPatternFilter(patterns []string) *PatternFilter {
pkg/adapters/slog_logger.go → func NewDiscardLogger() *slog.Logger {
pkg/adapters/yaml_lint.go → func NewYamlLintChecker() *YamlLintChecker {
pkg/core/lint.go → func LintWithContext(ctx context.Context, checker LintChecker, filePath string) *LintResult {
```
