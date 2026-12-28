# Nexus: design decisions of the libraries

> Status: **draft (v0)**, updated on 2026-12-28.
> It applies to the Go and TypeScript libraries. The storage contract (keys, JSON format, write
> protocol) is in [`SPEC.md`](SPEC.md). This document records **what** was decided and **why**.

## Goal

Libraries that deliver remote configs (booleans, integers, floats, strings, objects and JSON arrays) to
backend applications, read from Redis or from a provider given by the user.

**Out of scope for v1:** writing configs (done by the dashboard), access control, secrets, inheritance
between scopes, the concept of environment, rules per user and use in the browser.

## Overview

```
          dashboard (future)                        application
                │ writes and notifies (SPEC.md §5)       │ get(key, fallback)
                ▼                                        ▼
   ┌───────────── Redis ─────────────┐          ┌─────── library ───────┐
   │ nexus:{app}:configs      (Hash) │          │ memory, direct modes  │
   │ nexus:{app}:changed   (channel) │◄─────────│ validation, logs,     │
   │ nexus:scope:{x}:configs  (Hash) │ provider │ fallbacks             │
   │ nexus:scope:{x}:changed (chan.) │          │                       │
   └─────────────────────────────────┘          └───────────────────────┘
```

## Usage example

```go
rc, err := nexus.New(nexus.Options{
    Namespace: "checkout-api",
    Scopes:    []string{"payments"}, // "global" does not need to be declared
    Provider:  redisprovider.New(rdb),
})
if err != nil {
    log.Fatal(err) // invalid options: a programming error
}
if err := rc.Start(ctx); err != nil {
    slog.Warn("remote configs unavailable, using fallbacks", "err", err) // or Fatal: the application decides
}
defer rc.Close()

rc.GetBool(ctx, "new_checkout_flow", false)
rc.Global().GetBool(ctx, "maintenance", false)
rc.Scope("payments").GetInt(ctx, "timeout_ms", 3000)
```

```ts
const rc = new Nexus({
  namespace: "checkout-api",
  scopes: ["payments"], // "global" does not need to be declared
  provider: new RedisProvider({ client: redis }),
});
await rc.start({ timeoutMs: 5000 });

await rc.getBool("new_checkout_flow", false);
await rc.global.getBool("maintenance", false);
await rc.scope("payments").getInt("timeout_ms", 3000);

await rc.close();
```

## Decisions

### D1. Two read modes, with `memory` as the default

The mode is set on creation and is optional.

| | `memory` (default) | `direct` |
|---|---|---|
| Read | From memory | A trip to the provider on every read |
| Value changed | Loads the configs again when notified | Seen on the next read |
| Redis is down | Uses the last known value | Log + fallback |
| `start` | Loads the groups and starts listening for changes | Tests the connection |

**Why:** `memory` is fast and survives outages. `direct` is for those who always want the current value
and accept the network cost and the dependency on Redis on every read.

### D2. Same signature in both modes

Every read uses `await` in TypeScript and takes a `ctx` in Go, even in `memory`.

**Why:** switching modes changes only the setup, not the code that reads.

### D3. A read never fails: log + fallback

A read does not throw or return an `error`. Whenever the config cannot be delivered, the library logs the
reason and returns the fallback.

| Situation | Result |
|---|---|
| Key not found | Log + fallback |
| Type other than the requested one, or error parsing the value | Log + fallback |
| Scope not declared | Log + fallback |
| Read before the first load (`memory`) | Log + fallback |
| Provider unreachable in `direct` | Log + fallback |
| Provider unreachable in `memory`, already loaded | Last known value; the failure is logged |

The fallback is given on each call. Using different fallbacks for the same key is up to the application.

### D4. Read-only libraries

Only the dashboard writes. The format in Redis is a contract between systems, documented in `SPEC.md`.

**Why:** applications that consume configs must not be able to change them in production.

### D5. Namespace, global scope and declared scopes

| The application can read | The application cannot read |
|---|---|
| The configs of its own namespace | Those of another application's namespace |
| Those of the global scope, without declaring it | Those of scopes that were not declared |
| Those of the scopes declared on creation | |

- The namespace is required.
- The global scope has a shortcut: `rc.Global()` in Go, `rc.global` in TypeScript.
- **No inheritance**: a scope does not override another, and the code shows where each value comes from.
- Scopes must be declared in both modes, so that switching modes does not change the behavior.
- Namespaces and scopes have different keys in Redis; declaring the name of another application in
  `scopes` does not give access to its configs.
- This is organization, not security (`SPEC.md` §6.3).

### D6. One Hash per group, with a prefix that is always present

The name of the prefix can be changed (default `nexus`), but it cannot be turned off.

**Why:** `HGETALL` loads the whole group atomically; one key per config would require `SCAN`. The prefix
avoids collisions and, with a Hash, appears only in the name of the group.

### D7. Updates in `memory` mode

| Provider has `subscribe` | Periodic refresh | Result |
|---|---|---|
| Yes | Off | Updates when notified and when reconnecting (default with Redis) |
| Yes | On | The same, with the refresh as an extra guarantee |
| No | On | Updates at each interval |
| No | Off | Loads only in `start`; logs a warning |

- The periodic refresh is **off** by default, to avoid queries that the application does not want. It is
  turned on by setting `RefreshInterval` (Go) or `refreshIntervalMs` (TypeScript).
- A notification loads **all** groups of the application again, not only the one that changed. There are
  few per application, and this way the library does not have to track which ones are pending.
- Notifications that arrive during a load become **a single** extra load, made when it ends.
- Each group is replaced as a whole: a read never sees half of a group.
- **No version counter.** The previous design used a `:version` key to decide whether to load again.
  Notifications play this role, and writing becomes simpler.

### D8. Load failures

The last valid values are always kept.

The library logs the error and tries again every 10 seconds, even with the periodic refresh off. This
applies to any error, including a wrong password.

**Why:** telling temporary failures from permanent ones would force whoever creates a provider to
classify each error. One attempt every 10 seconds is cheap, and the application recovers by itself when
the problem is fixed.

An invalid config and a group that does not exist are not load failures (`SPEC.md` §7).

### D9. Two-step startup

- Creation only validates the options, without accessing the network.
- `start` subscribes to the notifications and makes the first load. If either fails, it returns the
  error, and the application decides whether to stop or to go on with the fallbacks. If it goes on, the
  library keeps trying in the background, as in D8.
- `close` stops the updates and closes only what the library has opened.
- `Ready()` (Go) or `ready` (TypeScript) tells whether the first load has succeeded, in `start` or in a
  later attempt. It is meant for the health check of the application. Once true, it does not go back to
  false if Redis goes down.

### D10. Provider contract

| Method | Required | Purpose |
|---|---|---|
| `get(group, key)` | Yes | Get one config (`direct`) |
| `getAll(group)` | Yes | Load a group (`memory`) |
| `subscribe(groups, onChange)` | No | Notify that some config has changed |
| `close()` | No | Close what the provider has opened |

```go
type Provider interface {
    Get(ctx context.Context, group Group, key string) (data []byte, found bool, err error)
    GetAll(ctx context.Context, group Group) (map[string][]byte, error)
}

// Optional, detected by the library.
type Subscriber interface {
    Subscribe(ctx context.Context, groups []Group, onChange func()) error
}
// io.Closer
```

```ts
type Group = { kind: "namespace" | "scope"; name: string };

interface Provider {
  get(group: Group, key: string): Promise<string | undefined>;
  getAll(group: Group): Promise<Record<string, string>>;
  subscribe?(groups: Group[], onChange: () => void): Promise<void>;
  close?(): Promise<void>;
}
```

`kind` tells the namespace of an application from a scope. Both can have the same name and hold different
configs, so the name alone is not enough.

Rules for whoever creates a provider:

1. **Tell "does not exist" from "failed".** Otherwise, an outage would look like the removal of configs.
2. **Only transport.** It returns the JSON of the config (`SPEC.md` §4) as text; the library validates
   it, writes the logs and applies the fallback.
3. **Notify only that something has changed.** The library fetches the values. Repeated or out-of-order
   notifications cause no problem.
4. **Notify when reconnecting**, because notifications may have been missed.

`subscribe` starts listening and returns; it listens until `close`. In Go, `ctx` limits only the
subscription.

### D11. Redis provider

- It accepts an **existing client** or a **URL**. Whoever creates the connection closes it.
- It listens to the `:changed` channel and to keyspace notifications (`SPEC.md` §6.1). Both may notify
  the same change, and the worst case is loading twice, with the same result. There is no option to
  choose one of them, because choosing keyspace notifications while they are off in the server would
  leave the application without updates.
- In Go, it uses `go-redis` and lives in the `redisprovider` package, in the same module as the core. The
  library has a single `go.mod` and a single version. The core does not import `go-redis`: it is not
  included in the binary of those who do not use the Redis provider, although it appears among the
  dependencies of the module.
- In TypeScript, it uses `node-redis`. `ioredis` may come later as another provider. The subscription
  needs a dedicated connection, which the provider opens and closes.

### D12. Local provider

Delivers values defined in code, to test an application without Redis:

```go
localprovider.Provider{
    Namespace: map[string]any{"new_checkout_flow": true},
    Global:    map[string]any{"maintenance": false},
    Scopes:    map[string]map[string]any{"payments": {"max_amount": 500}},
}
```

```ts
new LocalProvider({
  namespace: { new_checkout_flow: true },
  global: { maintenance: false },
  scopes: { payments: { max_amount: 500 } },
});
```

The type of the config comes from the value. In Go, `500` is an `integer` and `500.0` is a `float`.

### D13. Reads by type

`getBool`, `getInt`, `getFloat`, `getString` and `getObject`.

- `getInt` only accepts `integer`. `getFloat` accepts `float` and `integer`.
- `getObject` accepts `object` and `array`.
- In Go, `GetObject` is a generic method, which requires Go 1.27 or later:
  `client.GetObject(ctx, "limits", Limits{})`. The JSON is decoded on every call, so that changing the
  result does not affect the memory.
- Go also has a generic `Get`, which converts any config to the type of the fallback. It does not check
  the type of the config, only whether the value fits. Using it is up to the application, and the
  precautions are in the [`README.md` of the library](../go/README.md). TypeScript has no equivalent,
  because types do not exist at runtime.
- In TypeScript, objects are **frozen** when loaded, for the same reason.
- There is no validator in v1: registering the object in the right format is up to whoever uses it.
- Integers beyond 2^53−1 do not work in TypeScript (`SPEC.md` §4.2).

### D14. Timeout in `direct` mode

`ReadTimeout` (Go) or `readTimeoutMs` (TypeScript) limits how long a read waits for the provider. The
default is 500 ms. If the time runs out: log + fallback.

### D15. Logs

- A repeated log of the same key and reason is written at most once per interval, with the number of
  repetitions. The default is 1 minute. To log all of them, use `LogAllFallbacks: true` in Go and
  `logAllFallbacks: true` in TypeScript.
- The option is `FallbackLogInterval: time.Minute` in Go and `fallbackLogIntervalMs: 60_000` in
  TypeScript.
- In Go, the logger is a `*slog.Logger`; if omitted, `slog.Default()`.

**Why:** a missing key in a busy route would generate hundreds of logs per second.

### D16. Organization of the Go library

- The root of `go/` has only what users of the library see as `nexus`.
- What is internal lives in `internal/`, one package per subject, and can change without breaking anyone.
- Each provider has its own package: `localprovider` and `redisprovider`.

**Why:** it is the most common organization among Go libraries. The directory defines the import, so the
root is the public API.

### D17. Monorepo

Specification, test cases, libraries and dashboard live in the `nexus` repository.

**Why:** a change in the contract and in the libraries goes in the same PR. Separate repositories would
only pay off with separate teams.

## Future work

- **`onChange` (Go and TypeScript):** notify the application when a config changes, for values that are
  read only once (log level, pool size). Only in `memory` mode. In Go, the function would run in another
  goroutine and would have to be safe for concurrent use.
- **Validator in `getObject` (TypeScript):** optional third parameter, compatible with the Standard
  Schema interface.
- **Rules per user**, city or percentage.
- **Metrics (`OnEvent`):** hook called on every load, failure and fallback, to connect the library to
  Prometheus or OpenTelemetry.
- **`Lookup`:** read a config with its metadata, such as `last_modified_at`.
- **File provider** for local development.
- **Keyspace notifications in Redis Cluster.**

All of them can be added without breaking the API.

## Open questions

None at the moment.
