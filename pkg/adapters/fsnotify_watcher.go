package adapters

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

type WatcherOptions struct {
	BufferSize   int
	PollInterval time.Duration
	SkipDirs     []string
}

type FSNotifyWatcher struct {
	watcher  *fsnotify.Watcher
	routes   []string
	skipDirs []string
	bufSize  int
	mu       sync.Mutex
	watched  map[string]struct{}
}

func NewFSNotifyWatcherWithOpts(routes, skipDirs []string, opts WatcherOptions) (*FSNotifyWatcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	bufSize := opts.BufferSize
	if bufSize <= 0 {
		bufSize = 100
	}
	fw := &FSNotifyWatcher{
		watcher:  w,
		routes:   routes,
		skipDirs: skipDirs,
		bufSize:  bufSize,
		watched:  make(map[string]struct{}),
	}
	return fw, nil
}

func (f *FSNotifyWatcher) Start(ctx context.Context) (<-chan core.FileEvent, <-chan error) {
	eventCh := make(chan core.FileEvent, f.bufSize)
	errCh := make(chan error, 1)

	watchDirs := gatherDirs(f.routes, f.skipDirs)
	var setupErr error
	for _, dir := range watchDirs {
		if err := f.addDir(dir); err != nil {
			setupErr = errors.Join(setupErr, err)
		}
	}
	if setupErr != nil {
		errCh <- setupErr
	}

	go func() {
		defer close(eventCh)
		defer close(errCh)
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-f.watcher.Events:
				if !ok {
					return
				}
				if event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename|fsnotify.Chmod) == 0 {
					continue
				}

				var discovered []core.FileEvent
				if event.Op&fsnotify.Create != 0 {
					if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
						base := filepath.Base(event.Name)
						if !isSkippedDir(base, f.skipDirs) {
							var err error
							discovered, err = f.addRecursive(event.Name)
							if err != nil {
								select {
								case errCh <- err:
								case <-ctx.Done():
									return
								}
							}
						}
					}
				}

				fe := core.FileEvent{
					Path: event.Name,
					Op:   fsnotifyOpToCore(event.Op),
					IsDir: func() bool {
						info, err := os.Stat(event.Name)
						return err == nil && info.IsDir()
					}(),
				}
				select {
				case eventCh <- fe:
				case <-ctx.Done():
					return
				}
				for _, created := range discovered {
					select {
					case eventCh <- created:
					case <-ctx.Done():
						return
					}
				}
			case err, ok := <-f.watcher.Errors:
				if !ok {
					return
				}
				select {
				case errCh <- err:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return eventCh, errCh
}

func (f *FSNotifyWatcher) Add(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	_, err = f.addRecursive(abs)
	return err
}

func (f *FSNotifyWatcher) addDir(dir string) error {
	dir = filepath.Clean(dir)
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.watched[dir]; ok {
		return nil
	}
	if err := f.watcher.Add(dir); err != nil {
		return err
	}
	f.watched[dir] = struct{}{}
	return nil
}

func (f *FSNotifyWatcher) addRecursive(path string) ([]core.FileEvent, error) {
	var discovered []core.FileEvent
	err := filepath.WalkDir(path, func(walkPath string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			discovered = append(discovered, core.FileEvent{Path: walkPath, Op: core.Create})
			return nil
		}
		if isSkippedDir(d.Name(), f.skipDirs) {
			return filepath.SkipDir
		}
		return f.addDir(walkPath)
	})
	return discovered, err
}

func (f *FSNotifyWatcher) Remove(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	abs = filepath.Clean(abs)
	prefix := abs + string(filepath.Separator)

	f.mu.Lock()
	defer f.mu.Unlock()
	var removeErr error
	for dir := range f.watched {
		if dir != abs && !strings.HasPrefix(dir, prefix) {
			continue
		}
		if err := f.watcher.Remove(dir); err != nil && !errors.Is(err, fsnotify.ErrNonExistentWatch) {
			removeErr = errors.Join(removeErr, err)
		}
		delete(f.watched, dir)
	}
	return removeErr
}

func (f *FSNotifyWatcher) Close() error {
	return f.watcher.Close()
}

func fsnotifyOpToCore(op fsnotify.Op) core.Op {
	switch {
	case op&fsnotify.Create != 0:
		return core.Create
	case op&fsnotify.Write != 0:
		return core.Write
	case op&fsnotify.Remove != 0:
		return core.Remove
	case op&fsnotify.Rename != 0:
		return core.Rename
	case op&fsnotify.Chmod != 0:
		return core.Chmod
	default:
		return core.Write
	}
}

func isSkippedDir(name string, skipDirs []string) bool {
	for _, s := range skipDirs {
		if name == s {
			return true
		}
	}
	return false
}

var dirsSkippedByDefault = []string{
	"node_modules", ".git", ".svn", ".hg",
	"contrib", "vendor", "bower_components",
	"files", "images", "fonts",
}

func gatherDirs(routes []string, skipDirs []string) []string {
	dirSet := make(map[string]bool, len(routes))

	for _, route := range routes {
		abs, err := filepath.Abs(route)
		if err != nil {
			continue
		}
		_ = filepath.WalkDir(abs, func(path string, d os.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if isSkippedDir(d.Name(), skipDirs) {
				return filepath.SkipDir
			}
			dirSet[path] = true
			return nil
		})
	}

	dirs := make([]string, 0, len(dirSet))
	for d := range dirSet {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return dirs
}

func DefaultSkipDirs() []string {
	return append([]string{}, dirsSkippedByDefault...)
}
