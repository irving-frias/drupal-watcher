package adapters

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func TestDedupIncludesOperation(t *testing.T) {
	d := newDedup(time.Minute)
	defer d.stop()
	write := core.FileEvent{Path: "module.php", Op: core.Write}
	remove := core.FileEvent{Path: "module.php", Op: core.Remove}

	if d.checkAndRecord(write) {
		t.Fatal("first event was reported as duplicate")
	}
	if !d.checkAndRecord(write) {
		t.Fatal("equivalent event was not deduplicated")
	}
	if d.checkAndRecord(remove) {
		t.Fatal("remove must not be hidden by an earlier write")
	}
}

func TestDedupCheckAndRecordIsAtomic(t *testing.T) {
	d := newDedup(time.Minute)
	defer d.stop()
	event := core.FileEvent{Path: "module.php", Op: core.Write}
	start := make(chan struct{})
	var accepted atomic.Int32
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if !d.checkAndRecord(event) {
				accepted.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := accepted.Load(); got != 1 {
		t.Errorf("expected exactly one accepted event, got %d", got)
	}
}

func TestDedupExpiresAndStopsIdempotently(t *testing.T) {
	d := newDedup(10 * time.Millisecond)
	event := core.FileEvent{Path: "module.php", Op: core.Write}
	if d.checkAndRecord(event) {
		t.Fatal("first event was reported as duplicate")
	}
	time.Sleep(20 * time.Millisecond)
	if d.checkAndRecord(event) {
		t.Fatal("event outside the dedup window was reported as duplicate")
	}
	d.stop()
	d.stop()
}

func TestHybridWatcherAddRemoveUpdatesBothWatchers(t *testing.T) {
	root := t.TempDir()
	extra := t.TempDir()
	fsWatcher, err := NewFSNotifyWatcherWithOpts([]string{root}, nil, WatcherOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pollWatcher := NewPollingWatcherWithOpts([]string{root}, nil, time.Second, WatcherOptions{})
	watcher := NewHybridWatcher(fsWatcher, pollWatcher, time.Second, WatcherOptions{})
	defer func() { _ = watcher.Close() }()

	if err := watcher.Add(extra); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if _, ok := fsWatcher.watched[extra]; !ok {
		t.Fatalf("expected fsnotify watch for %s", extra)
	}
	if len(pollWatcher.routes) != 2 {
		t.Fatalf("expected polling routes to include added path, got %v", pollWatcher.routes)
	}

	if err := watcher.Remove(extra); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, ok := fsWatcher.watched[extra]; ok {
		t.Fatalf("expected fsnotify watch for %s to be removed", extra)
	}
	if len(pollWatcher.routes) != 1 {
		t.Fatalf("expected polling routes to drop removed path, got %v", pollWatcher.routes)
	}
}

func TestHybridWatcherAddJoinsErrorsAndUpdatesOtherWatcher(t *testing.T) {
	root := t.TempDir()
	extra := t.TempDir()
	fsWatcher, err := NewFSNotifyWatcherWithOpts([]string{root}, nil, WatcherOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pollWatcher := NewPollingWatcherWithOpts([]string{root}, nil, time.Second, WatcherOptions{})
	watcher := NewHybridWatcher(fsWatcher, pollWatcher, time.Second, WatcherOptions{})
	defer func() { _ = watcher.Close() }()
	if err := fsWatcher.Close(); err != nil {
		t.Fatal(err)
	}

	if err := watcher.Add(extra); err == nil {
		t.Fatal("expected error from closed fsnotify watcher")
	}
	if len(pollWatcher.routes) != 2 {
		t.Fatalf("expected polling watcher to still add route, got %v", pollWatcher.routes)
	}
}

func TestHybridWatcherChannelsCloseOnCancellation(t *testing.T) {
	root := t.TempDir()
	fsWatcher, err := NewFSNotifyWatcherWithOpts([]string{root}, nil, WatcherOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pollWatcher := NewPollingWatcherWithOpts([]string{root}, nil, 10*time.Millisecond, WatcherOptions{})
	watcher := NewHybridWatcher(fsWatcher, pollWatcher, time.Second, WatcherOptions{})
	ctx, cancel := context.WithCancel(context.Background())
	events, errs := watcher.Start(ctx)
	cancel()

	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("expected closed event channel")
		}
	case <-time.After(time.Second):
		t.Fatal("event channel did not close")
	}
	select {
	case _, ok := <-errs:
		if ok {
			t.Fatal("expected closed error channel")
		}
	case <-time.After(time.Second):
		t.Fatal("error channel did not close")
	}
	if err := watcher.Close(); err != nil {
		t.Fatal(err)
	}
}
