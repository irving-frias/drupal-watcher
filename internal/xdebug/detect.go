// Package xdebug detects and (when possible) disables Xdebug for the active
// PHP runtime: DDEV, Lando, or the host PHP installation.
package xdebug

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/drupal"
)

const commandTimeout = 3 * time.Second

type commandRunner interface {
	lookPath(file string) (string, error)
	run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type execRunner struct{}

func (execRunner) lookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (execRunner) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// Detect reports whether Xdebug is loaded by the host PHP runtime.
func Detect() bool {
	return DetectAt("")
}

// DetectAt reports whether Xdebug is loaded by the PHP runtime that serves
// the project at root (DDEV, Lando, or host PHP).
func DetectAt(root string) bool {
	return detectWith(execRunner{}, root)
}

// Disable attempts to disable Xdebug for the project runtime. It returns an
// error when no reliable automatic method is available instead of pretending
// the change succeeded.
func Disable() error {
	return DisableAt("")
}

// DisableAt attempts to disable Xdebug for the project runtime rooted at root.
func DisableAt(root string) error {
	return disableWith(execRunner{}, root)
}

func detectWith(r commandRunner, root string) bool {
	name, args := moduleListCommand(r, root)
	if name == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	out, err := r.run(ctx, name, args...)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.EqualFold(strings.TrimSpace(line), "xdebug") {
			return true
		}
	}
	return false
}

func moduleListCommand(r commandRunner, root string) (string, []string) {
	switch drupal.DetectRunner(root) {
	case "ddev":
		if _, err := r.lookPath("ddev"); err != nil {
			return "", nil
		}
		return "ddev", []string{"exec", "php", "-m"}
	case "lando":
		if _, err := r.lookPath("lando"); err != nil {
			return "", nil
		}
		return "lando", []string{"php", "-m"}
	default:
		if _, err := r.lookPath("php"); err != nil {
			return "", nil
		}
		return "php", []string{"-m"}
	}
}

func disableWith(r commandRunner, root string) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	switch drupal.DetectRunner(root) {
	case "ddev":
		if _, err := r.lookPath("ddev"); err != nil {
			return errors.New("ddev not found in PATH")
		}
		out, err := r.run(ctx, "ddev", "xdebug", "off")
		if err != nil {
			return commandError("ddev xdebug off", out, err)
		}
		return nil
	case "lando":
		return errors.New("xdebug in Lando is managed in .lando.yml; set xdebug: false and restart Lando")
	}

	if _, err := r.lookPath("phpenmod"); err == nil {
		out, err := r.run(ctx, "phpenmod", "-v", "all", "-s", "all", "-x", "xdebug")
		if err != nil {
			return commandError("phpenmod", out, err)
		}
		return nil
	}
	return errors.New("automatic Xdebug disable is unavailable; disable it in php.ini or run PHP with XDEBUG_MODE=off")
}

func commandError(what string, out []byte, err error) error {
	msg := strings.TrimSpace(string(out))
	if msg == "" {
		msg = err.Error()
	}
	return fmt.Errorf("%s failed: %s", what, msg)
}
