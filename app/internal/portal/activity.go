package portal

import (
	"sync"
	"time"
)

// ActivityEntry is one portal action shown in the activity feed.
type ActivityEntry struct {
	At     time.Time
	User   string
	Action string
	Target string
}

// ActivityLog is a fixed-size, in-memory ring buffer. It resets when the
// process restarts, which is intentional for the lab.
type ActivityLog struct {
	mu      sync.Mutex
	max     int
	entries []ActivityEntry
}

// NewActivityLog creates a log that keeps the most recent max entries.
func NewActivityLog(max int) *ActivityLog {
	if max <= 0 {
		max = 20
	}
	return &ActivityLog{max: max}
}

// Add records one action, dropping the oldest entry when the buffer is full.
func (l *ActivityLog) Add(user, action, target string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, ActivityEntry{
		At:     time.Now().UTC(),
		User:   user,
		Action: action,
		Target: target,
	})
	if len(l.entries) > l.max {
		l.entries = l.entries[len(l.entries)-l.max:]
	}
}

// Recent returns the newest entries first.
func (l *ActivityLog) Recent() []ActivityEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]ActivityEntry, len(l.entries))
	for i := range l.entries {
		out[i] = l.entries[len(l.entries)-1-i]
	}
	return out
}

// Len returns the number of buffered entries.
func (l *ActivityLog) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// Reset empties the buffer.
func (l *ActivityLog) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = nil
}
