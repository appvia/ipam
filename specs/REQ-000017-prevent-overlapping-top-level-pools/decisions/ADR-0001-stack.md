# ADR-0001: Retain the exact-pinned Go library and Cobra CLI stack

**Status**: Proposed for G3
**Trace**: AC-1..AC-16; FR-8; NFR-1..NFR-4; constitution III.

## Context

`go.mod` declares `github.com/appvia/ipam`, Go 1.27.3 and Cobra v1.10.2.
`pool.go`, `client.go`, `storage/storage.go` and `cmd/ipam/doctor.go` already
provide the lifecycle, CAS, retry, storage and diagnostic seams required by the
approved spec. `mise.toml` pins Go 1.27.3 and golangci-lint 2.14.0; CI retains
cross-platform tests, Linux race checks, lint and backend emulator coverage.

The change is one persisted JSON coordination document and a local extension to
pool/doctor behavior. It needs no new service, runtime, SDK or dependency.

## Decision

Implement the design in the existing root Go library and Cobra CLI. Reuse
standard `net/netip`, `errors`, maps/slices and the existing internal document
codec patterns. Add no runtime dependency or tool. Use `make build`, `make test`
and `make lint`; preserve the current `go.mod`/`go.sum`, `mise.toml`, `mise.lock`
and CI workflows.

Use the product's `ac-test-mapping` skill for later Story evidence. No separate
Go stack skill exists in the product checkout, so the commands above are the
explicit build, test and lint contract.

## Alternatives considered

- A separate registry service/database would add availability, deployment,
  identity and data-synchronisation concerns without improving one-object CAS
  atomicity required by AC-5.
- A new coordination dependency or language would duplicate existing retry,
  document and storage behavior and create a toolchain migration outside scope.
- A CLI-only prevention check would not protect library callers and would fail
  AC-1 through AC-5.

## Consequences

The feature is covered by the existing tests and release path in one repository.
No package/tool pin changes are needed, and all backends retain their storage
contract. Root registry tests must exercise memory, local and existing emulator
paths without changing provider implementations. Any future dependency or
toolchain need requires a separate design decision.
