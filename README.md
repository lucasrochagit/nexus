# Nexus

A simple and lightweight way to create and manage remote configurations for your applications.
Nexus centralizes application settings in Redis and makes them available to Go and Node.js
backends.

> Status: early stage. The Go library can already be used, but its API may change before 1.0.0. The
> TypeScript library and the dashboard are planned.

## Repository layout

| Path | Contents |
|---|---|
| [`docs/`](docs) | Storage specification and design decisions |
| [`testdata/`](testdata) | Test cases shared by the libraries |
| [`go/`](go) | Go library (`github.com/lucasrochagit/nexus/go`) |
| `typescript/` | TypeScript library for Node.js (planned) |
| `dashboard/` | Flutter dashboard to manage the configs (planned) |

## Documentation

- [`docs/SPEC.md`](docs/SPEC.md) — storage format and write protocol (the contract any writer must follow).
- [`docs/DESIGN.md`](docs/DESIGN.md) — design decisions and their rationale.
- [`go/README.md`](go/README.md) — how to use the Go library.
- [`docs/GO.md`](docs/GO.md) — how the Go library works inside, step by step
  ([em português](docs/GO.pt-BR.md)).
- [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) — commits, branches, versioning and tests.

## Best practices for creating remote configs

These are recommendations for whoever registers remote configs. The library does not enforce them.

- **Put the unit in the name of numeric values.** There is no `duration` type: a timeout is an
  `integer` or `float`, and nothing in the value says whether it means milliseconds or seconds.
  Prefer `timeout_ms`, `cache_ttl_s`, `max_upload_mb` over `timeout`, `cache_ttl`, `max_upload`.
- **Choose fallbacks that are safe.** Every `Get*` call takes a fallback, which is used when the
  config is missing, has the wrong type, or has not loaded yet. The fallback should be the value
  that does the least harm if the remote value is unavailable (for example, a new feature
  defaults to off).
- **Never store secrets.** Any application with access to the Redis instance can read every
  scope. Tokens, passwords, and API keys belong in a secret manager.
- **Group values that must change together in one `object`.** Separate configs are reloaded
  together within a scope, but an `object` makes it explicit that the values belong together and
  are edited as one.
- **Follow the naming rules.** Scope and config names must match `^[a-z0-9_-]+$`
  (see [`docs/SPEC.md`](docs/SPEC.md) §2).
- **Mind the JavaScript integer limit.** The TypeScript library cannot read an `integer` beyond
  ±9,007,199,254,740,991 (2^53 − 1) and uses the fallback instead. Inside an `object` or `array`,
  larger numbers are silently rounded. Store large IDs as `string`
  (see [`docs/SPEC.md`](docs/SPEC.md) §4.2).
- **Remove configs that are no longer read.** Once no application reads a config, delete it, so
  that the dashboard only shows what is still in use.
