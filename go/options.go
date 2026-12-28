package nexus

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/lucasrochagit/nexus/go/internal/config"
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

	// RefreshInterval makes ModeMemory load all configs again at this interval,
	// besides when the provider notifies a change. It is off by default.
	RefreshInterval time.Duration

	// FallbackLogInterval is the minimum time between logs of the same config
	// returning its fallback for the same reason. It is one minute by default.
	FallbackLogInterval time.Duration

	// LogAllFallbacks logs every fallback, ignoring FallbackLogInterval.
	LogAllFallbacks bool

	// Logger is slog.Default() by default.
	Logger *slog.Logger
}

func (o *Options) validate() error {
	if !config.ValidName(o.Namespace) {
		return fmt.Errorf("nexus: invalid namespace %q", o.Namespace)
	}
	for _, scope := range o.Scopes {
		if !config.ValidName(scope) {
			return fmt.Errorf("nexus: invalid scope %q", scope)
		}
	}
	if o.Provider == nil {
		return errors.New("nexus: provider is required")
	}
	if o.Mode != ModeMemory && o.Mode != ModeDirect {
		return fmt.Errorf("nexus: invalid mode %d", o.Mode)
	}
	if o.ReadTimeout < 0 {
		return errors.New("nexus: read timeout cannot be negative")
	}
	if o.RefreshInterval < 0 {
		return errors.New("nexus: refresh interval cannot be negative")
	}
	if o.FallbackLogInterval < 0 {
		return errors.New("nexus: fallback log interval cannot be negative")
	}
	return nil
}

func (o *Options) setDefaults() {
	if o.ReadTimeout == 0 {
		o.ReadTimeout = defaultReadTimeout
	}
	if o.FallbackLogInterval == 0 {
		o.FallbackLogInterval = defaultFallbackLogInterval
	}
	if o.LogAllFallbacks {
		o.FallbackLogInterval = 0
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
}
