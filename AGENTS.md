# Nexus: instructions for AI agents

Remote configs stored in Redis, read by libraries in Go and TypeScript (Node backend) and managed by a
Flutter dashboard (Android, desktop and web).

## Read before changing anything

1. [`docs/SPEC.md`](docs/SPEC.md): format in Redis and write protocol.
2. [`docs/DESIGN.md`](docs/DESIGN.md): behavior of the libraries and the reason for each decision.
3. [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md): language, commits, branches, versions, style and tests.
4. [`docs/GO.md`](docs/GO.md): how the Go library works inside.

## Rules

- The decisions in SPEC and DESIGN have already been discussed with the author. If you disagree with one,
  propose the change before implementing something different.
- If you change the format or the behavior, update SPEC or DESIGN in the same PR.
- The Go and TypeScript libraries must behave alike. The exceptions are documented in SPEC (§4), such as
  the integer limit in JavaScript.
- Do not implement items from "Future work" in DESIGN without agreeing on it first.
- Do not commit, push or merge without the author's permission.
- If you change how the Go library works inside, update `docs/GO.md` and `docs/GO.pt-BR.md` in the same
  PR.
- Update "Current status" below in the same PR that completes an item.

## Current status

- [x] Definition of the libraries (SPEC and DESIGN)
- [x] Go: validation of a config, with the examples of SPEC §4.1 as tests
- [x] Go: `Provider` interface and local provider, in the `localprovider` package
- [x] Go: reads with log and fallback, in `memory` and `direct` modes
- [x] Go: `Start`, `Close`, `Ready` and updates by notification
- [x] Go: Redis provider, in the `redisprovider` package
- [ ] TypeScript: same steps, with `node-redis`
- [ ] Dashboard: definition

### What is already known about the dashboard

- Flutter web does not open TCP connections, so it cannot talk to Redis directly. An API between them
  will be needed.
- The dashboard must warn about integers beyond 2^53−1 (SPEC §4.2) and write integers without a decimal
  part: in Dart, `jsonEncode(3000.0)` may generate `3000.0`.
