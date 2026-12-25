package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Now()
	l := New(2, time.Minute)
	l.now = func() time.Time { return now }

	take := func(key string, want time.Duration) {
		t.Helper()
		if got := l.Take(key); got != want {
			t.Errorf("Take(%q) = %v, want %v", key, got, want)
		}
	}

	take("a", 0)
	take("a", 0)
	now = now.Add(20 * time.Second)
	take("a", 40*time.Second)
	take("b", 0)

	l.Refund("a")
	take("a", 0)
	take("a", 40*time.Second)

	now = now.Add(40 * time.Second)
	take("a", 0)

	now = now.Add(2 * time.Minute)
	take("c", 0)
	if len(l.entries) != 1 {
		t.Errorf("%d keys kept, want only the current one", len(l.entries))
	}
}
