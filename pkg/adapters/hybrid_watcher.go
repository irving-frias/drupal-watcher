package adapters

import (
	"context"
	"sync"
	"time"

	"github.com/irving-frias/drupal-watcher/pkg/core"
)

type HybridWatcher struct {
	fsnotify *FSNotifyWatcher
	poll     *PollingWatcher
	dedupWin time.Duration
	dedup    *dedup
	bufSize  int
}

func NewHybridWatcher(fsnotify *FSNotifyWatcher, poll *PollingWatcher, dedupWindow time.Duration, opts WatcherOptions) *HybridWatcher {
	if dedupWindow <= 0 {
		dedupWindow = time.Second
	}
	bufSize := opts.BufferSize
	if bufSize <= 0 {
		bufSize = 500
	}
	return &HybridWatcher{
		fsnotify: fsnotify,
		poll:     poll,
		dedupWin: dedupWindow,
		dedup:    newDedup(dedupWindow),
		bufSize:  bufSize,
	}
}

func (w *HybridWatcher) Start(ctx context.Context) (<-chan core.FileEvent, <-chan error) {
	outEvents := make(chan core.FileEvent, w.bufSize)
	outErrs := make(chan error, 2)

	fsEvents, fsErrs := w.fsnotify.Start(ctx)
	pollEvents, pollErrs := w.poll.Start(ctx)

	var eventWG sync.WaitGroup
	eventWG.Add(2)

	dedup := w.dedup

	go func() {
		defer eventWG.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case evt, ok := <-fsEvents:
				if !ok {
					return
				}
				if dedup.checkAndRecord(evt) {
					continue
				}
				select {
				case outEvents <- evt:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	go func() {
		defer eventWG.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case evt, ok := <-pollEvents:
				if !ok {
					return
				}
				if dedup.checkAndRecord(evt) {
					continue
				}
				select {
				case outEvents <- evt:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	go func() {
		eventWG.Wait()
		close(outEvents)
	}()

	var errorWG sync.WaitGroup
	errorWG.Add(1)
	go func() {
		defer errorWG.Done()
		for {
			if fsErrs == nil && pollErrs == nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case err, ok := <-fsErrs:
				if !ok {
					fsErrs = nil
					continue
				}
				select {
				case outErrs <- err:
				case <-ctx.Done():
					return
				}
			case err, ok := <-pollErrs:
				if !ok {
					pollErrs = nil
					continue
				}
				select {
				case outErrs <- err:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	go func() {
		errorWG.Wait()
		close(outErrs)
	}()

	return outEvents, outErrs
}

func (w *HybridWatcher) Add(path string) error {
	if err := w.fsnotify.Add(path); err != nil {
		return err
	}
	return w.poll.Add(path)
}

func (w *HybridWatcher) Remove(path string) error {
	if err := w.fsnotify.Remove(path); err != nil {
		return err
	}
	return w.poll.Remove(path)
}

func (w *HybridWatcher) Close() error {
	w.dedup.stop()
	if err := w.fsnotify.Close(); err != nil {
		return err
	}
	return w.poll.Close()
}

type dedupKey struct {
	path string
	op   core.Op
}

type dedup struct {
	mu       sync.Mutex
	window   time.Duration
	seen     map[dedupKey]time.Time
	stopCh   chan struct{}
	stopOnce sync.Once
}

func newDedup(window time.Duration) *dedup {
	d := &dedup{
		window: window,
		seen:   make(map[dedupKey]time.Time),
		stopCh: make(chan struct{}),
	}
	go d.cleanupLoop()
	return d
}

func (d *dedup) cleanupLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			d.mu.Lock()
			cutoff := time.Now().Add(-d.window)
			for path, t := range d.seen {
				if t.Before(cutoff) {
					delete(d.seen, path)
				}
			}
			d.mu.Unlock()
		case <-d.stopCh:
			return
		}
	}
}

func (d *dedup) stop() {
	d.stopOnce.Do(func() { close(d.stopCh) })
}

// checkAndRecord atomically deduplicates equivalent watcher events. The
// operation is part of the key so a remove is not hidden by an earlier write.
func (d *dedup) checkAndRecord(event core.FileEvent) bool {
	key := dedupKey{path: event.Path, op: event.Op}

	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if previous, ok := d.seen[key]; ok && now.Sub(previous) <= d.window {
		return true
	}
	d.seen[key] = now
	return false
}
