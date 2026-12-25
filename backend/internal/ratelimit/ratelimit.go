// Package ratelimit counts attempts per key in memory. The counts are lost when
// the server restarts and are not shared between servers.
package ratelimit

import (
	"sync"
	"time"
)

type Limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu        sync.Mutex
	entries   map[string]entry
	nextSweep time.Time
}

type entry struct {
	count int
	ends  time.Time
}

// New allows max attempts per key in each window. A window starts at the first attempt.
func New(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, now: time.Now, entries: map[string]entry{}}
}

// Take counts an attempt. When the key has none left, it returns how long to
// wait; otherwise it returns 0.
func (l *Limiter) Take(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweep(now)

	e, ok := l.entries[key]
	if !ok || !now.Before(e.ends) {
		e = entry{ends: now.Add(l.window)}
	}
	if e.count >= l.max {
		return e.ends.Sub(now)
	}
	e.count++
	l.entries[key] = e
	return 0
}

// Refund gives back one attempt, for one that turned out not to count.
func (l *Limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if e, ok := l.entries[key]; ok && e.count > 0 {
		e.count--
		l.entries[key] = e
	}
}

// sweep drops finished windows, so that old keys do not pile up.
func (l *Limiter) sweep(now time.Time) {
	if now.Before(l.nextSweep) {
		return
	}
	for key, e := range l.entries {
		if !now.Before(e.ends) {
			delete(l.entries, key)
		}
	}
	l.nextSweep = now.Add(l.window)
}
