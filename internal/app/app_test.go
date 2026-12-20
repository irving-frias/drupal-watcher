package app

import (
	"context"
	"testing"

	"github.com/samber/do/v2"
)

func TestShutdownReturnsNilWithoutErrors(t *testing.T) {
	i := do.New()
	if err := Shutdown(i, context.Background()); err != nil {
		t.Fatalf("expected nil shutdown error, got %v", err)
	}
}
