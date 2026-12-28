// Package nexus reads remote configs and always has a value to return: when a
// config cannot be read, it logs the reason and returns the fallback given by
// the application.
package nexus

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/lucasrochagit/nexus/go/internal/config"
	"github.com/lucasrochagit/nexus/go/internal/fallbacklog"
)

// Client reads the configs of an application. Its Get methods read from the
// application's namespace. It is safe for concurrent use.
type Client struct {
	Reader

	provider        Provider
	mode            Mode
	readTimeout     time.Duration
	refreshInterval time.Duration
	logger          *slog.Logger
	fallbackLog     *fallbacklog.Log

	// configs has the configs in memory, by group and name. It has an entry for
	// each group that the application can read, which is nil until loaded.
	configs map[Group]map[string]config.Config
	ready   bool         // all groups were loaded at least once
	mu      sync.RWMutex // guards configs and ready

	changed    chan struct{} // receives a signal when the provider notifies a change
	subscribed bool          // the provider is already notifying changes

	// lifecycle guards cancel and closed. cancel is nil until Start is called.
	lifecycle  sync.Mutex
	cancel     context.CancelFunc
	closed     bool
	background sync.WaitGroup
}

// New validates opts and returns a Client. It does not access the provider.
func New(opts Options) (*Client, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	opts.setDefaults()

	namespace := Group{Kind: GroupNamespace, Name: opts.Namespace}
	configs := map[Group]map[string]config.Config{
		namespace:                             nil,
		{Kind: GroupScope, Name: GlobalScope}: nil,
	}
	for _, scope := range opts.Scopes {
		configs[Group{Kind: GroupScope, Name: scope}] = nil
	}

	client := &Client{
		provider:        opts.Provider,
		mode:            opts.Mode,
		readTimeout:     opts.ReadTimeout,
		refreshInterval: opts.RefreshInterval,
		logger:          opts.Logger,
		fallbackLog:     fallbacklog.New(opts.Logger, opts.FallbackLogInterval),
		configs:         configs,
		changed:         make(chan struct{}, 1),
	}
	client.Reader = Reader{client: client, group: namespace}
	return client, nil
}

// Global returns a Reader for the configs shared by all applications.
func (c *Client) Global() Reader {
	return c.Scope(GlobalScope)
}

// Scope returns a Reader for the configs of a scope. If the scope is not in
// Options.Scopes, every read returns the fallback.
func (c *Client) Scope(name string) Reader {
	return Reader{client: c, group: Group{Kind: GroupScope, Name: name}}
}

// load reads all configs of a group into memory. Invalid configs are logged and
// left out. If it fails, the configs already in memory are kept.
func (c *Client) load(ctx context.Context, group Group) error {
	data, err := c.provider.GetAll(ctx, group)
	if err != nil {
		return fmt.Errorf("nexus: load %s %q: %w", group.Kind, group.Name, err)
	}

	configs := make(map[string]config.Config, len(data))
	for key, raw := range data {
		cfg, err := config.Parse(raw)
		if err != nil {
			c.logger.Warn("nexus: invalid config ignored",
				string(group.Kind), group.Name, "key", key, "error", err)
			continue
		}
		configs[key] = cfg
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.configs[group] = configs
	return nil
}

// find returns a config from memory or from the provider, depending on the
// mode.
func (c *Client) find(ctx context.Context, group Group, key string) (config.Config, error) {
	c.mu.RLock()
	configs, declared := c.configs[group]
	c.mu.RUnlock()
	if !declared {
		return config.Config{}, fallbacklog.ErrNotDeclared
	}

	if c.mode == ModeMemory {
		if configs == nil {
			return config.Config{}, fallbacklog.ErrNotLoaded
		}
		cfg, found := configs[key]
		if !found {
			return config.Config{}, fallbacklog.ErrNotFound
		}
		return cfg, nil
	}

	ctx, cancel := context.WithTimeout(ctx, c.readTimeout)
	defer cancel()
	data, found, err := c.provider.Get(ctx, group, key)
	if err != nil {
		return config.Config{}, fmt.Errorf("%w: %w", fallbacklog.ErrProvider, err)
	}
	if !found {
		return config.Config{}, fallbacklog.ErrNotFound
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return config.Config{}, fmt.Errorf("%w: %w", fallbacklog.ErrInvalid, err)
	}
	return cfg, nil
}
