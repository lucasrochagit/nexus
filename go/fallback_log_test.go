package nexus

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func newTestFallbackLog(interval time.Duration) (*fallbackLog, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	return newFallbackLog(slog.New(slog.NewTextHandler(logs, nil)), interval), logs
}

func TestFallbackLogAdd(t *testing.T) {
	t.Run("Should log a repeated reason once per interval, with the number skipped", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			log, logs := newTestFallbackLog(time.Minute)
			for range 5 {
				log.add(testNamespace, "key", errNotFound)
			}
			assert.Equal(t, 1, strings.Count(logs.String(), "\n"))

			logs.Reset()
			time.Sleep(time.Minute)
			log.add(testNamespace, "key", errNotFound)
			log.add(testNamespace, "key", errNotFound)
			assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
			assert.Contains(t, logs.String(), "skipped=4")
		})
	})
	t.Run("Should log each config, group and reason separately", func(t *testing.T) {
		log, logs := newTestFallbackLog(time.Minute)
		log.add(testNamespace, "key", errNotFound)
		log.add(testNamespace, "other", errNotFound)
		log.add(testGlobal, "key", errNotFound)
		log.add(testNamespace, "key", errTypeMismatch)
		assert.Equal(t, 4, strings.Count(logs.String(), "\n"))
	})
	t.Run("Should treat errors with the same reason and different texts as repeated", func(t *testing.T) {
		log, logs := newTestFallbackLog(time.Minute)
		for port := range 5 {
			log.add(testNamespace, "key", fmt.Errorf("%w: timeout on port %d", errProvider, port))
		}
		assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
	})
	t.Run("Should log every occurrence if the interval is zero", func(t *testing.T) {
		log, logs := newTestFallbackLog(0)
		for range 5 {
			log.add(testNamespace, "key", errNotFound)
		}
		assert.Equal(t, 5, strings.Count(logs.String(), "\n"))
	})
}
