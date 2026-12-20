package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app"
	modules "github.com/irving-frias/drupal-watcher/internal/app/modules"
	orcmod "github.com/irving-frias/drupal-watcher/internal/app/modules/orchestrator"
	uimod "github.com/irving-frias/drupal-watcher/internal/app/modules/ui"
	"github.com/irving-frias/drupal-watcher/internal/config"
	"github.com/irving-frias/drupal-watcher/internal/health"
	"github.com/irving-frias/drupal-watcher/internal/utils"
	"github.com/irving-frias/drupal-watcher/internal/validate"
	"github.com/pterm/pterm"
)

func main() {
	args := os.Args[1:]

	headless := false
	jsonOut := false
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
			root := "."
			if len(positional) > 1 {
				root = positional[1]
			}
			runValidate(root, jsonOut)
			return
		}
		if arg == "--version" || arg == "-V" || arg == "version" {
			fmt.Printf("drupal-watcher %s (go %s)\n", app.PkgVersion(), strings.TrimPrefix(runtime.Version(), "go"))
			return
		}
		if arg == "--help" || arg == "-h" || arg == "help" {
			printUsage()
			return
		}
	}

	// Automatically fall back to headless output when stdout is not a terminal.
	if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
		headless = true
	}

	root := "."
	if len(positional) > 0 && !strings.HasPrefix(positional[0], "-") && !isCommand(positional[0]) {
		root = positional[0]
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	i, err := app.Setup(
		modules.RegisterConfig(root),
		modules.RegisterWatcher,
		modules.RegisterExecutor,
		orcmod.Register,
		uimod.Register,
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Init: %v\n", err)
		os.Exit(1)
	}

	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := app.Shutdown(i, shutdownCtx); err != nil {
			fmt.Fprintf(os.Stderr, "Shutdown: %v\n", err)
		}
		_ = config.RemovePid(root)
	}()

	if err := config.WritePid(root); err != nil {
		fmt.Fprintf(os.Stderr, "PID: %v\n", err)
		return
	}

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
		err = uimod.RunHeadless(ctx, i, jsonOut)
	} else {
		err = uimod.Run(ctx, i)
	}
	cancel()
	if err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	}
}

func isCommand(s string) bool {
	return s == "start" || s == "watch" || s == "validate"
}

func runValidate(root string, jsonOut bool) {
	result := validate.Validate(root)
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(result)
	} else {
		for _, e := range result.Entries {
			if e.OK {
				pterm.Success.Printfln("  %s: %s", e.Field, e.Message)
			} else {
				pterm.Error.Printfln("  %s: %s", e.Field, e.Message)
			}
		}
	}
	if !result.Pass {
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`Drupal Watcher — file watcher with auto drush cache clears

Usage:
  drupal-watcher [root]          Start watching (default: .)
  drupal-watcher validate [root] Validate configuration and environment
  drupal-watcher version         Print version
  drupal-watcher help            Show this help

Flags:
  --no-tui, --plain   Disable the TUI and stream plain-text events
  --json              Stream events as NDJSON (implies --no-tui) or print validate output as JSON
  --no-color          Disable colors (also honors NO_COLOR)
  -h, --help          Show this help
  -V, --version       Print version

The TUI opens automatically on interactive terminals. Press Ctrl+C or Ctrl+D to quit.`)
}
