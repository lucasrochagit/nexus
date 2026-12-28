// Package redisprovider implements a nexus provider backed by Redis.
package redisprovider

import (
	"context"
	"errors"
	"fmt"

	nexus "github.com/lucasrochagit/nexus/go"
	"github.com/redis/go-redis/v9"
)

// Provider reads remote configs from Redis. Each namespace or scope is a hash,
// with a field for each config. It must be used by a single nexus.Client.
type Provider struct {
	// Prefix is the start of the Redis keys, "nexus" by default. It must be the
	// same one used to write the configs, and set before the Provider is used.
	Prefix string

	client     redis.UniversalClient
	ownsClient bool
	pubsub     *redis.PubSub // nil until Subscribe is called
}

// New returns a Provider that uses a client of the application, which remains
// responsible for closing it.
func New(client redis.UniversalClient) *Provider {
	return &Provider{Prefix: "nexus", client: client}
}

// NewFromURL returns a Provider that connects to a URL such as
// redis://user:password@localhost:6379/0. Closing it closes the connection.
func NewFromURL(url string) (*Provider, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		// err is left out because it may include the password.
		return nil, errors.New("redisprovider: invalid Redis URL: use redis://user:password@host:port/db, with special characters escaped")
	}
	provider := New(redis.NewClient(options))
	provider.ownsClient = true
	return provider, nil
}

// Get implements nexus.Provider.
func (p *Provider) Get(ctx context.Context, group nexus.Group, key string) ([]byte, bool, error) {
	data, err := p.client.HGet(ctx, fmt.Sprintf("%s:configs", p.key(group)), key).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	return data, err == nil, err
}

// GetAll implements nexus.Provider.
func (p *Provider) GetAll(ctx context.Context, group nexus.Group) (map[string][]byte, error) {
	fields, err := p.client.HGetAll(ctx, fmt.Sprintf("%s:configs", p.key(group))).Result()
	if err != nil {
		return nil, err
	}
	configs := make(map[string][]byte)
	for key, data := range fields {
		configs[key] = []byte(data)
	}
	return configs, nil
}

// Subscribe implements nexus.Subscriber.
func (p *Provider) Subscribe(ctx context.Context, groups []nexus.Group, onChange func()) error {
	var channels []string
	for _, group := range groups {
		channels = append(channels,
			fmt.Sprintf("%s:changed", p.key(group)),                // published by who writes the configs
			fmt.Sprintf("__keyspace@*__:%s:configs", p.key(group)), // sent by Redis, if enabled in the server
		)
	}

	p.pubsub = p.client.PSubscribe(ctx, channels...)
	if _, err := p.pubsub.Receive(ctx); err != nil { // waits for the confirmation
		p.pubsub.Close()
		return err
	}

	// After a reconnection, go-redis subscribes again and sends an event too.
	events := p.pubsub.ChannelWithSubscriptions()
	go func() {
		for range events {
			onChange()
		}
	}()
	return nil
}

// Close stops listening for changes and closes the connection, unless it
// belongs to the application.
func (p *Provider) Close() error {
	if p.pubsub != nil {
		p.pubsub.Close()
	}
	if p.ownsClient {
		return p.client.Close()
	}
	return nil
}

// key returns the start of the keys of a group. The braces make Redis Cluster
// keep them in the same node.
func (p *Provider) key(group nexus.Group) string {
	if group.Kind == nexus.GroupScope {
		return fmt.Sprintf("%s:scope:{%s}", p.Prefix, group.Name)
	}
	return fmt.Sprintf("%s:{%s}", p.Prefix, group.Name)
}
