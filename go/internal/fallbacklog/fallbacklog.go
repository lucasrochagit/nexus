// Package fallbacklog logs the reads that return the fallback.
package fallbacklog

import (
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Reasons for a read to return the fallback.
var (
	ErrNotFound     = errors.New("config not found")
	ErrTypeMismatch = errors.New("config has another type")
	ErrInvalid      = errors.New("config is invalid")
	ErrNotDeclared  = errors.New("scope not declared in the options")
	ErrNotLoaded    = errors.New("configs not loaded yet")
	ErrProvider     = errors.New("provider failed")
)

// Log logs the reads that return the fallback. The same config failing for the
// same reason is logged at most once per interval, so that a config read on
// every request does not flood the logs. An interval of zero logs everything.
type Log struct {
	logger   *slog.Logger
	interval time.Duration

	mu      sync.Mutex
	entries map[event]*entry
}

// event is what makes two occurrences the same.
type event struct {
	kind   string // namespace or scope
	group  string
	key    string
	reason error
}

type entry struct {
	loggedAt time.Time
	skipped  int // occurrences since loggedAt
}

// New returns a Log that writes to logger.
func New(logger *slog.Logger, interval time.Duration) *Log {
	return &Log{
		logger:   logger,
		interval: interval,
		entries:  make(map[event]*entry),
	}
}

// Add logs that a config of a namespace or scope could not be read. err must wrap
// one of the reasons above.
func (l *Log) Add(kind, group, key string, err error) {
	skipped, ok := l.allow(event{kind: kind, group: group, key: key, reason: reasonOf(err)})
	if !ok {
		return
	}
	l.logger.Warn("nexus: using fallback",
		kind, group, "key", key, "error", err, "skipped", skipped)
}

// allow reports whether an occurrence should be logged and how many were
// skipped since the last log.
func (l *Log) allow(e event) (skipped int, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	last, seen := l.entries[e]
	if seen && time.Since(last.loggedAt) < l.interval {
		last.skipped++
		return 0, false
	}
	if seen {
		skipped = last.skipped
	}
	l.entries[e] = &entry{loggedAt: time.Now()}
	return skipped, true
}

// reasonOf returns the reason wrapped by err. The text of err is not used
// because it can change on every occurrence, as in network errors.
func reasonOf(err error) error {
	for _, reason := range []error{
		ErrNotFound, ErrTypeMismatch, ErrInvalid, ErrNotDeclared, ErrNotLoaded, ErrProvider,
	} {
		if errors.Is(err, reason) {
			return reason
		}
	}
	return nil
}
