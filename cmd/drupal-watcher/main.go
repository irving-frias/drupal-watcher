package main

import (
	"context"
	"fmt"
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
	"github.com/irving-frias/drupal-watcher/internal/validate"
	"github.com/pterm/pterm"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		arg := args[0]
		if arg == "validate" {
			root := "."
			if len(args) > 1 {
				root = args[1]
			}
			runValidate(root)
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

	root := "."
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") && !isCommand(args[0]) {
		root = args[0]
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
		config.RemovePid(root)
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

	// Start TUI (blocks until quit).
	err = uimod.Run(ctx, i)
	cancel()
	if err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	}
}

func isCommand(s string) bool {
	return s == "start" || s == "watch" || s == "validate"
}

func runValidate(root string) {
	result := validate.Validate(root)
	for _, e := range result.Entries {
		if e.OK {
			pterm.Success.Printfln("  %s: %s", e.Field, e.Message)
		} else {
			pterm.Error.Printfln("  %s: %s", e.Field, e.Message)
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

The TUI opens automatically. Press Ctrl+C or Ctrl+D to quit.`)
}
