package adapters_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

type noopLintChecker struct{}

func (noopLintChecker) Lint(string) *core.LintResult { return nil }

func BenchmarkCachingLintChecker(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "example.php")
	if err := os.WriteFile(path, []byte("<?php\nreturn 42;\n"), 0644); err != nil {
		b.Fatal(err)
	}
	checker := adapters.NewCachingLintChecker(noopLintChecker{})
	if res := checker.Lint(path); res != nil {
		b.Fatalf("unexpected lint result: %+v", res)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if res := checker.Lint(path); res != nil {
			b.Fatalf("unexpected lint result: %+v", res)
		}
	}
}
