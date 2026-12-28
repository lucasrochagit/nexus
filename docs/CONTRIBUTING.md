# Contributing

## Before you start

- [`SPEC.md`](SPEC.md): format in Redis. It is the contract between the libraries and the dashboard.
- [`DESIGN.md`](DESIGN.md): behavior of the libraries and the reason for each decision.

A change in the format or in the behavior updates `SPEC.md` or `DESIGN.md` **in the same PR**.

## Language

Code, comments, commits and documentation are written in English. The only exception is
[`GO.pt-BR.md`](GO.pt-BR.md), the Portuguese version of [`GO.md`](GO.md): a change in one of them updates
the other.

## Commits

Commits follow [Conventional Commits](https://www.conventionalcommits.org/), with the verb in the
imperative and no period at the end:

```
<type>(<scope>): <description>
```

| Type | When to use |
|---|---|
| `feat` | New feature |
| `fix` | Bug fix |
| `docs` | Documentation only |
| `test` | Tests only |
| `refactor` | Code change that does not alter the behavior |
| `perf` | Performance improvement |
| `build`, `ci` | Dependencies, build or continuous integration |
| `chore` | Maintenance that does not fit the others |

| Scope | Part of the project |
|---|---|
| `go` | Go library |
| `ts` | TypeScript library |
| `dashboard` | Flutter dashboard |
| (no scope) | Something common to the repository, such as the documentation |

A breaking change has a `!` before the colon and a `BREAKING CHANGE:` footer explaining what changes for
users.

Examples:

```
feat(go): add local provider
fix(ts): keep last value when reload fails
docs: clarify integer limit in the spec
feat(go)!: rename provider interface
```

Each commit deals with a single subject.

## Branches

Names follow `<type>/<short-description>`: `feat/go-core`, `fix/ts-reconnect`, `docs/spec-examples`. A
branch deals only with what its name says and reaches `main` through a PR.

## Versions

Each part has its own version, following [SemVer](https://semver.org/). The type of the commit tells what
changes:

| Commit | From 1.0.0 on | Before 1.0.0 |
|---|---|---|
| `fix`, `perf` | 1.0.0 → 1.0.1 | 0.1.0 → 0.1.1 |
| `feat` | 1.0.0 → 1.1.0 | 0.1.0 → 0.2.0 |
| With `!` | 1.0.0 → 2.0.0 | 0.1.0 → 0.2.0 |
| Others | No change | No change |

Tags have the name of the part: `go/v0.1.0`, `ts/v0.1.0`, `dashboard/v0.1.0`. For Go, the prefix is
required, because the module is in the `go/` subdirectory.

The libraries stay in `0.x` until the dashboard exists and the contract in `SPEC.md` is validated end to
end.

## Code style

- Prefer the simplest solution. Only add complexity if it solves a real problem.
- In Go, join strings with `fmt.Sprintf`, not with the `+` operator.

## Comments in the code

Comments explain only the code itself and stand on their own. They do not mention files in `docs/`: if a
rule is needed to understand the code, it is explained right there.

## Tests

New code comes with tests. The validation cases in
[`testdata/configs.json`](../testdata/configs.json) are mandatory in both libraries; the `valid_in` field
tells in which of them the config is valid.

Go library:

```
cd go
go vet ./...
go test -race ./...
```

The tests of `redisprovider` need a Redis and are skipped without it. Use one just for tests, because they
write keys with the `nexus-test` prefix and kill connections:

```
docker run --rm -p 6379:6379 redis redis-server --notify-keyspace-events Kgh
```

The address goes in the `NEXUS_TEST_REDIS_URL` environment variable (for example,
`redis://localhost:6379`).

Go tests use `assert` from [testify](https://github.com/stretchr/testify). Each tested function has a
`Test` function, with one subtest per behavior, described by `Should ...`:

```go
func TestValidName(t *testing.T) {
	t.Run("Should return true if name is valid", func(t *testing.T) {
		assert.True(t, ValidName("checkout-api"))
	})
	t.Run("Should return false if name is invalid", func(t *testing.T) {
		assert.False(t, ValidName("a:b"))
	})
}
```

The commands of the TypeScript library and of the dashboard will be added here when they are created.
