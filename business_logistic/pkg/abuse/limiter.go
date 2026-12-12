package abuse

import (
	"sync"
	"time"
)

// Limiter is a sliding-window counter. Callers choose the key, so a limit can
// be per account, per device, or per address without treating those as the same thing.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string][]int64
}

// New returns an empty limiter.
func New() *Limiter {
	return &Limiter{buckets: make(map[string][]int64)}
}

// Allow records one hit when the key is under limit. The second result is how
// long the caller should wait when the hit is refused.
func (l *Limiter) Allow(key string, limit int, window time.Duration) (bool, time.Duration) {
	if key == "" || limit < 1 || window <= 0 {
		return true, 0
	}
	now := time.Now().UnixNano()
	cutoff := now - window.Nanoseconds()

	l.mu.Lock()
	defer l.mu.Unlock()

	stamps := l.buckets[key]
	kept := stamps[:0]
	for _, stamp := range stamps {
		if stamp > cutoff {
			kept = append(kept, stamp)
		}
	}
	if len(kept) >= limit {
		retry := time.Duration(kept[0] + window.Nanoseconds() - now)
		if retry < time.Second {
			retry = time.Second
		}
		l.buckets[key] = kept
		return false, retry
	}
	l.buckets[key] = append(kept, now)
	return true, 0
}

// Reset drops every counter. Tests use it so cases do not share hits.
func (l *Limiter) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buckets = make(map[string][]int64)
}
