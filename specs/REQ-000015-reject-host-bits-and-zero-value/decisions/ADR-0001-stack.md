# ADR-0001: Retain the exact-pinned Go library and Cobra CLI stack

**Status**: Proposed for G3
**Trace**: AC-1..AC-20, FR-1..FR-8, NFR-1..NFR-4; constitution III.

## Context

`go.mod` declares `github.com/appvia/ipam`, Go 1.27.3 and Cobra v1.10.2.
`allocation.go`, `canonical.go`, `cmd/ipam/commands.go` and the existing
storage/CAS abstraction already contain the complete request, parsing,
classification and mutation seams. `mise.toml` exact-pins the Go and lint tools,
and CI runs cross-platform tests, Linux race tests, lint and backend integration.

The requirement is a boundary validation and release-document change. It needs
no new runtime, service, SDK, persistence format or platform integration.

## Decision

Implement in the existing root Go package and Cobra CLI. Reuse standard
`net/netip`, `errors` and existing wrapped sentinel/`OpError` patterns. Add no
dependency or tool. Use the product `go`, `programming` and `ac-test-mapping`
skills and the existing `make build`, `make test`, `make lint` and
`make lint-docs` commands. Preserve `go.mod`, `go.sum`, `mise.toml`, `mise.lock`
and CI workflows.

## Alternatives considered

- A CLI-only check would leave direct library callers unsafe (FR-1, AC-1,
  AC-2, AC-8).
- A separate validation dependency would duplicate the standard `netip` parser
  already used and add no semantic value (NFR-2).
- A public request-mode type or versioned request schema would be a larger API
  and storage migration than the explicit `/0` representation requires (FR-4,
  AC-6; no migration scope).

## Consequences

The feature stays in one repository and is covered by existing unit, race and
CLI suites. No package or toolchain pin changes are needed. The public breaking
change is communicated through the existing release path rather than a runtime
feature flag.
