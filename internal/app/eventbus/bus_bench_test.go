package eventbus_test

import (
	"testing"

	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
)

func BenchmarkPublish(b *testing.B) {
	bus := eventbus.New()
	noop := func(any) {}
	bus.Subscribe(eventbus.TopicFileChange, noop)
	bus.Subscribe(eventbus.TopicFileChange, noop)
	bus.Subscribe(eventbus.TopicFileChange, noop)
	var event any = struct{ Path string }{Path: "web/modules/custom/foo/foo.php"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bus.Publish(eventbus.TopicFileChange, event)
	}
}
