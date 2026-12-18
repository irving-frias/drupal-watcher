package adapters

import (
	"context"
	"fmt"
	"os"

	"github.com/irving-frias/drupal-watcher/pkg/core"
	"gopkg.in/yaml.v3"
)

type YamlLintChecker struct{}

func NewYamlLintChecker() *YamlLintChecker {
	return &YamlLintChecker{}
}

func (c *YamlLintChecker) Lint(filePath string) *core.LintResult {
	return c.LintContext(context.Background(), filePath)
}

func (c *YamlLintChecker) LintContext(ctx context.Context, filePath string) *core.LintResult {
	if err := ctx.Err(); err != nil {
		return &core.LintResult{File: filePath, Error: err.Error()}
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return &core.LintResult{File: filePath, Error: fmt.Sprintf("read: %v", err)}
	}
	var out interface{}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return &core.LintResult{File: filePath, Error: fmt.Sprintf("yaml: %v", err)}
	}
	if msg := validateDrupalYamlSchema(filePath, data); msg != "" {
		return &core.LintResult{File: filePath, Error: fmt.Sprintf("yaml schema: %s", msg)}
	}
	return nil
}
