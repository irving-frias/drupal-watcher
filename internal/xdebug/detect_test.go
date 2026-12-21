package xdebug

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct {
	paths map[string]bool
	out   map[string]string
	errs  map[string]error
	calls []string
}

func (f *fakeRunner) lookPath(file string) (string, error) {
	if f.paths[file] {
		return "/fake/" + file, nil
	}
	return "", exec.ErrNotFound
}

func (f *fakeRunner) run(_ context.Context, name string, args ...string) ([]byte, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, key)
	if err := f.errs[key]; err != nil {
		return []byte(f.out[key]), err
	}
	return []byte(f.out[key]), nil
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{
		paths: map[string]bool{"php": true},
		out:   map[string]string{},
		errs:  map[string]error{},
	}
}

func TestDetectUsesHostPHPByDefault(t *testing.T) {
	r := newFakeRunner()
	r.out["php -m"] = "Core\nXdebug\n"

	if !detectWith(r, t.TempDir()) {
		t.Fatal("expected Xdebug detection from host php -m")
	}
	if len(r.calls) != 1 || r.calls[0] != "php -m" {
		t.Fatalf("unexpected calls: %v", r.calls)
	}
}

func TestDetectReturnsFalseWithoutXdebugOrErrors(t *testing.T) {
	r := newFakeRunner()
	r.out["php -m"] = "Core\nPDO\n"
	if detectWith(r, t.TempDir()) {
		t.Fatal("expected no Xdebug detection")
	}

	r.errs["php -m"] = errors.New("boom")
	if detectWith(r, t.TempDir()) {
		t.Fatal("expected detection failure to return false")
	}
}

func TestDetectUsesDDEVRunner(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ddev"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ddev", "config.yaml"), []byte("name: test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	r := newFakeRunner()
	r.paths["ddev"] = true
	r.out["ddev exec php -m"] = "core\nxdebug\n"

	if !detectWith(r, root) {
		t.Fatal("expected DDEV Xdebug detection")
	}
	if len(r.calls) != 1 || r.calls[0] != "ddev exec php -m" {
		t.Fatalf("unexpected calls: %v", r.calls)
	}
}

func TestDetectUsesLandoRunner(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".lando.yml"), []byte("name: test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	r := newFakeRunner()
	r.paths["lando"] = true
	r.out["lando php -m"] = "Xdebug\n"

	if !detectWith(r, root) {
		t.Fatal("expected Lando Xdebug detection")
	}
	if len(r.calls) != 1 || r.calls[0] != "lando php -m" {
		t.Fatalf("unexpected calls: %v", r.calls)
	}
}

func TestDisableDDEV(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ddev"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ddev", "config.yaml"), []byte("name: test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	r := newFakeRunner()
	r.paths["ddev"] = true

	if err := disableWith(r, root); err != nil {
		t.Fatalf("disableWith() = %v, want nil", err)
	}
	if len(r.calls) != 1 || r.calls[0] != "ddev xdebug off" {
		t.Fatalf("unexpected calls: %v", r.calls)
	}
}

func TestDisableDDEVErrorIncludesOutput(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ddev"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ddev", "config.yaml"), []byte("name: test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	r := newFakeRunner()
	r.paths["ddev"] = true
	r.errs["ddev xdebug off"] = errors.New("exit 1")
	r.out["ddev xdebug off"] = "project not running"

	err := disableWith(r, root)
	if err == nil || !strings.Contains(err.Error(), "project not running") {
		t.Fatalf("expected error with ddev output, got %v", err)
	}
}

func TestDisableLandoReturnsActionableError(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".lando.yml"), []byte("name: test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	r := newFakeRunner()
	r.paths["lando"] = true

	err := disableWith(r, root)
	if err == nil || !strings.Contains(err.Error(), ".lando.yml") {
		t.Fatalf("expected actionable Lando error, got %v", err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("expected no command execution, got %v", r.calls)
	}
}

func TestDisableHostUsesPhpenmodWhenAvailable(t *testing.T) {
	r := newFakeRunner()
	r.paths["phpenmod"] = true
	if err := disableWith(r, t.TempDir()); err != nil {
		t.Fatalf("disableWith() = %v, want nil", err)
	}
	if len(r.calls) != 1 || r.calls[0] != "phpenmod -v all -s all -x xdebug" {
		t.Fatalf("unexpected calls: %v", r.calls)
	}
}

func TestDisableHostWithoutPhpenmodFailsHonestly(t *testing.T) {
	r := newFakeRunner()
	err := disableWith(r, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("expected honest error without phpenmod, got %v", err)
	}
}
