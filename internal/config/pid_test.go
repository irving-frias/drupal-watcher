package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/irving-frias/drupal-watcher/internal/config"
)

func writeRawPid(t *testing.T, root, contents string) string {
	t.Helper()
	path := config.GetPidFile(root)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWritePidRejectsLiveInstance(t *testing.T) {
	root := t.TempDir()
	// Use the running test process PID as a definitely live owner.
	path := writeRawPid(t, root, strconv.Itoa(os.Getpid()))

	err := config.WritePid(root)
	if !errors.Is(err, config.ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning, got %v", err)
	}

	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got := string(data); got != strconv.Itoa(os.Getpid()) {
		t.Fatalf("existing PID file was overwritten: got %q", got)
	}
}

func TestWritePidRemovesStaleAndMalformedFiles(t *testing.T) {
	cases := map[string]string{
		"stale":     "2147483647",
		"malformed": "not-a-pid",
		"empty":     "",
	}
	for name, contents := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := writeRawPid(t, root, contents)

			if err := config.WritePid(root); err != nil {
				t.Fatalf("WritePid() = %v, want nil", err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := string(data), strconv.Itoa(os.Getpid()); got != want {
				t.Fatalf("PID file = %q, want %q", got, want)
			}
		})
	}
}

func TestRemovePidPreservesOtherProcessPid(t *testing.T) {
	root := t.TempDir()
	path := writeRawPid(t, root, "2147483647")

	if err := config.RemovePid(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected other process PID file to be preserved, stat err=%v", err)
	}
}

func TestRemovePidRemovesOwnPid(t *testing.T) {
	root := t.TempDir()
	if err := config.WritePid(root); err != nil {
		t.Fatal(err)
	}
	path := config.GetPidFile(root)
	if err := config.RemovePid(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected own PID file removed, stat err=%v", err)
	}
}
