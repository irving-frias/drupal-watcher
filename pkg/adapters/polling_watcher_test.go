package adapters_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func TestPollingWatcherBackoffResetsAndDetectsRemove(t *testing.T) {
	root := t.TempDir()
	const interval = 100 * time.Millisecond
	watcher := adapters.NewPollingWatcherWithOpts([]string{root}, nil, interval, adapters.WatcherOptions{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, errs := watcher.Start(ctx)

	// Let polling reach its maximum idle backoff before making a change.
	time.Sleep(650 * time.Millisecond)
	path := filepath.Join(root, "example.php")
	if err := os.WriteFile(path, []byte("<?php\n"), 0644); err != nil {
		t.Fatal(err)
	}
	waitForFileEvent(t, events, errs, path, core.Create, 500*time.Millisecond)

	if err := os.WriteFile(path, []byte("<?php\n// changed\n"), 0644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	// A change must restore the base interval instead of keeping max backoff.
	waitForFileEvent(t, events, errs, path, core.Write, 250*time.Millisecond)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	waitForFileEvent(t, events, errs, path, core.Remove, 300*time.Millisecond)
}

func waitForFileEvent(t *testing.T, events <-chan core.FileEvent, errs <-chan error, path string, op core.Op, timeout time.Duration) {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case err, ok := <-errs:
			if ok && err != nil {
				t.Fatalf("watcher error: %v", err)
			}
		case event, ok := <-events:
			if !ok {
				t.Fatal("event channel closed")
			}
			if event.Path == path && event.Op == op {
				return
			}
			t.Logf("ignoring event: path=%q op=%d", event.Path, event.Op)
		case <-timer.C:
			t.Fatalf("timed out waiting for operation %d on %s", op, path)
		}
	}
}
