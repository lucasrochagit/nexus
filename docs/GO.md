# How the Go library works

*Leia em português: [`GO.pt-BR.md`](GO.pt-BR.md).*

This guide explains what happens inside the library, step by step. It is for those who will maintain the
code or want to understand what they are using. To learn how to use it, start with the
[`README.md` of the library](../go/README.md).

You do not need to know concurrency in Go: the concepts are explained along the way, with the equivalent
in Node.js.

## The idea

Going to Redis on every read would be slow, and the application would stop along with it. So the library
**keeps a copy of the configs in memory**. Reads look only at the copy, and a separate part takes care of
keeping it equal to Redis:

```
                 copy                          reads
   ┌───────┐  ───────────►  ┌───────────┐  ◄───────────  ┌─────────────┐
   │ Redis │                │  memory   │                │ application │
   └───────┘  ───────────►  └───────────┘                └─────────────┘
              "it changed!"
```

This is the `memory` mode, the default. In `direct` mode there is no copy: every read goes to Redis.

## A day in the life of a config

| Time | What happens | Function |
|---|---|---|
| 10:00:00 | The application starts, and the configs are copied to memory | `Start` |
| 10:00:01 | `GetInt("max_items", 10)` reads `50` from memory | `GetInt` |
| 10:05:00 | Someone changes `max_items` to `80`, and Redis notifies it | `onChange` |
| 10:05:00 | The library copies everything again | `update` |
| 10:05:01 | `GetInt` reads `80` | `GetInt` |
| 10:10:00 | Redis goes down. `GetInt` still reads `80` | `GetInt` |
| 10:12:00 | Redis is back. The connection is restored, and the library copies everything again | `onChange` and `update` |
| 10:20:00 | The application ends | `Close` |

## Where everything is

| File | Responsibility |
|---|---|
| `client.go` | The `Client`, the copy in memory and finding a config |
| `options.go` | The options, their validation and default values |
| `reader.go` | `GetBool`, `GetInt`... and the decision to use the fallback |
| `sync.go` | Keeping the copy up to date: `Start`, `Close` and the update loop |
| `provider.go` | The contract that a provider must follow |
| `internal/config` | Parsing the JSON of a config and checking that it is valid |
| `internal/fallbacklog` | Logging the fallbacks without repeating the same log all the time |
| `redisprovider` | Getting the configs from Redis |
| `localprovider` | Delivering configs written in code, for tests |

## The copy in memory

It is in the `configs` field of the `Client`, a map inside another: first the group, then the name of the
config.

```
checkout-api → { max_items: 50, new_checkout_flow: true }
global       → { maintenance: false }
payments     → { max_installments: 6 }
```

A **group** is a namespace or a scope. Only the groups that the application can read are here: its
namespace, `global` and the declared scopes. That is how the library knows that a scope was not declared:
it is not in the map.

### Why there is a mutex

In Node.js, your code runs in a single thread. In Go, several parts run **at the same time**: a request
may read `max_items` at the very moment the library replaces the values. Reading and writing a map at the
same time can crash the program.

The mutex (`mu`) is a lock that makes one wait for the other:

```go
c.mu.Lock()                // nobody reads while the values are replaced
c.configs[group] = configs
c.mu.Unlock()
```

It is an `RWMutex`: several reads can happen together, and only the replacement needs exclusivity.

The new map is built apart and only then replaces the old one. So nobody reads half of a group.

## What happens in a read

Following `client.GetInt(ctx, "max_items", 10)`:

1. **`GetInt`** (`reader.go`) calls `read`, telling that it expects an integer.
2. **`read`** asks `find` for the config.
3. **`find`** (`client.go`) looks in memory or, in `direct` mode, in the provider.
4. **If it is found and the type matches**, the value is returned.
5. **If anything goes wrong**, `read` logs the reason and returns the fallback, `10`.

Step 5 is in a single place, so all methods behave alike. That is why a read never returns an error.

## How the copy is kept up to date

This is the job of `sync.go`. It has few functions:

- **`Start`** makes the first copy and starts `keepUpdated` in the background.
- **`update`** asks to be notified of changes and copies all groups. It is the only one that fetches data.
- **`keepUpdated`** is a loop that decides *when* to call `update` again.
- **`onChange`** is called by the provider when something changes. It only wakes up the loop.
- **`Close`** ends the loop.

### The loop

It is the main part. In short, it is this:

```go
for {
	select {
	case <-ctx.Done(): // Close was called
		return
	case <-timer: // time is up
	case <-c.changed: // the provider notified a change
	}
	err = c.update(ctx)
}
```

`select` keeps the loop **stopped**, using no CPU, until one of the three signals arrives. In JavaScript,
it would be something like:

```js
while (true) {
  const reason = await Promise.race([closed, timeIsUp, changed]);
  if (reason === "closed") return;
  await update();
}
```

`timer` depends on the last copy:

| The last copy | The loop waits for |
|---|---|
| Succeeded, and `RefreshInterval` is on | The configured interval |
| Succeeded, and `RefreshInterval` is off | Only a notification, with no time limit |
| Failed | 10 seconds, to try again |

### If the copy fails

The old values **are not deleted**. The new copy only replaces the old one after it has fully arrived, so
a failure changes nothing in memory.

### If many notifications arrive

The `changed` channel holds at most one signal. If ten notifications arrive during a copy, one is left,
and the library makes just one more copy when it ends. One is enough, because `update` copies everything.

## The Go concepts used here

| In Go | What it does | Similar in Node.js |
|---|---|---|
| Goroutine (`background.Go`) | Runs something in parallel | Calling an `async` function without `await` |
| Channel (`chan`) | Passes a signal from one part to another | `EventEmitter` |
| `select` | Waits for the first of several signals | `Promise.race` |
| `context` with `cancel` | Tells something to stop | `AbortController` |
| `context` with a deadline | Gives up after some time | `AbortSignal.timeout` |
| `background.Wait` | Waits for it to end | `await` |
| `Mutex` | Only one at a time touches the data | Not usually needed |

Three pieces of code that often look strange:

- **`<-c.changed`** reads a signal from the channel, and waits if there is none.
  **`c.changed <- struct{}{}`** sends one. `struct{}{}` is an empty value: all that matters is that the
  signal has arrived.
- **`provider.(Subscriber)`** asks whether the provider has the `Subscribe` method. That is how the
  library finds out what it can do.
- **A `nil` channel never gives a signal.** The loop uses this to "turn off" `timer` when there is nothing
  to wait for.

## The Redis provider

Each group is a Hash in Redis, and each config is a field of it.

| Method | In Redis |
|---|---|
| `Get` | `HGET`: one config |
| `GetAll` | `HGETALL`: the whole group |
| `Subscribe` | `PSUBSCRIBE`: asks to be notified |

`Subscribe` listens to two notifications per group:

1. **The one from the dashboard**, in the `:changed` channel, sent after writing a config.
2. **The one from Redis itself** (keyspace notifications), which also covers manual changes. It has to be
   turned on in the server.

One change can cause both. The worst that happens is copying twice, with the same result.

When the connection is lost and restored, `go-redis` subscribes again by itself. This new subscription
also counts as a notification, so the library copies everything and gets what changed in the meantime.

## Common questions

**I changed a value directly in Redis, and the application did not see it.**
Editing the config does not notify anyone. Publish in the `:changed` channel, turn on keyspace
notifications or use `RefreshInterval`.

**Redis restarted, and everything became a fallback.**
It has probably come back empty. For the library, it is as if the configs had been deleted. Turn on the
persistence of Redis.

**The config exists, but I get the fallback.**
Look at the log: it tells the reason. The most common ones are a type other than the requested one, a
scope that was not declared and invalid JSON. In `memory` mode, an invalid config appears twice:
`invalid config ignored` in the copy and `config not found` in the read.

**Why is `ctx` required if the read is from memory?**
So that switching to `direct` mode is just a matter of changing an option, without touching the code that
reads.
