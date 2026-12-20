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

func TestSubscribeCancelableStopsDelivery(t *testing.T) {
	bus := eventbus.New()
	var first, second int
	cancelFirst := bus.SubscribeCancelable("topic", func(any) { first++ })
	bus.Subscribe("topic", func(any) { second++ })

	if got := bus.SubscriberCount("topic"); got != 2 {
		t.Fatalf("expected 2 subscribers, got %d", got)
	}
	bus.Publish("topic", nil)
	cancelFirst()
	cancelFirst() // idempotent
	if got := bus.SubscriberCount("topic"); got != 1 {
		t.Fatalf("expected 1 subscriber after cancel, got %d", got)
	}
	bus.Publish("topic", nil)
	if first != 1 || second != 2 {
		t.Errorf("expected first=1 second=2, got first=%d second=%d", first, second)
	}
}

func TestSubscribeCancelableRemovesOnlyOwnTopic(t *testing.T) {
	bus := eventbus.New()
	cancelA := bus.SubscribeCancelable("a", func(any) {})
	cancelB := bus.SubscribeCancelable("b", func(any) {})
	cancelA()
	if got := bus.SubscriberCount("a"); got != 0 {
		t.Errorf("expected 0 subscribers for a, got %d", got)
	}
	if got := bus.SubscriberCount("b"); got != 1 {
		t.Errorf("expected 1 subscriber for b, got %d", got)
	}
	cancelB()
	if got := bus.SubscriberCount("b"); got != 0 {
		t.Errorf("expected 0 subscribers for b after cancel, got %d", got)
	}
}

func TestCancelDuringPublishFinishesSnapshot(t *testing.T) {
	bus := eventbus.New()
	var order []int
	var cancelSecond func()
	bus.Subscribe("topic", func(any) {
		order = append(order, 1)
		cancelSecond()
	})
	cancelSecond = bus.SubscribeCancelable("topic", func(any) {
		order = append(order, 2)
	})
	bus.Subscribe("topic", func(any) {
		order = append(order, 3)
	})

	bus.Publish("topic", nil)
	if len(order) != 3 || order[0] != 1 || order[1] != 2 || order[2] != 3 {
		t.Fatalf("expected snapshot order [1 2 3], got %v", order)
	}
	bus.Publish("topic", nil)
	if len(order) != 5 || order[3] != 1 || order[4] != 3 {
		t.Fatalf("expected removed handler skipped on next publish, got %v", order)
	}
}

func TestConcurrentPublishSubscribeCancel(t *testing.T) {
	bus := eventbus.New()
	var delivered atomic.Int64
	const workers = 8
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				cancel := bus.SubscribeCancelable("topic", func(any) {
					delivered.Add(1)
				})
				bus.Publish("topic", nil)
				cancel()
			}
		}()
	}
	// Let workers overlap, then stop them and verify all subscribers are gone.
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) {
		bus.Publish("topic", nil)
		if bus.SubscriberCount("topic") > workers*4 {
			t.Fatalf("unexpected subscriber growth: %d", bus.SubscriberCount("topic"))
		}
	}
	close(stop)
	wg.Wait()
	if got := bus.SubscriberCount("topic"); got != 0 {
		t.Fatalf("expected all temporary subscribers removed, got %d", got)
	}
	if delivered.Load() == 0 {
		t.Error("expected some deliveries during concurrent exercise")
	}
}
