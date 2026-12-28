# Nexus for Go

Go library to read remote configs. When a config cannot be read, it logs the reason and returns the
fallback given by the application.

> Status: under development. No version has been released yet. Requires Go 1.27 or later.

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
