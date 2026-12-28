package redisprovider

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	nexus "github.com/lucasrochagit/nexus/go"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

var (
	_ nexus.Provider   = (*Provider)(nil)
	_ nexus.Subscriber = (*Provider)(nil)
	_ io.Closer        = (*Provider)(nil)

	namespace = nexus.Group{Kind: nexus.GroupNamespace, Name: "checkout-api"}
	payments  = nexus.Group{Kind: nexus.GroupScope, Name: "payments"}
)

const (
	namespaceKey     = "nexus-test:{checkout-api}:configs"
	namespaceChannel = "nexus-test:{checkout-api}:changed"
	paymentsKey      = "nexus-test:scope:{payments}:configs"
)

// connect returns a client for the Redis in NEXUS_TEST_REDIS_URL, without any
// key of a previous test. It skips the test if the variable is not set.
func connect(t *testing.T) *redis.Client {
	redisURL := os.Getenv("NEXUS_TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("NEXUS_TEST_REDIS_URL is not set")
	}
	options, err := redis.ParseURL(redisURL)
	assert.NoError(t, err)
	client := redis.NewClient(options)
	t.Cleanup(func() { client.Close() })
	assert.NoError(t, client.Del(context.Background(), namespaceKey, paymentsKey).Err())
	return client
}

// newTestProvider returns a Provider that does not mix with real configs.
func newTestProvider(client *redis.Client) *Provider {
	provider := New(client)
	provider.Prefix = "nexus-test"
	return provider
}

// startNexus starts a nexus client that reads from Redis.
func startNexus(t *testing.T, provider nexus.Provider) *nexus.Client {
	client, err := nexus.New(nexus.Options{
		Namespace: "checkout-api",
		Scopes:    []string{"payments"},
		Provider:  provider,
		Logger:    slog.New(slog.DiscardHandler),
	})
	assert.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, client.Close()) })
	assert.NoError(t, client.Start(context.Background()))
	return client
}

func assertBecomes(t *testing.T, want int, client *nexus.Client) {
	t.Helper()
	assert.Eventually(t, func() bool {
		return client.GetInt(context.Background(), "max_items", 0) == want
	}, 5*time.Second, 10*time.Millisecond)
}

func TestProviderKey(t *testing.T) {
	t.Run("Should tell a namespace from a scope with the same name", func(t *testing.T) {
		provider := New(nil)
		assert.Equal(t, "nexus:{payments}",
			provider.key(nexus.Group{Kind: nexus.GroupNamespace, Name: "payments"}))
		assert.Equal(t, "nexus:scope:{payments}", provider.key(payments))
	})
	t.Run("Should use the given prefix", func(t *testing.T) {
		provider := New(nil)
		provider.Prefix = "other"
		assert.Equal(t, "other:{checkout-api}", provider.key(namespace))
	})
}

func TestNewFromURL(t *testing.T) {
	t.Run("Should not include the password in the error", func(t *testing.T) {
		for _, redisURL := range []string{"redis://user:hunter2@host:port", "http://user:hunter2@host"} {
			_, err := NewFromURL(redisURL)
			if assert.Error(t, err) {
				assert.NotContains(t, err.Error(), "hunter2")
			}
		}
	})
	t.Run("Should close the connection it has opened", func(t *testing.T) {
		connect(t)
		provider, err := NewFromURL(os.Getenv("NEXUS_TEST_REDIS_URL"))
		assert.NoError(t, err)
		assert.NoError(t, provider.Close())
		_, _, err = provider.Get(context.Background(), namespace, "max_items")
		assert.ErrorIs(t, err, redis.ErrClosed)
	})
}

func TestProviderGet(t *testing.T) {
	ctx := context.Background()

	t.Run("Should return the config of the requested group", func(t *testing.T) {
		client := connect(t)
		assert.NoError(t, client.HSet(ctx, namespaceKey, "max_items", "a").Err())
		assert.NoError(t, client.HSet(ctx, paymentsKey, "max_items", "b").Err())
		provider := newTestProvider(client)

		data, found, err := provider.Get(ctx, namespace, "max_items")
		assert.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "a", string(data))

		data, found, err = provider.Get(ctx, payments, "max_items")
		assert.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "b", string(data))
	})
	t.Run("Should return not found if the config does not exist", func(t *testing.T) {
		provider := newTestProvider(connect(t))
		_, found, err := provider.Get(ctx, namespace, "max_items")
		assert.NoError(t, err)
		assert.False(t, found)
	})
	t.Run("Should return an error if Redis cannot be reached", func(t *testing.T) {
		client := redis.NewClient(&redis.Options{Addr: "localhost:1", MaxRetries: -1})
		defer client.Close()
		_, _, err := newTestProvider(client).Get(ctx, namespace, "max_items")
		assert.Error(t, err)
	})
}

func TestProviderGetAll(t *testing.T) {
	ctx := context.Background()

	t.Run("Should return all configs of the group", func(t *testing.T) {
		client := connect(t)
		assert.NoError(t, client.HSet(ctx, namespaceKey, "max_items", "a", "log_level", "b").Err())
		configs, err := newTestProvider(client).GetAll(ctx, namespace)
		assert.NoError(t, err)
		assert.Equal(t, map[string][]byte{"max_items": []byte("a"), "log_level": []byte("b")}, configs)
	})
	t.Run("Should return no configs if the group does not exist", func(t *testing.T) {
		configs, err := newTestProvider(connect(t)).GetAll(ctx, namespace)
		assert.NoError(t, err)
		assert.Empty(t, configs)
	})
	t.Run("Should return an error if Redis cannot be reached", func(t *testing.T) {
		client := redis.NewClient(&redis.Options{Addr: "localhost:1", MaxRetries: -1})
		defer client.Close()
		_, err := newTestProvider(client).GetAll(ctx, namespace)
		assert.Error(t, err)
	})
}

func TestProviderSubscribe(t *testing.T) {
	ctx := context.Background()
	set := func(t *testing.T, client *redis.Client, value int) {
		config := fmt.Sprintf(`{"type":"integer","value":%d}`, value)
		assert.NoError(t, client.HSet(ctx, namespaceKey, "max_items", config).Err())
	}

	t.Run("Should update the configs when a change is published", func(t *testing.T) {
		client := connect(t)
		set(t, client, 1)
		reader := startNexus(t, newTestProvider(client))
		assert.Equal(t, 1, reader.GetInt(ctx, "max_items", 0))

		set(t, client, 2)
		assert.NoError(t, client.Publish(ctx, namespaceChannel, "1").Err())
		assertBecomes(t, 2, reader)
	})
	t.Run("Should update the configs after a manual change", func(t *testing.T) {
		client := connect(t)
		enabled := client.ConfigGet(ctx, "notify-keyspace-events").Val()["notify-keyspace-events"]
		if !strings.Contains(enabled, "K") {
			t.Skip("keyspace notifications are not enabled in Redis")
		}
		set(t, client, 1)
		reader := startNexus(t, newTestProvider(client))

		set(t, client, 2)
		assertBecomes(t, 2, reader)
		assert.NoError(t, client.HDel(ctx, namespaceKey, "max_items").Err())
		assertBecomes(t, 0, reader)
	})
	t.Run("Should update the configs after reconnecting", func(t *testing.T) {
		client := connect(t)
		set(t, client, 1)
		reader := startNexus(t, newTestProvider(client))
		time.Sleep(100 * time.Millisecond) // lets the client finish starting

		// The connection is lost in the same transaction as the change, so the
		// change cannot be notified.
		_, err := client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
			tx.ClientKillByFilter(ctx, "TYPE", "pubsub")
			tx.HSet(ctx, namespaceKey, "max_items", `{"type":"integer","value":2}`)
			return nil
		})
		assert.NoError(t, err)
		assertBecomes(t, 2, reader)
	})
	t.Run("Should return an error if Redis cannot be reached", func(t *testing.T) {
		client := redis.NewClient(&redis.Options{Addr: "localhost:1", MaxRetries: -1})
		defer client.Close()
		provider := newTestProvider(client)
		assert.Error(t, provider.Subscribe(ctx, []nexus.Group{namespace}, func() {}))
		assert.NoError(t, provider.Close())
	})
}

func TestProviderClose(t *testing.T) {
	t.Run("Should not close a client that belongs to the application", func(t *testing.T) {
		client := connect(t)
		provider := newTestProvider(client)
		assert.NoError(t, provider.Subscribe(context.Background(), []nexus.Group{namespace}, func() {}))
		assert.NoError(t, provider.Close())
		assert.NoError(t, client.Ping(context.Background()).Err())
	})
}
