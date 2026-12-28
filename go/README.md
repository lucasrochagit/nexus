# Nexus for Go

Go library to read remote configs. When a config cannot be read, it logs the reason and returns the
fallback given by the application.

> Status: under development. No version has been released yet. Requires Go 1.27 or later.

## Getting started

```go
client, err := nexus.New(nexus.Options{
	Namespace: "checkout-api",       // the application's own configs
	Scopes:    []string{"payments"}, // other scopes it reads
	Provider:  redisprovider.New(rdb),
})
if err != nil {
	log.Fatal(err) // invalid options
}
defer client.Close()

ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()
if err := client.Start(ctx); err != nil {
	slog.Warn("remote configs unavailable, using fallbacks", "error", err)
}

client.GetBool(ctx, "new_checkout_flow", false)               // namespace
client.Global().GetBool(ctx, "maintenance", false)            // global scope
client.Scope("payments").GetInt(ctx, "max_installments", 12)  // declared scope
```

If `Start` fails, it keeps trying in the background, so the application chooses between stopping and
going on with the fallbacks. `client.Ready()` reports whether the first load has succeeded, which is
useful for health checks.

## Providers

### Redis

```go
import "github.com/lucasrochagit/nexus/go/redisprovider"

// With a go-redis client that the application already has, and closes:
provider := redisprovider.New(rdb)

// Or with a URL. In this case, client.Close() closes the connection:
provider, err := redisprovider.NewFromURL("redis://localhost:6379")
```

The Redis keys start with `nexus`. To use another prefix, set `provider.Prefix = "other"` before
creating the client.

Changes arrive when whoever writes the configs publishes a message, as the dashboard does. To also
receive changes made directly in Redis, enable its keyspace notifications
(`notify-keyspace-events Kgh`). With Redis Cluster, these changes may not be noticed.

### Local

To test an application without Redis, use a provider with values defined in code:

```go
import "github.com/lucasrochagit/nexus/go/localprovider"

provider := localprovider.Provider{
	Namespace: map[string]any{"new_checkout_flow": true},
	Global:    map[string]any{"maintenance": false},
	Scopes:    map[string]map[string]any{"payments": {"max_installments": 6}},
}
```

## Modes

| | `ModeMemory` (default) | `ModeDirect` |
|---|---|---|
| Reads | From memory | From the provider, on every read |
| Changes | Arrive when the provider notifies them | Seen on the next read |
| Provider unavailable | Uses the last loaded values | Uses the fallback |

In `ModeMemory`, set `RefreshInterval` to also load all configs periodically. It is off by default,
but without it a provider that does not notify changes is only read in `Start`.

## Reading configs

Prefer the method named after the config type:

```go
client.GetBool(ctx, "new_checkout_flow", false)
client.GetInt(ctx, "max_items", 10)
client.GetFloat(ctx, "discount_rate", 0.1)
client.GetString(ctx, "log_level", "info")
client.GetObject(ctx, "limits", Limits{MaxItems: 10})
```

There is also a generic `Get`, which reads any config and converts it to the type of the fallback:

```go
client.Get(ctx, "max_items", int32(10)) // int32
```

It is up to the application to use it with care:

- **The fallback decides the type.** In `client.Get(ctx, "discount_rate", 1)`, the type is `int`, so a
  config of `0.5` does not fit and the result is `1`. Write `1.0`, or use `GetFloat`.
- **The config type is not checked, only whether the value fits.** `client.Get(ctx, "discount_rate", 0)`
  works while the value is `3.0` and starts returning the fallback when it changes to `3.5`. `GetInt`
  never accepts a `float` config, so the mistake shows up on the first read.
- **It is specific to Go.** The TypeScript library has only the methods named after the types.

As with the other methods, the log tells why the fallback was used.
