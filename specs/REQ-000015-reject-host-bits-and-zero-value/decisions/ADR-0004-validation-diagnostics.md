# ADR-0004: Aggregate independent allocation validation diagnostics

**Status**: Proposed for G3
**Trace**: FR-2, FR-5, FR-6, AC-1..AC-3, AC-7..AC-12, NFR-1..NFR-3;
constitution I and II.

## Context

`Client.Allocate` currently checks the pool ID, allocation ID, reserved
allocation namespace and metadata before parsing the request, returning on the
first error. The strict request parser adds host-bit and omitted-mode failures
at the same pre-storage boundary. A caller can therefore submit several
independent local mistakes and need one state-free retry per mistake to discover
them.

The repository already uses standard-library `errors.Join` where multiple
causes must travel as one error while remaining inspectable with `errors.Is`.
`OpError` unwraps its cause, and CLI `exitCode` selects usage status through the
sentinel chain. State-dependent allocation replay and conflict occur later in
`allocateAttempt`; AC-7 requires an invalid request to stop before them.

## Decision

For `Client.Allocate`, evaluate the pool ID, allocation ID/reserved-ID policy,
metadata and strict request parser as independent local checks in deterministic
order. Do not return after the first local failure. If any fail, wrap the
ordered `errors.Join` result in one `OpError` and return before locking,
idempotency lookup, pool-state reads or CAS.

Keep the strict request parser's own ordering: selector shape is checked before
CIDR canonicality, so AC-17 produces a single shape cause rather than a
contradictory host-bit correction. Do not aggregate state-dependent existing-ID
replay or conflict into the local result. If all local checks succeed, continue
through the existing stateful path unchanged.

The CLI passes one joined library error through its existing output path. A
single failure preserves its existing diagnostic shape; multiple failures expose
one diagnostic per newline-separated joined cause in the existing `ipam:` error
block. Both required sentinels still map to exit status `2`.

## Alternatives considered

- Return the first local error: rejected because it hides independently
  actionable causes and creates retry-per-field behavior.
- Read allocation state to add an existing-ID conflict: rejected because AC-7
  requires local invalidity to win before idempotency and the change must not
  access state for bad input.
- Add a new exported multi-error contract: rejected because the existing
  `errors.Join`, `OpError` and `errors.Is` chain already express the behavior
  without widening the public API.

## Consequences

Callers receive all deterministic corrections in one error result and can still
branch on `ErrInvalidArgument` or `ErrInvalidCIDR`. State access remains zero for
local failures, and valid requests retain existing replay, conflict, placement,
retry and CAS behavior. Tests must prove multiple causes remain discoverable,
CLI status/output is stable and no state read or write occurs for the aggregate.
