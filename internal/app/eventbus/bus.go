package eventbus

import (
	"sync"
)

type EventBus struct {
	mu       sync.RWMutex
	handlers map[string][]func(any)
}

func New() *EventBus {
	return &EventBus{
		handlers: make(map[string][]func(any)),
	}
}

func (b *EventBus) Publish(topic string, event any) {
	b.mu.RLock()
	hs := b.handlers[topic]
	b.mu.RUnlock()
	for _, h := range hs {
		h(event)
	}
}

func (b *EventBus) Subscribe(topic string, handler func(any)) {
	b.mu.Lock()
	b.handlers[topic] = append(b.handlers[topic], handler)
	b.mu.Unlock()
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
)
