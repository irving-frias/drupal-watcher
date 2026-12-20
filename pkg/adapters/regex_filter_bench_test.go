package adapters_test

import (
	"testing"

	"github.com/irving-frias/drupal-watcher/internal/utils"
	"github.com/irving-frias/drupal-watcher/pkg/adapters"
	"github.com/irving-frias/drupal-watcher/pkg/core"
)

func BenchmarkPatternFilter(b *testing.B) {
	filter := adapters.NewPatternFilter(utils.DefaultPatterns)
	events := []core.FileEvent{
		{Path: "web/modules/custom/foo/foo.php"},
		{Path: "web/modules/custom/foo/foo.info.yml"},
		{Path: "web/themes/custom/bar/templates/page.html.twig"},
		{Path: "web/modules/custom/foo/README.md"},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = filter.ShouldProcess(events[i%len(events)])
	}
}
