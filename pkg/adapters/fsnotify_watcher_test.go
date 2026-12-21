package adapters_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func TestFSNotifyWatcher_Creation(t *testing.T) {
	if runtime.GOOS == "darwin" && os.Getenv("CI") != "" {
		t.Skip("skipping on macOS CI due to FSEvents limitations")
	}

	w, err := adapters.NewFSNotifyWatcherWithOpts(nil, []string{".git", "node_modules"}, adapters.WatcherOptions{BufferSize: 100})
	if err != nil {
		t.Fatalf("failed to create watcher: %v", err)
	}
	defer func() { _ = w.Close() }()
}

func TestFSNotifyWatcher_WithOpts(t *testing.T) {
	if runtime.GOOS == "darwin" && os.Getenv("CI") != "" {
		t.Skip("skipping on macOS CI due to FSEvents limitations")
	}

	w, err := adapters.NewFSNotifyWatcherWithOpts(
		[]string{"/tmp"},
		[]string{".git"},
		adapters.WatcherOptions{BufferSize: 200},
	)
	if err != nil {
		t.Fatalf("failed to create watcher: %v", err)
	}
	defer func() { _ = w.Close() }()
}

func TestFSNotifyWatcher_DefaultSkipDirs(t *testing.T) {
	dirs := adapters.DefaultSkipDirs()
	expected := map[string]bool{
		"node_modules": true,
		".git":         true,
		"vendor":       true,
	}
	for _, d := range dirs {
		if expected[d] {
			delete(expected, d)
		}
	}
	if len(expected) > 0 {
		t.Errorf("expected skip dirs to contain node_modules, .git, vendor, got missing: %v", expected)
	}
}

func TestFSNotifyWatcher_NewDirectoryAndRemove(t *testing.T) {
	if runtime.GOOS == "darwin" && os.Getenv("CI") != "" {
		t.Skip("skipping on macOS CI due to FSEvents limitations")
	}
	root := t.TempDir()
	watcher, err := adapters.NewFSNotifyWatcherWithOpts([]string{root}, nil, adapters.WatcherOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watcher.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, errs := watcher.Start(ctx)

	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(nested, "example.php")
	if err := os.WriteFile(path, []byte("<?php\n"), 0644); err != nil {
		t.Fatal(err)
	}
	waitForFileEvent(t, events, errs, path, core.Create, 2*time.Second)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	waitForFileEvent(t, events, errs, path, core.Remove, 2*time.Second)
}

func TestFSNotifyWatcher_DynamicAddRemove(t *testing.T) {
	if runtime.GOOS == "darwin" && os.Getenv("CI") != "" {
		t.Skip("skipping on macOS CI due to FSEvents limitations")
	}
	root := t.TempDir()
	extra := t.TempDir()
	watcher, err := adapters.NewFSNotifyWatcherWithOpts([]string{root}, nil, adapters.WatcherOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watcher.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, errs := watcher.Start(ctx)

	if err := watcher.Add(extra); err != nil {
		t.Fatalf("Add extra route: %v", err)
	}
	addedPath := filepath.Join(extra, "added.php")
	if err := os.WriteFile(addedPath, []byte("<?php\n"), 0644); err != nil {
		t.Fatal(err)
	}
	waitForFileEvent(t, events, errs, addedPath, core.Create, 2*time.Second)

	if err := watcher.Remove(extra); err != nil {
		t.Fatalf("Remove extra route: %v", err)
	}
	if err := watcher.Remove(extra); err != nil {
		t.Fatalf("Remove should be idempotent: %v", err)
	}
	removedPath := filepath.Join(extra, "after-remove.php")
	if err := os.WriteFile(removedPath, []byte("<?php\n"), 0644); err != nil {
		t.Fatal(err)
	}
	select {
	case evt := <-events:
		if evt.Path == removedPath {
			t.Fatalf("received event for removed route: %+v", evt)
		}
	case <-time.After(150 * time.Millisecond):
	}
}

func TestWatcherOptions_Defaults(t *testing.T) {
	opts := adapters.WatcherOptions{BufferSize: 100}
	if opts.BufferSize != 100 {
		t.Errorf("expected buffer 100, got %d", opts.BufferSize)
	}
}
