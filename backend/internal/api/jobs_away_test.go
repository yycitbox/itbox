package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"it-platform/backend/internal/jobpass"
)

// The directory being away is not a refusal: the grant waits for it.
func TestAGrantWaitsWhileAccessCannotBeAsked(t *testing.T) {
	s := newAccessFixture(t).s
	away := errors.New("directory away")
	store := jobpass.Store{DB: s.DB, May: func(context.Context, string) (bool, error) { return false, away }}
	id, secret, err := store.Create(t.Context(), "ann", time.Now().Add(-time.Second), "UTC", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exchange(t.Context(), id, secret); !errors.Is(err, away) {
		t.Fatal(err)
	}
	store.May = func(context.Context, string) (bool, error) { return true, nil }
	if _, err := store.Exchange(t.Context(), id, secret); err != nil {
		t.Fatal(err)
	}
}
