package eventbus_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irving-frias/drupal-watcher/internal/app/eventbus"
)

func TestPublishDeliversInSubscriptionOrder(t *testing.T) {
	bus := eventbus.New()
	var received []int
	bus.Subscribe("topic", func(event any) {
		received = append(received, event.(int))
	})

	for _, value := range []int{1, 2, 3} {
		bus.Publish("topic", value)
	}
	if len(received) != 3 {
		t.Fatalf("expected 3 events, got %d", len(received))
	}
	for i, value := range received {
		if value != i+1 {
			t.Errorf("event %d: expected %d, got %d", i, i+1, value)
		}
	}
}

func TestPublishAppliesBackpressure(t *testing.T) {
	bus := eventbus.New()
	started := make(chan struct{})
	release := make(chan struct{})
	bus.Subscribe("topic", func(any) {
		close(started)
		<-release
	})

	done := make(chan struct{})
	go func() {
		bus.Publish("topic", nil)
		close(done)
	}()
	<-started
	select {
	case <-done:
		t.Fatal("Publish returned before the consumer finished")
	case <-time.After(25 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Publish remained blocked after releasing the consumer")
	}
}

func TestConcurrentSubscribe(t *testing.T) {
	bus := eventbus.New()
	var calls atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			bus.Subscribe("topic", func(any) { calls.Add(1) })
		}()
	}
	wg.Wait()
	bus.Publish("topic", nil)
	if got := calls.Load(); got != 20 {
		t.Errorf("expected 20 handlers, got %d", got)
	}
}

func TestSubscriberCount(t *testing.T) {
	bus := eventbus.New()
	if got := bus.SubscriberCount("topic"); got != 0 {
		t.Fatalf("expected 0 subscribers, got %d", got)
	}
	bus.Subscribe("topic", func(any) {})
	bus.Subscribe("topic", func(any) {})
	bus.Subscribe("other", func(any) {})
	if got := bus.SubscriberCount("topic"); got != 2 {
		t.Errorf("expected 2 subscribers for topic, got %d", got)
	}
	if got := bus.SubscriberCount("other"); got != 1 {
		t.Errorf("expected 1 subscriber for other, got %d", got)
	}
	if got := bus.SubscriberCount("missing"); got != 0 {
		t.Errorf("expected 0 subscribers for missing, got %d", got)
	}
}
