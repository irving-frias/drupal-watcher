package adapters_test

import (
	"context"
	"testing"

	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func TestDryRunExecutorDoesNotRunCommands(t *testing.T) {
	var _ core.CommandExecutor = adapters.NewDryRunExecutor()

	exec := adapters.NewDryRunExecutor()
	result := exec.Execute(context.Background(), []string{"cc plugin", "cr"}, t.TempDir())

	if !result.DryRun {
		t.Fatal("expected DryRun=true")
	}
	if result.ExitCode != 0 {
		t.Errorf("expected exit 0, got %d", result.ExitCode)
	}
	if result.Command != "cc plugin + cr" {
		t.Errorf("unexpected command %q", result.Command)
	}
	if result.Duration != 0 || result.Stdout != "" || result.Stderr != "" {
		t.Errorf("expected empty result, got %+v", result)
	}
}
