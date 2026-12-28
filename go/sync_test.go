package nexus

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

// remoteProvider simulates a source that changes, notifies and fails. Every
// group has a single config, named "key".
type remoteProvider struct {
	mu           sync.Mutex
	value        int
	err          error
	subscribeErr error
	onChange     func()
	loads        map[Group]int
	closed       int
}

func (p *remoteProvider) Get(context.Context, Group, string) ([]byte, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.config(), true, p.err
}

func (p *remoteProvider) GetAll(_ context.Context, group Group) (map[string][]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.loads == nil {
		p.loads = make(map[Group]int)
	}
	p.loads[group]++
	return map[string][]byte{"key": p.config()}, p.err
}

func (p *remoteProvider) Subscribe(_ context.Context, _ []Group, onChange func()) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onChange = onChange
	return p.subscribeErr
}

func (p *remoteProvider) Close() error {
	p.closed++
	return nil
}

func (p *remoteProvider) config() []byte {
	return fmt.Appendf(nil, `{"type":"integer","value":%d}`, p.value)
}

func (p *remoteProvider) set(value int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.value, p.err = value, err
}

func (p *remoteProvider) loadsOf(group Group) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.loads[group]
}

// interruptedProvider can block until the context is done.
type interruptedProvider struct {
	stubProvider
	block atomic.Bool
}

func (p *interruptedProvider) GetAll(ctx context.Context, _ Group) (map[string][]byte, error) {
	if p.block.Load() {
		<-ctx.Done()
	}
	return nil, ctx.Err()
}

// logBuffer can be read while the client is writing logs in the background.
type logBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *logBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(data)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// startTestClient starts a client that is closed at the end of the test. It
// must be called inside a synctest bubble, where time is simulated.
func startTestClient(t *testing.T, opts Options) (*Client, *logBuffer, error) {
	logs := &logBuffer{}
	opts.Namespace = "checkout-api"
	opts.Logger = slog.New(slog.NewTextHandler(logs, nil))
	client, err := New(opts)
	assert.NoError(t, err)

	err = client.Start(context.Background())
	t.Cleanup(func() { assert.NoError(t, client.Close()) })
	synctest.Wait()
	return client, logs, err
}

func TestClientStart(t *testing.T) {
	ctx := context.Background()
	failure := errors.New("connection refused")

	t.Run("Should load the namespace, the global scope and the declared scopes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client, _, err := startTestClient(t, Options{
				Provider: &remoteProvider{value: 1},
				Scopes:   []string{"payments"},
			})
			assert.NoError(t, err)
			assert.Equal(t, 1, client.GetInt(ctx, "key", 0))
			assert.Equal(t, 1, client.Global().GetInt(ctx, "key", 0))
			assert.Equal(t, 1, client.Scope("payments").GetInt(ctx, "key", 0))
		})
	})
	t.Run("Should return the error and recover in the background", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			provider := &remoteProvider{err: failure}
			client, _, err := startTestClient(t, Options{Provider: provider})
			assert.ErrorIs(t, err, failure)
			assert.False(t, client.Ready())

			provider.set(1, nil)
			time.Sleep(retryDelay)
			synctest.Wait()
			assert.True(t, client.Ready())
			assert.Equal(t, 1, client.GetInt(ctx, "key", 0))
		})
	})
	t.Run("Should only check the provider in ModeDirect", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			provider := &remoteProvider{value: 1}
			client, _, err := startTestClient(t, Options{Provider: provider, Mode: ModeDirect})
			assert.NoError(t, err)
			assert.True(t, client.Ready())
			assert.Equal(t, 1, provider.loadsOf(testNamespace))
			assert.Equal(t, 0, provider.loadsOf(testGlobal))
			assert.Nil(t, provider.onChange)
		})
	})
	t.Run("Should return an error if already started or closed", func(t *testing.T) {
		client, err := New(Options{Namespace: "checkout-api", Provider: &remoteProvider{}})
		assert.NoError(t, err)
		assert.NoError(t, client.Start(ctx))
		assert.ErrorContains(t, client.Start(ctx), "already started")
		assert.NoError(t, client.Close())
		assert.ErrorContains(t, client.Start(ctx), "already started or closed")
	})
	t.Run("Should warn if the configs will not be updated", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			onlyProvider := struct{ Provider }{&remoteProvider{}}

			_, logs, _ := startTestClient(t, Options{Provider: onlyProvider})
			assert.Contains(t, logs.String(), "configs will not be updated")

			_, logs, _ = startTestClient(t, Options{Provider: onlyProvider, RefreshInterval: time.Minute})
			assert.Empty(t, logs.String())

			_, logs, _ = startTestClient(t, Options{Provider: &remoteProvider{}})
			assert.Empty(t, logs.String())
		})
	})
}

func TestClientUpdates(t *testing.T) {
	ctx := context.Background()
	failure := errors.New("connection refused")

	t.Run("Should load the new values when a change is notified", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			provider := &remoteProvider{value: 1}
			client, _, _ := startTestClient(t, Options{Provider: provider})

			provider.set(2, nil)
			assert.Equal(t, 1, client.GetInt(ctx, "key", 0))
			provider.onChange()
			synctest.Wait()
			assert.Equal(t, 2, client.GetInt(ctx, "key", 0))
		})
	})
	t.Run("Should not load once per notification if they pile up", func(t *testing.T) {
		client, _ := newTestClient(t, &remoteProvider{}, ModeMemory)
		for range 5 {
			client.onChange()
		}
		assert.Len(t, client.changed, 1)
	})
	t.Run("Should load again only if a refresh interval is set", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			provider := &remoteProvider{value: 1}
			refreshed, _, _ := startTestClient(t, Options{Provider: provider, RefreshInterval: time.Minute})
			notRefreshed, _, _ := startTestClient(t, Options{Provider: provider})

			provider.set(2, nil)
			time.Sleep(time.Minute)
			synctest.Wait()
			assert.Equal(t, 2, refreshed.GetInt(ctx, "key", 0))
			assert.Equal(t, 1, notRefreshed.GetInt(ctx, "key", 0))
		})
	})
	t.Run("Should keep the last values and try again if a load fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			provider := &remoteProvider{value: 1}
			client, logs, _ := startTestClient(t, Options{Provider: provider})

			provider.set(2, failure)
			provider.onChange()
			synctest.Wait()
			assert.Equal(t, 1, client.GetInt(ctx, "key", 0))
			assert.True(t, client.Ready())
			assert.Contains(t, logs.String(), "update failed")

			provider.set(2, nil)
			time.Sleep(retryDelay)
			synctest.Wait()
			assert.Equal(t, 2, client.GetInt(ctx, "key", 0))
		})
	})
	t.Run("Should retry the subscription and load what changed meanwhile", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			provider := &remoteProvider{value: 1, subscribeErr: failure}
			client, _, err := startTestClient(t, Options{Provider: provider})
			assert.ErrorIs(t, err, failure)
			assert.True(t, client.Ready())
			assert.Equal(t, 1, client.GetInt(ctx, "key", 0))

			provider.set(2, nil)
			provider.mu.Lock()
			provider.subscribeErr = nil
			provider.mu.Unlock()
			time.Sleep(retryDelay)
			synctest.Wait()
			assert.Equal(t, 2, client.GetInt(ctx, "key", 0))
		})
	})
}

func TestClientClose(t *testing.T) {
	ctx := context.Background()

	t.Run("Should stop updating, close the provider once and keep the values", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			provider := &remoteProvider{value: 1}
			client, _, _ := startTestClient(t, Options{Provider: provider, RefreshInterval: time.Minute})
			assert.NoError(t, client.Close())
			assert.NoError(t, client.Close())
			assert.Equal(t, 1, provider.closed)

			provider.set(2, nil)
			time.Sleep(time.Hour)
			assert.Equal(t, 1, client.GetInt(ctx, "key", 0))
		})
	})
	t.Run("Should not log a failure if an update is interrupted", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			provider := &interruptedProvider{}
			client, logs, err := startTestClient(t, Options{Provider: provider, RefreshInterval: time.Minute})
			assert.NoError(t, err)

			provider.block.Store(true)
			time.Sleep(time.Minute)
			synctest.Wait() // the update is waiting for the provider
			assert.NoError(t, client.Close())
			assert.Empty(t, logs.String())
		})
	})
	t.Run("Should close the provider even if the client was not started", func(t *testing.T) {
		provider := &remoteProvider{}
		client, _ := newTestClient(t, provider, ModeMemory)
		assert.NoError(t, client.Close())
		assert.Equal(t, 1, provider.closed)
	})
}
