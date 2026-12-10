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
ordered result and return before locking, idempotency lookup, pool-state reads
or CAS. A single failure is returned as the exact field-specific `*OpError` it
would have been before aggregation, preserving the established operation,
resource, reason and sentinel fields. A set of two or more failures uses one
outer `OpError` with `Op`, `Pool` and `ID` as today,
`Reason == "invalid_request"`, and `Err` set to `errors.Join` of the ordered
`*OpError` causes. Thus a metadata cause keeps `Reason == "invalid_metadata"`
inside an aggregate while the outer error has the fixed aggregate reason.

Keep the strict request parser's own ordering: selector shape is checked before
CIDR canonicality, so AC-17 produces a single shape cause rather than a
contradictory host-bit correction. Do not aggregate state-dependent existing-ID
replay or conflict into the local result. If all local checks succeed, continue
through the existing stateful path unchanged.

The CLI passes one joined library error through its existing output path. A
single failure preserves its existing diagnostic shape; multiple failures expose
the outer `invalid_request` line followed by one diagnostic per newline-separated
joined cause in the existing `ipam:` error block. Both sentinels still map to
exit status `2`; if the aggregate contains either or both, that status wins.
Rejected metadata never appears in any cause or outer rendering.

## Alternatives considered

- Return the first local error: rejected because it hides independently
  actionable causes and creates retry-per-field behavior.
- Put `invalid_metadata` or another field-specific reason on the outer
  aggregate: rejected because a multi-cause result has no single field reason;
  each cause remains the stable home for its field-specific reason. A fixed
  outer `invalid_request` reason also distinguishes an aggregate without
  changing single-failure behavior or sentinels.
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
retry and CAS behavior. Tests must prove the sole-failure shape, outer aggregate
reason, inner `invalid_metadata` cause, cause ordering, sentinel discovery,
redaction, CLI multiline status/output and zero state access. The proposed
BASE-0006 and BASE-0014 overlays make this public compatibility boundary
explicit for the G3 review.
