# ADR-0002: Strict validation belongs to the caller allocation boundary

**Status**: Proposed for G3
**Trace**: FR-1..FR-7, AC-1..AC-14, AC-16, AC-17, AC-20, NFR-1..NFR-3.

## Context

`allocation.go:canonicalAllocationRequest` currently masks valid explicit
prefixes and interprets `PrefixLength == 0` as next `/0`. It is used by public
ordinary allocation and by child-pool request validation and replay. Root and
child pool creation are explicitly unchanged by this requirement, and stored
documents retain their historical read behavior.

`allocateWithStatus` is shared by the public ordinary-allocation path and the
internal child carve-out. `Client.Allocate` enters with `allowChildID=false`;
`createPoolAttempt` enters with `true` after child validation has also used the
legacy helper. The function already builds the request before locking, reading
state, replaying an ID, selecting a range or writing a document. A parser
dispatch can therefore preserve both contracts without adding a second storage
or idempotency path.

## Decision

Inside `allocateWithStatus`, dispatch on `allowChildID`: when false,
`Client.Allocate` uses a strict caller-request parser that validates selector
shape, rejects network-address masking, and returns the same canonical
`Request` for accepted input; when true, the internal child carve-out continues
to call `canonicalAllocationRequest`. Preserve that canonical helper for
`validatePoolSpec` and `poolMatchesSpec` as well, and do not use strict caller
semantics in document decoding or record validation.

Before ordinary request validation can continue to idempotency, evaluate each
independent local validation input and join all failures in one `OpError` using
the repository's `errors.Join` pattern. The request parser remains internally
fail-fast on selector shape, as required by AC-17. State-dependent ID conflict
or replay is deliberately outside this aggregate because AC-7 requires invalid
request rejection before idempotency.

Host-bit detection compares the submitted effective-family address with its
mask, rather than comparing the original `netip.Prefix` text to the final
canonical value. That distinction allows canonical mapped IPv4 to retain its
existing conversion while a mapped value that loses host bits receives an IPv4
masked correction. Pin both branches: a canonical mapped selector contained in
the pool must allocate successfully as native IPv4 through the direct and CLI
entry points, while a mapped selector with effective host bits must fail with
the single native IPv4 correction.

## Alternatives considered

- Make `canonicalAllocationRequest` strict globally: rejected because it changes
  child-pool creation and replay outside scope (AC-13, AC-14).
- Put strict behavior unconditionally inside `allocateWithStatus`: rejected
  because `createPoolAttempt` uses that same function with `allowChildID=true`
  for the actual child carve-out, so it would still reject child host bits
  despite FR-7 and AC-14.
- Canonicalize silently and continue: rejected because it is the unsafe behavior
  this requirement removes (AC-1, AC-2, AC-20).
- Place the check only in `allocateAttempt`: rejected because idempotency can
  observe or conflict with an existing ID before the invalid range is rejected
  (AC-7).
- Add strict logic independently to CLI and library: rejected because error
  wording and categorisation would drift (AC-8, AC-9).

## Consequences

Ordinary allocation input becomes breakingly strict while internal child-pool and
stored-document behavior stays stable. The strict parser runs before any
allocation-state mutation and before replay. The shared seam has an explicit
branch whose child side remains pinned by creation and replay regression proof.
Future public allocation entry points must delegate to the false/ordinary
boundary rather than duplicating validation. Local callers receive all
independent diagnostics in one attempt, while no pool-state access occurs until
those diagnostics are empty.
