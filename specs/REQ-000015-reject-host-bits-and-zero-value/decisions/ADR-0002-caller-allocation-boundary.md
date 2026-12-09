# ADR-0002: Strict validation belongs to the caller allocation boundary

**Status**: Proposed for G3
**Trace**: FR-1..FR-7, AC-1..AC-14, AC-16, AC-17, AC-20, NFR-1..NFR-3.

## Context

`allocation.go:canonicalAllocationRequest` currently masks valid explicit
prefixes and interprets `PrefixLength == 0` as next `/0`. It is used by public
ordinary allocation and by child-pool request validation and replay. Root and
child pool creation are explicitly unchanged by this requirement, and stored
documents retain their historical read behavior.

`allocateWithStatus` is the public ordinary-allocation boundary. It already
builds the canonical request before locking, reading state, replaying an ID,
selecting a range or writing a document. A strict policy can therefore run there
without adding a second storage or idempotency path.

## Decision

Introduce a strict caller-request validation path used by `Client.Allocate`.
It validates selector shape, rejects network-address masking, and returns the
same canonical `Request` for accepted input. Preserve the existing canonical
helper for child-pool validation/replay and do not use strict caller semantics
in document decoding or record validation.

Host-bit detection compares the submitted effective-family address with its
mask, rather than comparing the original `netip.Prefix` text to the final
canonical value. That distinction allows canonical mapped IPv4 to retain its
existing conversion while a mapped value that loses host bits receives an IPv4
masked correction.

## Alternatives considered

- Make `canonicalAllocationRequest` strict globally: rejected because it changes
  child-pool creation and idempotency outside scope (AC-13, AC-14).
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
allocation-state mutation and before replay. Future public allocation entry
points must delegate to this boundary rather than duplicating validation.
