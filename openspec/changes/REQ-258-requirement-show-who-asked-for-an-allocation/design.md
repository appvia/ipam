## Decisions

- Add `RequesterRef` as an optional first-class field on allocation creation and retrieval; keeping it separate from mutable description and labels keeps the attribution immutable.
- Limit requester references to 256 bytes of UTF-8 without Unicode control characters; this supports request and ticket identifiers without unbounded or multi-line input.
- Upgrade a legacy reservations document to schema version 3 on its first nonempty requester reference; this makes the old schema fail closed while retaining its `cooldown` and `released` fields, and `DOCUMENT-FORMAT-R006` and `DOCUMENT-FORMAT-R008` define version 3 as a supported requester-aware reservations form.
- Upgrade an allocations document to schema version 5 on its first nonempty requester reference; this makes the old schema fail closed while retaining the simple version 3 shape or the named-range version 4 shape, including `ranges` and `range_revision` for the latter.
- Migrate attributed simple reservations version 3 or allocations version 5 to requester-aware allocations version 5 with named ranges; `POOLS-R022` requires migration reruns and later range updates to preserve every requester reference.
- Keep unattributed reservations at versions 1 or 2 and unattributed allocations at versions 3 or 4; their bytes remain unchanged on round trip. Attributed versions 3 and 5 are never downgraded, even after the last attributed allocation is released, so an older client cannot silently discard attribution.
- Use the existing allocation-state conditional-write path; no new external system or concurrency mechanism is needed.

## Interfaces and contracts

The public library contracts are `AllocationSpec` and `Allocation` in `allocation.go` and `types.go`. The persistence contract is `internal/document/types.go`. The CLI adds `--requester-ref` and exposes `requester_ref` in `cmd/ipam/output.go`; the corresponding build Stories update these contracts with focused tests.

## Data model

An ordinary allocation gains an optional string `requester_ref`. It is set only during creation, defaults to empty when absent, is returned in snapshots and is removed with the allocation when released. The field is omitted from storage when empty. A reservations document containing it uses version 3; an allocations document containing it uses version 5 and retains either its simple or named-range fields. Explicit named-range migration carries an attributed simple document into a version 5 named-range document, and subsequent range updates preserve that shape. Older schema versions reject the field instead of treating it as an ignored unknown.

## Constitution exceptions

None.

## Risks / Trade-offs

- [Schema versions can overlap across document kinds and historical formats] → Reservations version 3 and allocations version 5 are defined per document kind, and allocations version 5 preserves whether the version 3 or 4 source carried named ranges.
- [An older client could silently drop an optional field from a known document] → The first attribution upgrades the document to a version the older client rejects, and the newer client never downgrades an attributed document.
- [Named-range migration or a later range update could erase attribution while changing the storage shape] → Migration and update scenarios require requester-aware version 5 state and preserve each reference across the transition, rerun and later updates.
- [Operators might put personal data in a free-form field] → The CLI help and public contract describe the value as a non-personal request or ticket reference, and validation limits its size and line-oriented control characters.
