# Nexus: storage format specification

> Status: **draft (v0)**, updated on 2026-12-28. This document is the contract between those who
> **read** the remote configs (the Go and TypeScript libraries) and those who **write** them (the
> dashboard, to be built). Any system that writes configs to Redis must follow this specification.
> Otherwise, applications may not notice a change, or may discard the config as invalid.

The words **MUST**, **MUST NOT**, **SHOULD** and **MAY** are used as defined in RFC 2119.

## 1. Concepts

| Term | Meaning |
|---|---|
| **config** | A remote value identified by a key (e.g. `new_checkout_flow`). |
| **namespace** | The configs that belong to one application (e.g. `checkout-api`). |
| **scope** | A set of configs shared by subject (e.g. `payments`). |
| **global scope** | The scope named `global`, with configs common to all applications. |
| **group** | A namespace or a scope. It is the unit of storage and of change notification. |
| **prefix** | Prefix of all Nexus keys. Default: `nexus`. |

A namespace and a scope MAY have the same name: they are different groups, with different keys.

Each environment (staging, production…) uses its **own Redis instance**. The format has no concept of
environment.

## 2. Naming rules

- Names of **namespaces**, **scopes** and **configs** MUST match `^[a-z0-9_-]+$`.
- In particular, `:`, `{` and `}` are forbidden, because they are part of the structure of the keys.
- The **prefix** MUST match `^[a-z0-9_-]+$`. It is always present, and readers and writers MUST use the
  same one.

## 3. Redis keys

The braces `{` `}` are **literal**: they are Redis Cluster *hash tags* and keep the names of a group in
the same slot (they have no effect in standalone Redis).

| Name | Redis type | Contents |
|---|---|---|
| `<prefix>:{<namespace>}:configs` | Hash | configs of an application |
| `<prefix>:{<namespace>}:changed` | Pub/Sub channel | change notification of the namespace |
| `<prefix>:scope:{<scope>}:configs` | Hash | configs of a scope |
| `<prefix>:scope:{<scope>}:changed` | Pub/Sub channel | change notification of the scope |

In each Hash, the field is the name of the config and the value is a JSON (section 4).

Example with the default prefix:

```
nexus:{checkout-api}:configs
nexus:{checkout-api}:changed
nexus:scope:{global}:configs
nexus:scope:{global}:changed
nexus:scope:{payments}:configs
nexus:scope:{payments}:changed
```

## 4. Config format

Each value of the Hash MUST be a JSON object (UTF-8) with these fields:

```json
{
  "type": "boolean",
  "value": false,
  "last_modified_at": "2026-12-27T18:09:00Z"
}
```

| Field | Required | Description |
|---|---|---|
| `type` | yes | One of `boolean`, `integer`, `float`, `string`, `object`, `array`. |
| `value` | yes | The value, which MUST be compatible with `type` (table below). |
| `last_modified_at` | no | Time of the last change, in RFC 3339, in UTC (`Z` suffix). **Informative only**. |

Readers MUST ignore unknown fields, so that the format can evolve.

The dashboard MUST fill in `last_modified_at`. Readers MUST NOT discard a config because this field is
missing or invalid: this way, a manual change without the date still works.

Compatibility between `type` and `value`:

| `type` | Accepted `value` |
|---|---|
| `boolean` | `true` or `false` |
| `integer` | JSON number without a decimal part or exponent, in the `int64` range (see also section 4.2) |
| `float` | finite JSON number |
| `string` | JSON string |
| `object` | JSON object (`{...}`) |
| `array` | JSON array (`[...]`) |

Writers MUST write an `integer` without a decimal part or exponent: `3000`, not `3000.0` or `3e3`. Go
discards those other forms. TypeScript accepts them, because JavaScript cannot tell them apart after
`JSON.parse`.

### 4.1 Validation examples

Cases that readers use as reference. They are in
[`testdata/configs.json`](../testdata/configs.json), along with more specific ones, and every library
runs them as tests. Writers SHOULD reject everything that readers would discard. In the examples, `"…"`
stands for a valid `last_modified_at`.

| Config | Result | Reason |
|---|---|---|
| `{"type":"boolean","value":true,"last_modified_at":"2026-12-27T18:09:00Z"}` | valid | |
| `{"type":"boolean","value":"true","last_modified_at":"…"}` | invalid | a string is not a `boolean` |
| `{"type":"integer","value":3000,"last_modified_at":"…"}` | valid | |
| `{"type":"integer","value":3000.0,"last_modified_at":"…"}` | invalid in Go, accepted in TypeScript | has a decimal part |
| `{"type":"integer","value":1e3,"last_modified_at":"…"}` | invalid in Go, accepted in TypeScript | has an exponent |
| `{"type":"integer","value":3000.5,"last_modified_at":"…"}` | invalid | has a fractional part |
| `{"type":"integer","value":9007199254740993,"last_modified_at":"…"}` | valid in Go, invalid in TypeScript | above the limit of section 4.2 |
| `{"type":"integer","value":9223372036854775808,"last_modified_at":"…"}` | invalid | out of the `int64` range |
| `{"type":"float","value":0.05,"last_modified_at":"…"}` | valid | |
| `{"type":"float","value":3,"last_modified_at":"…"}` | valid | an integer is a finite number |
| `{"type":"string","value":"","last_modified_at":"…"}` | valid | an empty string is allowed |
| `{"type":"string","value":null,"last_modified_at":"…"}` | invalid | `null` is not accepted for any type |
| `{"type":"object","value":{"max_items":10},"last_modified_at":"…"}` | valid | |
| `{"type":"object","value":[1,2],"last_modified_at":"…"}` | invalid | an array is not an `object` |
| `{"type":"array","value":["pix","card"],"last_modified_at":"…"}` | valid | |
| `{"type":"array","value":{},"last_modified_at":"…"}` | invalid | an object is not an `array` |
| `{"type":"duration","value":30,"last_modified_at":"…"}` | invalid | unknown `type` |
| `{"type":"boolean","value":true}` | valid | `last_modified_at` is optional |
| `{"type":"boolean","value":true,"last_modified_at":"27/12/2026"}` | valid | a date in another format is ignored |
| `{"type":"boolean","value":true,"last_modified_at":"…","owner":"team-x"}` | valid | unknown fields are ignored |
| `{"type":"boolean","value":tru` | invalid | malformed JSON |

### 4.2 Integer limit in JavaScript

The JavaScript `number` only represents integers without loss between −(2^53−1) and 2^53−1
(±9,007,199,254,740,991).

- In Go, `integer` accepts the whole `int64` range.
- In TypeScript, an `integer` beyond the limit is treated as an invalid config: log + fallback.
- Inside an `object` or `array`, `JSON.parse` rounds numbers beyond the limit **without warning**.
- The dashboard SHOULD warn when saving a number beyond the limit, including inside an `object` or
  `array`, telling that it will not work in TypeScript projects.
- A writer in JavaScript or Flutter web has the same limitation and MUST handle these numbers without
  converting them to the common number type of the language (for example, with `BigInt`).
- For larger values, such as long IDs, use `string`.

## 5. Write protocol

Every change takes two steps: **write** and, after the write succeeds, **notify** in the channel of the
group. Readers ignore the content of the message: it only tells that the group has changed.

### 5.1 Create or update

```
HSET    nexus:{checkout-api}:configs new_checkout_flow '{"type":"boolean","value":true,"last_modified_at":"2026-12-27T18:09:00Z"}'
PUBLISH nexus:{checkout-api}:changed 1
```

Several configs of the same group MAY be written in a single `HSET`, followed by a single `PUBLISH`.

### 5.2 Remove

```
HDEL    nexus:{checkout-api}:configs new_checkout_flow
PUBLISH nexus:{checkout-api}:changed 1
```

### 5.3 Empty a group

```
DEL     nexus:{checkout-api}:configs
PUBLISH nexus:{checkout-api}:changed 1
```

### 5.4 Simultaneous edits

To avoid overwriting someone else's change, writers SHOULD check, before writing, that the current value
is still the one that was shown for editing. The check and the write must be atomic
(`WATCH`/`MULTI`/`EXEC` or a Lua script).

### 5.5 Why notify

In `memory` mode, libraries only load the configs again when notified. A write without `PUBLISH` only
reaches the applications if the server has keyspace notifications (section 6.1), if the application has
turned on the periodic refresh, or after a reconnection or restart.

## 6. Redis setup

### 6.1 Keyspace notifications (optional)

With them, Redis itself notifies when a key changes, which includes manual changes made with
`redis-cli`. They are off by default. To turn them on:

```
CONFIG SET notify-keyspace-events Kgh
```

This replaces the current setting: if the server already uses other flags, add to them. In Redis
Cluster, each node only notifies the changes in its own keys, so a manual change may not be noticed.

### 6.2 Where to keep the configs

Recommended, in order of preference:

1. A dedicated instance, with `maxmemory-policy noeviction`.
2. A dedicated DB, in an instance that does not evict keys without expiration.

Eviction by lack of memory applies to the **whole instance**. With a policy such as `allkeys-lru`, the
configs can be deleted even in a dedicated DB. Nexus keys MUST NOT have an expiration.

Redis SHOULD have persistence (RDB or AOF). If it restarts empty, for the applications it is as if the
configs had been deleted, and they start using the fallbacks.

Redis Cluster only has DB 0. Pub/Sub is not separated by DB: with the same prefix in two DBs of an
instance, a notification causes unnecessary but harmless loads.

### 6.3 Isolation

Separating namespaces and scopes avoids access by mistake, but it is not security: whoever has the Redis
credentials can read all groups. To actually block access, use Redis ACLs. **Secrets must not be stored
in remote configs.**

## 7. Reader behavior (informative)

- In `memory` mode, each group is loaded with `HGETALL`. In `direct` mode, each config is read with
  `HGET`.
- An invalid config is **discarded** and logged. The others in the group are loaded normally.
- A group that does not exist is loaded as empty, without error.
- If loading a group fails, the reader keeps the last valid values.
