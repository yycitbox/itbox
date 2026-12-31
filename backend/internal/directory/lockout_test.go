package directory

import (
	"testing"
	"time"
)

func TestLockedNow(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		at       string
		duration time.Duration
		want     bool
	}{
		{"", 5 * time.Minute, false},
		{"20261230115800Z", 5 * time.Minute, true},
		{"20261230115000Z", 5 * time.Minute, false}, // the lock ran out; the mark stays
		{"20261230115000Z", 0, true},                // no duration: until an admin clears it
		{"000001010000Z", 5 * time.Minute, true},    // locked for good
		{"nonsense", 5 * time.Minute, false},
	} {
		if got := lockedNow(c.at, c.duration, now); got != c.want {
			t.Errorf("%q %v: got %v", c.at, c.duration, got)
		}
	}
}
