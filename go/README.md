# Nexus for Go

Read remote configs in your Go backend, and change them without a new deploy.

```go
maxItems := client.GetInt(ctx, "max_items", 10)
```

If `max_items` exists, you get its current value. If it does not, or Redis is down, you get `10` and
a log telling why. A read never returns an error.

> **Status:** early release. The API may change before 1.0.0.

## Features

- **Fast reads:** configs are kept in memory, so a read does not access the network.
- **Updated on change:** a new value reaches the application without a restart.
- **Resilient:** if Redis goes down, the last known values are still used.
- **Typed:** booleans, integers, floats, strings, objects and arrays.
- **Easy to test:** a local provider replaces Redis in the tests of your application.

## Installation

Requires Go 1.27 or later.

```
go get github.com/lucasrochagit/nexus/go
```

## Quick start

Create a config in Redis. In practice this will be done by the dashboard:

```
redis-cli HSET "nexus:{checkout-api}:configs" max_items '{"type":"integer","value":50}'
```

Read it in the application:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	nexus "github.com/lucasrochagit/nexus/go"
	"github.com/lucasrochagit/nexus/go/redisprovider"
)

func main() {
	provider, err := redisprovider.NewFromURL("redis://localhost:6379")
	if err != nil {
		log.Fatal(err)
	}
	client, err := nexus.New(nexus.Options{
		Namespace: "checkout-api",
		Provider:  provider,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		log.Println("remote configs unavailable, using fallbacks:", err)
	}

	fmt.Println(client.GetInt(ctx, "max_items", 10)) // 50
}
```

If `Start` fails, it keeps trying in the background. You choose between stopping the application and
going on with the fallbacks, as above.

## Reading configs

Use the method named after the type of the config:

```go
client.GetBool(ctx, "new_checkout_flow", false)
client.GetInt(ctx, "max_items", 10)
client.GetFloat(ctx, "discount_rate", 0.1)
client.GetString(ctx, "log_level", "info")
client.GetObject(ctx, "limits", Limits{MaxItems: 10})     // object
client.GetObject(ctx, "payment_methods", []string{"pix"}) // array
```

The last argument is the **fallback**. Choose a value that is safe if the config is unavailable.

`GetObject` follows the rules of `encoding/json`: a field that is missing from the config becomes zero,
not the value it has in the fallback.

### Namespace and scopes

A **namespace** has the configs of one application. A **scope** has configs shared by several.

```go
client, err := nexus.New(nexus.Options{
	Namespace: "checkout-api",
	Scopes:    []string{"payments"}, // must be declared to be read
	Provider:  provider,
})

client.GetInt(ctx, "max_items", 10)                          // from checkout-api
client.Scope("payments").GetInt(ctx, "max_installments", 12) // from payments
client.Global().GetBool(ctx, "maintenance", false)           // from global, always available
```

A scope never overrides another: the code shows where each value comes from.

### Generic `Get`

`Get` reads a config of any type and converts it to the type of the fallback:

```go
client.Get(ctx, "max_items", int32(10)) // int32
```

Prefer the other methods, and be careful with this one:

- **The fallback decides the type.** In `client.Get(ctx, "discount_rate", 1)`, the type is `int`, so a
  config of `0.5` does not fit and the result is `1`. Write `1.0`, or use `GetFloat`.
- **Only the value is checked, not the config type.** `client.Get(ctx, "discount_rate", 0)` works while
  the value is `3.0` and starts returning the fallback when it changes to `3.5`. `GetInt` never accepts
  a `float` config, so the mistake shows up on the first read.

## When something goes wrong

| Situation | Result of the read |
|---|---|
| The config does not exist | Fallback |
| The config has another type or is invalid | Fallback |
| The scope was not declared | Fallback |
| Redis is down, and the configs were already loaded | Last known value |
| Redis has been down since the application started | Fallback |

Every fallback is logged with the reason. The same config failing for the same reason is logged at most
once per minute, and `skipped` tells how many times it happened since the last log:

```
level=WARN msg="nexus: using fallback" namespace=checkout-api key=max_items error="config not found" skipped=4
```

Use `client.Ready()` in the health check of the application: it reports whether the configs were loaded
at least once, and stays true if Redis goes down later.

## Modes

| | `ModeMemory` (default) | `ModeDirect` |
|---|---|---|
| Reads | From memory | From Redis, on every read |
| A change is seen | Shortly after it is notified | On the next read |
| Redis is down | Last known value | Fallback |

`ModeMemory` fits most applications. Use `ModeDirect` if you always need the current value and accept
the cost of a network access on each read.

## Options

| Option | Default | Description |
|---|---|---|
| `Namespace` | Required | The application that owns the configs |
| `Provider` | Required | Where the configs come from |
| `Scopes` | None | Other scopes that the application reads |
| `Mode` | `ModeMemory` | Where each read gets the value |
| `ReadTimeout` | 500ms | How long a read waits in `ModeDirect` |
| `RefreshInterval` | Off | Also loads all configs at this interval, in `ModeMemory` |
| `FallbackLogInterval` | 1 minute | Minimum time between repeated fallback logs |
| `LogAllFallbacks` | `false` | Logs every fallback, ignoring the interval |
| `Logger` | `slog.Default()` | Receives all logs of the library |

## Providers

### Redis

```go
// With the go-redis client that the application already has, and closes:
provider := redisprovider.New(rdb)

// Or with a URL. In this case, client.Close() closes the connection:
provider, err := redisprovider.NewFromURL("redis://localhost:6379")
```

- **Prefix:** the keys start with `nexus`. To use another prefix, set `provider.Prefix = "other"` before
  creating the client.
- **Changes:** the application is notified when whoever writes the config publishes a message, as the
  dashboard does:
  ```
  redis-cli PUBLISH "nexus:{checkout-api}:changed" 1
  ```
- **Manual changes:** to be notified of changes made directly in Redis, without the message, enable its
  keyspace notifications: `redis-cli CONFIG SET notify-keyspace-events Kgh`. With Redis Cluster, these
  changes may not be noticed.

### Local, for tests

Defines the configs in code, so the tests of your application do not need Redis:

```go
import "github.com/lucasrochagit/nexus/go/localprovider"

provider := localprovider.Provider{
	Namespace: map[string]any{"max_items": 50, "new_checkout_flow": true},
	Global:    map[string]any{"maintenance": false},
	Scopes:    map[string]map[string]any{"payments": {"max_installments": 6}},
}
```

### Your own

If your configs are somewhere else, you can write your own provider. It is any type with the methods
`Get` and `GetAll`. Two others are optional, and the library finds out by itself whether they exist:

| Method | Required | Purpose |
|---|---|---|
| `Get` | Yes | Reads one config. Used in `ModeDirect` |
| `GetAll` | Yes | Reads all configs of a namespace or scope. Used in `ModeMemory` |
| `Subscribe` | No | Notifies the library when something changes |
| `Close` | No | Closes what the provider has opened |

This example has all of them. It keeps the configs in PostgreSQL, using
[pgx](https://github.com/jackc/pgx):

```sql
CREATE TABLE configs (
    kind   text,  -- namespace or scope
    name   text,  -- such as checkout-api
    key    text,  -- such as max_items
    config jsonb, -- such as {"type": "integer", "value": 50}
    PRIMARY KEY (kind, name, key)
);
```

```go
type PostgresProvider struct {
	url  string
	pool *pgxpool.Pool
	stop context.CancelFunc // set by Subscribe
}

func NewPostgresProvider(url string) (*PostgresProvider, error) {
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		return nil, err
	}
	return &PostgresProvider{url: url, pool: pool}, nil
}

// Get returns false, and not an error, if the config does not exist.
func (p *PostgresProvider) Get(ctx context.Context, group nexus.Group, key string) ([]byte, bool, error) {
	var config []byte
	err := p.pool.QueryRow(ctx,
		"SELECT config FROM configs WHERE kind = $1 AND name = $2 AND key = $3",
		group.Kind, group.Name, key).Scan(&config)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	return config, err == nil, err
}

// GetAll returns the configs by key. If there are none, the map is empty.
func (p *PostgresProvider) GetAll(ctx context.Context, group nexus.Group) (map[string][]byte, error) {
	rows, err := p.pool.Query(ctx,
		"SELECT key, config FROM configs WHERE kind = $1 AND name = $2",
		group.Kind, group.Name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	configs := make(map[string][]byte)
	for rows.Next() {
		var key string
		var config []byte
		if err := rows.Scan(&key, &config); err != nil {
			return nil, err
		}
		configs[key] = config
	}
	return configs, rows.Err()
}

// Subscribe starts listening in the background and returns.
func (p *PostgresProvider) Subscribe(_ context.Context, _ []nexus.Group, onChange func()) error {
	ctx, stop := context.WithCancel(context.Background())
	p.stop = stop
	go func() {
		for ctx.Err() == nil {
			p.listen(ctx, onChange) // returns if the connection is lost
			time.Sleep(time.Second)
		}
	}()
	return nil
}

func (p *PostgresProvider) listen(ctx context.Context, onChange func()) error {
	conn, err := pgx.Connect(ctx, p.url)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, "LISTEN configs_changed"); err != nil {
		return err
	}

	onChange() // something may have changed while it was not listening
	for {
		if _, err := conn.WaitForNotification(ctx); err != nil {
			return err
		}
		onChange()
	}
}

// Close is called by client.Close().
func (p *PostgresProvider) Close() error {
	if p.stop != nil {
		p.stop()
	}
	p.pool.Close()
	return nil
}
```

To use it, pass it in the options, like any other provider:

```go
provider, err := NewPostgresProvider("postgres://user:password@localhost:5432/mydb")
if err != nil {
	log.Fatal(err)
}
client, err := nexus.New(nexus.Options{
	Namespace: "checkout-api",
	Provider:  provider,
})
```

Whoever changes a config notifies the applications:

```sql
UPDATE configs SET config = '{"type": "integer", "value": 80}'
WHERE kind = 'namespace' AND name = 'checkout-api' AND key = 'max_items';

NOTIFY configs_changed;
```

When writing yours:

- **Return each config as JSON**, with its type and value. The library validates it, logs the problems and
  applies the fallback.
- **Tell "does not exist" from "failed".** Return an error only if the source could not be read. In
  `ModeMemory`, an error keeps the last known values, while an empty result removes them.
- **Call `onChange` after reconnecting too**, because changes may have been missed. There is no need to
  tell what changed: the library loads everything again.
- **Make it safe for concurrent use.** Several requests can call `Get` at the same time.

If your source cannot notify changes, leave `Subscribe` out and set `RefreshInterval`, so that the configs
are loaded again from time to time.

## Learn more

- [How the library works](../docs/GO.md): what happens inside, step by step
  ([em português](../docs/GO.pt-BR.md)).
- [Specification](../docs/SPEC.md): how the configs are stored in Redis.
- [Design decisions](../docs/DESIGN.md): what was decided, and why.
