package drush

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gen2brain/beeep"
	"github.com/irving-frias/drupal-watcher/internal/drupal"
)

var (
	cachedCmds = make(map[string]string)
	cmdMu      sync.RWMutex
)

type DrushResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
	Duration time.Duration
}

type DrushConfig interface {
	GetDrushCmd() *string
	GetDrushCommand() string
	GetDrushArgs() []string
	GetDrupalRoot() *string
	GetNotify() bool
}

var NotifyFunc = NotifyOS

func init() {
	beeep.AppName = "Drupal Watcher"
}

func GetCmd(cfg DrushConfig) string {
	return getCmd(cfg, "")
}

// GetCmdForDir resolves drush using an explicit working directory. Prefer this
// over GetCmd when the project root may differ from the process working dir.
func GetCmdForDir(cfg DrushConfig, dir string) string {
	return getCmd(cfg, dir)
}

func getCmd(cfg DrushConfig, dir string) string {
	if cfg != nil {
		if d := cfg.GetDrushCmd(); d != nil && *d != "" {
			return *d
		}
	}

	cacheKey := commandCacheKey(cfg, dir)
	cmdMu.RLock()
	cached := cachedCmds[cacheKey]
	cmdMu.RUnlock()
	if cached != "" {
		return cached
	}

	cmdMu.Lock()
	defer cmdMu.Unlock()
	if cached := cachedCmds[cacheKey]; cached != "" {
		return cached
	}

	// 1. DDEV/Lando projects run drush inside the project container.
	resolved := ""
	detectDir := dir
	if detectDir == "" && cfg != nil && cfg.GetDrupalRoot() != nil {
		detectDir = *cfg.GetDrupalRoot()
	}
	if detectDir == "" {
		detectDir = "."
	}
	if runner := drupal.DetectRunner(detectDir); runner != "" {
		resolved = drupal.DefaultDrushBase(runner)
	}

	// 2. Project-local vendor/bin/drush takes precedence over a global binary.
	if resolved == "" {
		for _, root := range commandRoots(cfg, dir) {
			for _, candidate := range []string{
				filepath.Join(root, "vendor", "bin", "drush"),
				filepath.Join(root, "..", "vendor", "bin", "drush"),
			} {
				if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
					resolved = candidate
					break
				}
			}
			if resolved != "" {
				break
			}
		}
	}

	// 3. Fall back to PATH, then to the plain "drush" name.
	if resolved == "" {
		if path, err := exec.LookPath("drush"); err == nil {
			resolved = path
		} else {
			resolved = "drush"
		}
	}
	cachedCmds[cacheKey] = resolved
	return resolved
}

func commandCacheKey(cfg DrushConfig, dir string) string {
	root := dir
	if root == "" && cfg != nil && cfg.GetDrupalRoot() != nil {
		root = *cfg.GetDrupalRoot()
	}
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}

func commandRoots(cfg DrushConfig, dir string) []string {
	var roots []string
	if dir != "" {
		roots = append(roots, dir)
	}
	if cfg != nil && cfg.GetDrupalRoot() != nil && *cfg.GetDrupalRoot() != "" {
		roots = append(roots, *cfg.GetDrupalRoot())
	}
	return roots
}

func ResetCmdCache() {
	cmdMu.Lock()
	defer cmdMu.Unlock()
	cachedCmds = make(map[string]string)
}

func HealthCheck(cfg DrushConfig) bool {
	cmd := GetCmd(cfg)
	statusArgs := []string{cmd, "--version"}

	_, err := exec.Command(statusArgs[0], statusArgs[1:]...).CombinedOutput()
	return err == nil
}

func Run(drushBase string, args []string) DrushResult {
	return RunContext(context.Background(), drushBase, args, "")
}

func RunContext(ctx context.Context, drushBase string, args []string, dir string) DrushResult {
	allArgs := strings.Fields(drushBase)
	if len(allArgs) == 0 {
		return DrushResult{ExitCode: 1, Stderr: "no drush command"}
	}
	allArgs = append(allArgs, args...)
	start := time.Now()

	cmd := exec.CommandContext(ctx, allArgs[0], allArgs[1:]...)
	if dir != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	duration := time.Since(start)
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		exitCode = -1
		if stderr.Len() > 0 {
			stderr.WriteByte('\n')
		}
		stderr.WriteString(ctxErr.Error())
	}

	return DrushResult{
		ExitCode: exitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		Duration: duration,
	}
}

// RunCacheClears executes multiple cache clear commands in a single drush invocation.
// It batches compatible "cc <type>" commands into one call (e.g. "cc render,plugin,css-js").
// If any command is "cr", it runs "cr" once (covers everything).
func RunCacheClears(cfg DrushConfig, commands []string) DrushResult {
	return RunCacheClearsContext(context.Background(), cfg, commands, "")
}

func RunCacheClearsContext(ctx context.Context, cfg DrushConfig, commands []string, dir string) DrushResult {
	if len(commands) == 0 {
		return DrushResult{ExitCode: 0}
	}

	drushBase := getCmd(cfg, dir)
	var hasCR bool
	var ccTypes []string
	for _, cmd := range commands {
		switch {
		case cmd == "cr" || cmd == "cache:rebuild":
			hasCR = true
		case strings.HasPrefix(cmd, "cc ") || strings.HasPrefix(cmd, "cache:clear "):
			parts := strings.Fields(cmd)
			if len(parts) >= 2 {
				for _, t := range parts[1:] {
					if t != "" {
						ccTypes = append(ccTypes, t)
					}
				}
			}
		default:
			// Unknown command, fall back to cr to be safe
			hasCR = true
		}
	}

	var result DrushResult
	drushArgs := cfg.GetDrushArgs()
	if hasCR {
		result = RunContext(ctx, drushBase, append(append([]string(nil), drushArgs...), "cr"), dir)
	} else if len(ccTypes) > 0 {
		ccArgs := append(append([]string(nil), drushArgs...), "cc", strings.Join(ccTypes, ","))
		result = RunContext(ctx, drushBase, ccArgs, dir)
		// Cache bin names change across Drupal/Drush versions. If a granular
		// clear fails, retry once with a full cache rebuild.
		if result.ExitCode != 0 {
			crArgs := append(append([]string(nil), drushArgs...), "cr")
			if fallback := RunContext(ctx, drushBase, crArgs, dir); fallback.ExitCode == 0 {
				result = fallback
			}
		}
	} else {
		return DrushResult{ExitCode: 0}
	}

	if result.ExitCode == 0 {
		if pc, ok := cfg.(postClearConfig); ok {
			if postErr := runPostClearCommands(ctx, pc.GetPostClearCommands(), dir); postErr != "" {
				result.ExitCode = 1
				msg := strings.TrimSpace(result.Stderr)
				if msg != "" {
					msg += "\n"
				}
				result.Stderr = msg + postErr
			}
		}
	}

	if cfg != nil && cfg.GetNotify() && result.ExitCode == 0 {
		cmdStr := "cr"
		if !hasCR {
			cmdStr = "cc " + strings.Join(ccTypes, ",")
		}
		NotifyFunc("Drupal Watcher", "drush "+cmdStr)
	}

	return result
}

type postClearConfig interface {
	GetPostClearCommands() []string
}

// runPostClearCommands executes user-configured shell commands after a
// successful cache clear. It returns a combined error message, if any.
func runPostClearCommands(ctx context.Context, commands []string, dir string) string {
	var failures []string
	for _, raw := range commands {
		cmdStr := strings.TrimSpace(raw)
		if cmdStr == "" {
			continue
		}
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(ctx, "cmd", "/C", cmdStr)
		} else {
			cmd = exec.CommandContext(ctx, "sh", "-c", cmdStr)
		}
		if dir != "" {
			cmd.Dir = dir
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			failures = append(failures, fmt.Sprintf("postClearCommand %q failed: %s", cmdStr, msg))
		}
	}
	return strings.Join(failures, "\n")
}

func NotifyOS(title, message string) {
	_ = beeep.Notify(title, message, "")
}
