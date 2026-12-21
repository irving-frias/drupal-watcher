package adapters

import (
	"context"
	"strings"

	"github.com/irving-frias/drupal-watcher/pkg/core"
)

// DryRunExecutor simulates cache clear commands for --dry-run. It never runs
// drush or configured post-clear shell commands.
type DryRunExecutor struct{}

// NewDryRunExecutor returns a command executor that records commands without
// executing them.
func NewDryRunExecutor() *DryRunExecutor {
	return &DryRunExecutor{}
}

// Execute returns a successful dry-run result without side effects.
func (e *DryRunExecutor) Execute(_ context.Context, commands []string, _ string) core.ExecutionResult {
	return core.ExecutionResult{
		ExitCode: 0,
		Command:  strings.Join(commands, " + "),
		DryRun:   true,
	}
}
