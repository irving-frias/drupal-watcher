package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app"
	modules "github.com/irving-frias/drupal-watcher/internal/app/modules"
	orcmod "github.com/irving-frias/drupal-watcher/internal/app/modules/orchestrator"
	uimod "github.com/irving-frias/drupal-watcher/internal/app/modules/ui"
	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/internal/drupal"
	"github.com/irving-frias/drupal-watcher/internal/health"
	"github.com/irving-frias/drupal-watcher/internal/utils"
	"github.com/irving-frias/drupal-watcher/internal/validate"
	"github.com/pterm/pterm"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the CLI with signal handling and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return runWithContext(ctx, args, stdout, stderr)
}

// runWithContext executes the CLI using ctx for cancellation and writes
// output to stdout/stderr. It returns the process exit code.
func runWithContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	headless := false
	jsonOut := false
	strict := false
	force := false
	dryRun := false
	noColor := os.Getenv("NO_COLOR") != ""
	if os.Getenv("TERM") == "dumb" {
		headless = true
	}

	var positional []string
	for _, a := range args {
		switch a {
		case "--no-tui", "--plain":
			headless = true
		case "--json":
			headless = true
			jsonOut = true
		case "--no-color":
			noColor = true
		case "--strict":
			strict = true
		case "--force":
			force = true
		case "--dry-run":
			dryRun = true
		default:
			positional = append(positional, a)
		}
	}
	if noColor {
		_ = os.Setenv("NO_COLOR", "1")
	}
	utils.SetColorsEnabled(!noColor)
	if jsonOut {
		// Keep stdout clean for NDJSON events and validate JSON output.
		pterm.SetDefaultOutput(io.Discard)
	}

	if len(positional) > 0 {
		arg := positional[0]
		if arg == "validate" {
			if force {
				return flagError(stderr, "--force is only supported with init")
			}
			if dryRun {
				return flagError(stderr, "--dry-run is only supported when watching")
			}
			root := "."
			if len(positional) > 1 {
				root = positional[1]
			}
			return runValidate(root, jsonOut, strict, stdout)
		}
		if arg == "init" {
			if strict {
				return flagError(stderr, "--strict is only supported with validate")
			}
			if dryRun {
				return flagError(stderr, "--dry-run is only supported when watching")
			}
			root := "."
			if len(positional) > 1 {
				root = positional[1]
			}
			return runInit(root, jsonOut, force, stdout, stderr)
		}
		if arg == "--version" || arg == "-V" || arg == "version" {
			_, _ = fmt.Fprintf(stdout, "drupal-watcher %s (go %s)\n", app.PkgVersion(), strings.TrimPrefix(runtime.Version(), "go"))
			return 0
		}
		if arg == "--help" || arg == "-h" || arg == "help" {
			printUsage(stdout)
			return 0
		}
	}
	if strict {
		return flagError(stderr, "--strict is only supported with validate")
	}
	if force {
		return flagError(stderr, "--force is only supported with init")
	}

	// Automatically fall back to headless output when stdout is not a terminal.
	if !isTerminal(stdout) {
		headless = true
	}

	root := "."
	if len(positional) > 0 && !strings.HasPrefix(positional[0], "-") && !isCommand(positional[0]) {
		root = positional[0]
	}

	i, err := app.Setup(
		modules.RegisterDryRun(dryRun),
		modules.RegisterConfig(root),
		modules.RegisterWatcher,
		modules.RegisterExecutor,
		orcmod.Register,
		uimod.Register,
	)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Init: %v\n", err)
		return 1
	}
	if dryRun {
		pterm.Warning.Printfln("Dry-run mode: drush cache clears and post-clear commands will not be executed.")
	}

	pidAcquired := false
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := app.Shutdown(i, shutdownCtx); err != nil {
			_, _ = fmt.Fprintf(stderr, "Shutdown: %v\n", err)
		}
		if pidAcquired {
			_ = config.RemovePid(root)
		}
	}()

	if err := config.WritePid(root); err != nil {
		if errors.Is(err, config.ErrAlreadyRunning) {
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintf(stderr, "PID: %v\n", err)
		return 0
	}
	pidAcquired = true

	go health.Run(ctx)

	// Start engine in background.
	go func() {
		if err := orcmod.Run(i, ctx); err != nil && err != context.Canceled {
			pterm.Error.Printfln("Engine: %v", err)
		}
		cancel()
	}()

	// Start TUI or headless output (blocks until quit).
	if headless {
		err = uimod.RunHeadlessTo(ctx, i, stdout, jsonOut)
	} else {
		err = uimod.Run(ctx, i)
	}
	cancel()
	if err != nil && err != context.Canceled {
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
	}
	return 0
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func isCommand(s string) bool {
	return s == "start" || s == "watch" || s == "validate" || s == "init"
}

func flagError(stderr io.Writer, message string) int {
	_, _ = fmt.Fprintf(stderr, "Error: %s\n", message)
	return 1
}

func runValidate(root string, jsonOut, strict bool, stdout io.Writer) int {
	result := validate.ValidateWithOptions(root, validate.Options{Strict: strict})
	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(result)
	} else {
		success := pterm.Success.WithWriter(stdout)
		failure := pterm.Error.WithWriter(stdout)
		warning := pterm.Warning.WithWriter(stdout)
		for _, e := range result.Entries {
			switch {
			case e.Warning && e.OK:
				warning.Printfln("  %s: %s", e.Field, e.Message)
			case e.OK:
				success.Printfln("  %s: %s", e.Field, e.Message)
			default:
				failure.Printfln("  %s: %s", e.Field, e.Message)
			}
		}
	}
	if !result.Pass {
		return 1
	}
	return 0
}

type initResult struct {
	Path          string `json:"path"`
	Created       bool   `json:"created"`
	Overwritten   bool   `json:"overwritten,omitempty"`
	DrupalRoot    string `json:"drupalRoot,omitempty"`
	DrupalVersion string `json:"drupalVersion,omitempty"`
	Runner        string `json:"runner,omitempty"`
}

func runInit(root string, jsonOut, force bool, stdout, stderr io.Writer) int {
	if root == "" {
		root = "."
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		_, _ = fmt.Fprintf(stderr, "Error: project root not found: %s\n", root)
		return 1
	}

	mgr := config.NewManager()
	configPath := filepath.Join(root, "configs", "config.yaml")
	legacyPath := filepath.Join(root, "watcher.config.json")
	overwritten := false
	if _, err := os.Stat(configPath); err == nil {
		if !force {
			_, _ = fmt.Fprintf(stderr, "Error: %s already exists (use --force to overwrite)\n", configPath)
			return 1
		}
		overwritten = true
	} else if _, err := os.Stat(legacyPath); err == nil && !force {
		_, _ = fmt.Fprintf(stderr, "Error: legacy %s already exists (use --force to write configs/config.yaml)\n", legacyPath)
		return 1
	}

	cfg := mgr.GetDefaultConfig(root)
	if err := mgr.SaveYAMLConfig(cfg, root); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error: failed to write %s: %v\n", configPath, err)
		return 1
	}

	profile := drupal.Detect(root)
	drupalRoot := ""
	if cfg.DrupalRoot != nil {
		drupalRoot = *cfg.DrupalRoot
	}
	result := initResult{
		Path:          filepath.ToSlash(configPath),
		Created:       true,
		Overwritten:   overwritten,
		DrupalRoot:    filepath.ToSlash(drupalRoot),
		DrupalVersion: profile.Version,
		Runner:        profile.Runner,
	}
	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(result)
		return 0
	}

	verb := "Created"
	if overwritten {
		verb = "Overwrote"
	}
	_, _ = fmt.Fprintf(stdout, "%s %s\n", verb, configPath)
	var details []string
	if drupalRoot != "" {
		details = append(details, "drupalRoot: "+drupalRoot)
	}
	if profile.Version != "" {
		details = append(details, "Drupal "+profile.Version)
	}
	if profile.Runner != "" {
		details = append(details, "runner: "+profile.Runner)
	}
	if len(details) > 0 {
		_, _ = fmt.Fprintf(stdout, "Detected: %s\n", strings.Join(details, ", "))
	}
	_, _ = fmt.Fprintln(stdout, "Next: drupal-watcher validate && drupal-watcher start")
	return 0
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, `Drupal Watcher — file watcher with auto drush cache clears

Usage:
  drupal-watcher [root]          Start watching (default: .)
  drupal-watcher validate [root] Validate configuration and environment
  drupal-watcher init [root]     Create configs/config.yaml with detected defaults
  drupal-watcher version         Print version
  drupal-watcher help            Show this help

Flags:
  --no-tui, --plain   Disable the TUI and stream plain-text events
  --json              Stream events as NDJSON (implies --no-tui) or print validate/init output as JSON
  --dry-run           Simulate cache clears without executing drush or post-clear commands
  --strict            Treat validate warnings as errors (validate only)
  --force             Overwrite existing configs/config.yaml (init only)
  --no-color          Disable colors (also honors NO_COLOR)
  -h, --help          Show this help
  -V, --version       Print version

The TUI opens automatically on interactive terminals. Press Ctrl+C or Ctrl+D to quit.`)
}
