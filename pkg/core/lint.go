package core

import "context"

type LintResult struct {
	File  string
	Error string
}

type LintChecker interface {
	Lint(filePath string) *LintResult
}

// ContextLintChecker is implemented by linters that can be cancelled.
// LintWithContext keeps existing LintChecker implementations compatible.
type ContextLintChecker interface {
	LintContext(ctx context.Context, filePath string) *LintResult
}

func LintWithContext(ctx context.Context, checker LintChecker, filePath string) *LintResult {
	if contextual, ok := checker.(ContextLintChecker); ok {
		return contextual.LintContext(ctx, filePath)
	}
	return checker.Lint(filePath)
}
