package eventbus

import (
	"sync"
)

type subscription struct {
	id uint64
	fn func(any)
}

type EventBus struct {
	mu       sync.RWMutex
	nextID   uint64
	handlers map[string][]subscription
}

func New() *EventBus {
	return &EventBus{
		handlers: make(map[string][]subscription),
	}
}

// Publish invokes all handlers subscribed to topic with event. Handlers are
// called in subscription order outside the lock, using a snapshot taken under
// the read lock. Handler slices are replaced copy-on-write on mutate, so the
// snapshot remains valid while subscribers are added or removed concurrently.
func (b *EventBus) Publish(topic string, event any) {
	b.mu.RLock()
	subs := b.handlers[topic]
	b.mu.RUnlock()
	for _, sub := range subs {
		sub.fn(event)
	}
}

// Subscribe registers handler for topic.
func (b *EventBus) Subscribe(topic string, handler func(any)) {
	b.subscribe(topic, handler)
}

// SubscribeCancelable registers handler for topic and returns an idempotent
// function that removes it. Removing a handler never affects handlers already
// invoked by an in-flight Publish.
func (b *EventBus) SubscribeCancelable(topic string, handler func(any)) func() {
	id := b.subscribe(topic, handler)
	return func() {
		b.unsubscribe(topic, id)
	}
}

func (b *EventBus) subscribe(topic string, handler func(any)) uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nextID++
	id := b.nextID
	old := b.handlers[topic]
	next := make([]subscription, len(old), len(old)+1)
	copy(next, old)
	next = append(next, subscription{id: id, fn: handler})
	b.handlers[topic] = next
	return id
}

func (b *EventBus) unsubscribe(topic string, id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	old := b.handlers[topic]
	idx := -1
	for i, sub := range old {
		if sub.id == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	next := make([]subscription, 0, len(old)-1)
	next = append(next, old[:idx]...)
	next = append(next, old[idx+1:]...)
	if len(next) == 0 {
		delete(b.handlers, topic)
		return
	}
	b.handlers[topic] = next
}

// SubscriberCount returns the number of handlers registered for topic.
func (b *EventBus) SubscriberCount(topic string) int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.handlers[topic])
}

const (
	TopicFileChange = "file.change"
	TopicCacheClear = "cache.clear"
	TopicError      = "error"
	TopicConfig     = "config.reload"
)
