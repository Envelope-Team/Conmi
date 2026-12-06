package eventsearch

import (
	"context"
	"errors"
	"testing"
)

// Полная очередь больше не блокирует вызывающего: сразу возвращается ErrBusy.
func TestPublishDoesNotBlockWhenFull(t *testing.T) {
	h := NewEventHandler(nil) // обработчик не запущен, очередь не разбирается
	for i := 0; i < cap(h.events); i++ {
		if err := h.Publish(context.Background(), Event{Type: EventNewOrder}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Publish(context.Background(), Event{Type: EventNewOrder}); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
}
