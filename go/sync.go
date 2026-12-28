package nexus

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"time"
)

const (
	// retryDelay is how long to wait before trying again when an update fails.
	retryDelay = 10 * time.Second

	// updateTimeout limits each update made in the background.
	updateTimeout = 10 * time.Second
)

// Start loads the configs and keeps them up to date until Close is called. In
// ModeDirect, it only checks that the provider can be read.
//
// ctx limits only the first load. If it fails, Start returns the error and
// keeps trying in the background, so the application can choose between
// stopping and going on with the fallbacks.
func (c *Client) Start(ctx context.Context) error {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	if c.cancel != nil || c.closed {
		return errors.New("nexus: client is already started or closed")
	}

	_, notifies := c.provider.(Subscriber)
	if c.mode == ModeMemory && !notifies && c.refreshInterval == 0 {
		c.logger.Warn("nexus: configs will not be updated",
			"reason", "the provider does not notify changes and RefreshInterval is not set")
	}

	err := c.update(ctx)
	runCtx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.background.Go(func() { c.keepUpdated(runCtx, err) })
	return err
}

// Close stops updating the configs and closes what the provider has opened. In
// ModeMemory, the last loaded values can still be read.
func (c *Client) Close() error {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true

	if c.cancel != nil {
		c.cancel()
		c.background.Wait()
	}
	if closer, ok := c.provider.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

// Ready reports whether the first load has succeeded, in Start or later in the
// background. Once true, it stays true even if the provider fails.
func (c *Client) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ready
}

// keepUpdated updates the configs when the provider notifies a change, at every
// refresh interval and some time after an update that failed.
func (c *Client) keepUpdated(ctx context.Context, err error) {
	for {
		wait := c.refreshInterval
		if err != nil {
			c.logger.Warn("nexus: update failed", "error", err, "retry_in", retryDelay)
			wait = retryDelay
		}
		var timer <-chan time.Time // never fires if there is nothing to wait for
		if wait > 0 {
			timer = time.After(wait)
		}

		select {
		case <-ctx.Done():
			return
		case <-timer:
		case <-c.changed:
		}

		updateCtx, cancel := context.WithTimeout(ctx, updateTimeout)
		err = c.update(updateCtx)
		cancel()
		if ctx.Err() != nil { // closed during the update
			return
		}
	}
}

// update subscribes to changes, if not yet subscribed, and loads all configs.
func (c *Client) update(ctx context.Context) error {
	groups := []Group{c.group} // enough to check the provider in ModeDirect
	var subscribeErr error
	if c.mode == ModeMemory {
		groups = slices.Collect(maps.Keys(c.configs))
		if subscriber, ok := c.provider.(Subscriber); ok && !c.subscribed {
			subscribeErr = subscriber.Subscribe(ctx, groups, c.onChange)
			c.subscribed = subscribeErr == nil
		}
	}

	var loadErr error
	for _, group := range groups {
		loadErr = errors.Join(loadErr, c.load(ctx, group))
	}
	if loadErr == nil {
		c.mu.Lock()
		c.ready = true
		c.mu.Unlock()
	}
	return errors.Join(subscribeErr, loadErr)
}

// onChange is called by the provider when any config changes.
func (c *Client) onChange() {
	select {
	case c.changed <- struct{}{}:
	default: // an update is already due
	}
}
