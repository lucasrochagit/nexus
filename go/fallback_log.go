package nexus

import (
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Reasons for a read to return the fallback.
var (
	errNotFound     = errors.New("config not found")
	errTypeMismatch = errors.New("config has another type")
	errInvalid      = errors.New("config is invalid")
	errNotDeclared  = errors.New("scope not declared in the options")
	errNotLoaded    = errors.New("configs not loaded yet")
	errProvider     = errors.New("provider failed")
)

// fallbackLog logs the reads that return the fallback. The same config failing
// for the same reason is logged at most once per interval, so that a config read
// on every request does not flood the logs. An interval of zero logs everything.
type fallbackLog struct {
	logger   *slog.Logger
	interval time.Duration

	mu      sync.Mutex
	entries map[fallbackKey]*fallbackEntry
}

type fallbackKey struct {
	group  Group
	key    string
	reason error
}

type fallbackEntry struct {
	loggedAt time.Time
	skipped  int // occurrences since loggedAt
}

func newFallbackLog(logger *slog.Logger, interval time.Duration) *fallbackLog {
	return &fallbackLog{
		logger:   logger,
		interval: interval,
		entries:  make(map[fallbackKey]*fallbackEntry),
	}
}

func (l *fallbackLog) add(group Group, key string, err error) {
	skipped, ok := l.allow(fallbackKey{group: group, key: key, reason: reasonOf(err)})
	if !ok {
		return
	}
	l.logger.Warn("nexus: using fallback",
		string(group.Kind), group.Name, "key", key, "error", err, "skipped", skipped)
}

// allow reports whether an occurrence should be logged and how many were
// skipped since the last log.
func (l *fallbackLog) allow(key fallbackKey) (skipped int, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry, seen := l.entries[key]
	if seen && time.Since(entry.loggedAt) < l.interval {
		entry.skipped++
		return 0, false
	}
	if seen {
		skipped = entry.skipped
	}
	l.entries[key] = &fallbackEntry{loggedAt: time.Now()}
	return skipped, true
}

// reasonOf returns the reason wrapped by err. The text of err is not used
// because it can change on every occurrence, as in network errors.
func reasonOf(err error) error {
	for _, reason := range []error{
		errNotFound, errTypeMismatch, errInvalid, errNotDeclared, errNotLoaded, errProvider,
	} {
		if errors.Is(err, reason) {
			return reason
		}
	}
	return nil
}
