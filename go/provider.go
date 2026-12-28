package nexus

import "context"

// GroupKind tells whether a group is the namespace of an application or a
// scope. A namespace and a scope can have the same name, such as "payments",
// and hold different configs, so the name alone does not identify a group.
type GroupKind string

const (
	// GroupNamespace holds the configs of a single application.
	GroupNamespace GroupKind = "namespace"

	// GroupScope holds configs shared by applications.
	GroupScope GroupKind = "scope"
)

// globalScope is the name of the scope shared by all applications.
const globalScope = "global"

// Group identifies a set of configs that are stored together. The global
// configs are the scope named "global".
type Group struct {
	Kind GroupKind
	Name string
}

// Provider reads configs from a source, such as Redis.
//
// Each config is returned as JSON text with its type and value, such as
// {"type": "integer", "value": 3000}. The type is boolean, integer, float,
// string, object or array. Providers do not need to validate it.
//
// Methods must be safe for concurrent use.
type Provider interface {
	// Get returns a single config. found is false if it does not exist, and err
	// is only for failures to reach or read the source.
	Get(ctx context.Context, group Group, key string) (data []byte, found bool, err error)

	// GetAll returns all configs of a group by name. A group that does not
	// exist is empty, not an error.
	GetAll(ctx context.Context, group Group) (map[string][]byte, error)
}

// Subscriber is implemented by providers that can tell when a config changes.
type Subscriber interface {
	// Subscribe starts listening for changes in groups and returns. ctx limits
	// only the subscription; the provider listens until it is closed. It calls
	// onChange when a config changes and after reconnecting to the source,
	// because changes may have been missed.
	Subscribe(ctx context.Context, groups []Group, onChange func()) error
}
