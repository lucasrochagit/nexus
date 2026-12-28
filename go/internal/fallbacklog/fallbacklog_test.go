package fallbacklog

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

func newTestLog(interval time.Duration) (*Log, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	return New(slog.New(slog.NewTextHandler(logs, nil)), interval), logs
}

func TestLogAdd(t *testing.T) {
	t.Run("Should log a repeated reason once per interval, with the number skipped", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			log, logs := newTestLog(time.Minute)
			for range 5 {
				log.Add("namespace", "checkout-api", "key", ErrNotFound)
			}
			assert.Equal(t, 1, strings.Count(logs.String(), "\n"))

			logs.Reset()
			time.Sleep(time.Minute)
			log.Add("namespace", "checkout-api", "key", ErrNotFound)
			log.Add("namespace", "checkout-api", "key", ErrNotFound)
			assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
			assert.Contains(t, logs.String(), "skipped=4")
		})
	})
	t.Run("Should log each config, group and reason separately", func(t *testing.T) {
		log, logs := newTestLog(time.Minute)
		log.Add("namespace", "checkout-api", "key", ErrNotFound)
		log.Add("namespace", "checkout-api", "other", ErrNotFound)
		log.Add("scope", "global", "key", ErrNotFound)
		log.Add("namespace", "checkout-api", "key", ErrTypeMismatch)
		assert.Equal(t, 4, strings.Count(logs.String(), "\n"))
	})
	t.Run("Should treat errors with the same reason and different texts as repeated", func(t *testing.T) {
		log, logs := newTestLog(time.Minute)
		for port := range 5 {
			log.Add("namespace", "checkout-api", "key", fmt.Errorf("%w: timeout on port %d", ErrProvider, port))
		}
		assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
	})
	t.Run("Should log every occurrence if the interval is zero", func(t *testing.T) {
		log, logs := newTestLog(0)
		for range 5 {
			log.Add("namespace", "checkout-api", "key", ErrNotFound)
		}
		assert.Equal(t, 5, strings.Count(logs.String(), "\n"))
	})
}
