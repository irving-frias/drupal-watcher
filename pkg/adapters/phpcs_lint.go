package adapters

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/irving-frias/drupal-watcher/pkg/core"
)

type PhpCsLintChecker struct {
	standard string
	root     string
	phpcsBin string
	once     sync.Once
}

func NewPhpCsLintChecker(standard string) *PhpCsLintChecker {
	return NewPhpCsLintCheckerAtRoot(standard, "")
}

func NewPhpCsLintCheckerAtRoot(standard, root string) *PhpCsLintChecker {
	return &PhpCsLintChecker{standard: standard, root: root}
}

func (c *PhpCsLintChecker) resolve(ctx context.Context) {
	c.once.Do(func() {
		for _, p := range []string{"vendor/bin/phpcs", "../vendor/bin/phpcs"} {
			if c.root != "" {
				p = filepath.Join(c.root, p)
			}
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				abs, _ := filepath.Abs(p)
				c.phpcsBin = abs
				break
			}
		}
		if c.phpcsBin == "" {
			if p, err := exec.LookPath("phpcs"); err == nil {
				c.phpcsBin = p
			}
		}

		if c.standard == "" || c.standard == "auto" {
			c.standard = detectDrupalStandardAtRootContext(ctx, c.root, c.phpcsBin)
		}
	})
}

func (c *PhpCsLintChecker) Lint(filePath string) *core.LintResult {
	return c.LintContext(context.Background(), filePath)
}

func (c *PhpCsLintChecker) LintContext(ctx context.Context, filePath string) *core.LintResult {
	c.resolve(ctx)
	if c.phpcsBin == "" {
		return &core.LintResult{File: filePath, Error: "phpcs not found"}
	}

	if isPHPLintExtension(filepath.Ext(filePath)) {
		if result := NewPhpLintChecker().LintContext(ctx, filePath); result != nil {
			return result
		}
	}

	cmd := exec.CommandContext(ctx, c.phpcsBin, "--standard="+c.standard, "--report=full", filePath)
	if c.root != "" {
		cmd.Dir = c.root
	}
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(string(out))
	if ctxErr := ctx.Err(); ctxErr != nil {
		msg = strings.TrimSpace(msg + "\n" + ctxErr.Error())
	}
	if msg == "" {
		msg = err.Error()
	}
	if len(msg) > 250 {
		msg = msg[:250] + "..."
	}
	return &core.LintResult{File: filePath, Error: msg}
}

func isPHPLintExtension(ext string) bool {
	switch ext {
	case ".php", ".module", ".inc", ".theme", ".install", ".profile", ".engine":
		return true
	default:
		return false
	}
}

func detectDrupalStandard() string {
	return detectDrupalStandardAtRoot("", "")
}

func detectDrupalStandardAtRoot(root, phpcsBin string) string {
	return detectDrupalStandardAtRootContext(context.Background(), root, phpcsBin)
}

func detectDrupalStandardAtRootContext(ctx context.Context, root, phpcsBin string) string {
	for _, name := range []string{"phpcs.xml", "phpcs.xml.dist", ".phpcs.xml", ".phpcs.xml.dist"} {
		candidate := filepath.Join(root, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}

	// Auto selects an installed, project-appropriate standard rather than
	// deriving coding standards from the Drupal major version.
	if phpcsBin != "" {
		cmd := exec.CommandContext(ctx, phpcsBin, "-i")
		if root != "" {
			cmd.Dir = root
		}
		if out, err := cmd.Output(); err == nil {
			for _, field := range strings.Fields(string(out)) {
				if field == "Drupal" {
					return "Drupal"
				}
			}
		}
	}
	return "Drupal"
}
