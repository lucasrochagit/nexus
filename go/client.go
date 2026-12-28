// Package nexus reads remote configs and always has a value to return: when a
// config cannot be read, it logs the reason and returns the fallback given by
// the application.
package nexus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"
)

// Mode defines where configs are read from.
type Mode int

const (
	// ModeMemory loads the configs into memory and reads them from there. If the
	// provider fails, the last loaded values are still used.
	ModeMemory Mode = iota

	// ModeDirect asks the provider for the config on every read.
	ModeDirect
)

const (
	defaultReadTimeout         = 500 * time.Millisecond
	defaultFallbackLogInterval = time.Minute
)

// Options configures a Client. Namespace and Provider are required.
type Options struct {
	// Namespace identifies the application that owns the configs.
	Namespace string

	// Scopes lists the scopes that the application reads besides its own
	// namespace. The global scope is always available.
	Scopes []string

	// Provider is where the configs come from.
	Provider Provider

	// Mode is ModeMemory by default.
	Mode Mode

	// ReadTimeout limits how long a read waits for the provider in ModeDirect.
	// It is 500ms by default.
	ReadTimeout time.Duration

	// FallbackLogInterval is the minimum time between logs of the same config
	// returning its fallback for the same reason. It is one minute by default.
	FallbackLogInterval time.Duration

	// LogAllFallbacks logs every fallback, ignoring FallbackLogInterval.
	LogAllFallbacks bool

	// Logger is slog.Default() by default.
	Logger *slog.Logger
}

// Client reads the configs of an application. Its Get methods read from the
// application's namespace. It is safe for concurrent use.
type Client struct {
	Reader

	provider    Provider
	mode        Mode
	readTimeout time.Duration
	logger      *slog.Logger
	fallbackLog *fallbackLog

	// groups has an entry for each group that the application can read. The
	// pointer is nil until the group is loaded into memory.
	groups map[Group]*atomic.Pointer[map[string]config]
}

// New validates opts and returns a Client. It does not access the provider.
func New(opts Options) (*Client, error) {
	if !validName(opts.Namespace) {
		return nil, fmt.Errorf("nexus: invalid namespace %q", opts.Namespace)
	}
	if opts.Provider == nil {
		return nil, errors.New("nexus: provider is required")
	}
	if opts.Mode != ModeMemory && opts.Mode != ModeDirect {
		return nil, fmt.Errorf("nexus: invalid mode %d", opts.Mode)
	}
	if opts.ReadTimeout < 0 {
		return nil, errors.New("nexus: read timeout cannot be negative")
	}
	if opts.FallbackLogInterval < 0 {
		return nil, errors.New("nexus: fallback log interval cannot be negative")
	}
	if opts.ReadTimeout == 0 {
		opts.ReadTimeout = defaultReadTimeout
	}
	if opts.FallbackLogInterval == 0 {
		opts.FallbackLogInterval = defaultFallbackLogInterval
	}
	if opts.LogAllFallbacks {
		opts.FallbackLogInterval = 0
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}

	namespace := Group{Kind: GroupNamespace, Name: opts.Namespace}
	groups := map[Group]*atomic.Pointer[map[string]config]{
		namespace:                             {},
		{Kind: GroupScope, Name: globalScope}: {},
	}
	for _, scope := range opts.Scopes {
		if !validName(scope) {
			return nil, fmt.Errorf("nexus: invalid scope %q", scope)
		}
		groups[Group{Kind: GroupScope, Name: scope}] = &atomic.Pointer[map[string]config]{}
	}

	client := &Client{
		provider:    opts.Provider,
		mode:        opts.Mode,
		readTimeout: opts.ReadTimeout,
		logger:      opts.Logger,
		fallbackLog: newFallbackLog(opts.Logger, opts.FallbackLogInterval),
		groups:      groups,
	}
	client.Reader = Reader{client: client, group: namespace}
	return client, nil
}

// Global returns a Reader for the configs shared by all applications.
func (c *Client) Global() Reader {
	return c.Scope(globalScope)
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

	configs := make(map[string]config, len(data))
	for key, raw := range data {
		cfg, err := parseConfig(raw)
		if err != nil {
			c.logger.Warn("nexus: invalid config ignored",
				string(group.Kind), group.Name, "key", key, "error", err)
			continue
		}
		configs[key] = cfg
	}
	c.groups[group].Store(&configs)
	return nil
}

// find returns a config from memory or from the provider, depending on the
// mode.
func (c *Client) find(ctx context.Context, group Group, key string) (config, error) {
	loaded, declared := c.groups[group]
	if !declared {
		return config{}, errNotDeclared
	}

	if c.mode == ModeMemory {
		configs := loaded.Load()
		if configs == nil {
			return config{}, errNotLoaded
		}
		cfg, found := (*configs)[key]
		if !found {
			return config{}, errNotFound
		}
		return cfg, nil
	}

	ctx, cancel := context.WithTimeout(ctx, c.readTimeout)
	defer cancel()
	data, found, err := c.provider.Get(ctx, group, key)
	if err != nil {
		return config{}, fmt.Errorf("%w: %w", errProvider, err)
	}
	if !found {
		return config{}, errNotFound
	}
	cfg, err := parseConfig(data)
	if err != nil {
		return config{}, fmt.Errorf("%w: %w", errInvalid, err)
	}
	return cfg, nil
}
