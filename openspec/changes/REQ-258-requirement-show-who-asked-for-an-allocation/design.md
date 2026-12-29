## Decisions

- Add `RequesterRef` as an optional first-class field on allocation creation and retrieval; keeping it separate from mutable description and labels prevents later metadata updates from changing or removing the attribution.
- Limit requester references to 256 bytes of UTF-8 without Unicode control characters; this supports request and ticket identifiers without unbounded or multi-line input.
- Introduce allocation-state schema version 4 only when a document gains a nonempty requester reference; version 3 remains readable and byte-compatible when the field is absent, and version 4 makes older clients refuse rather than silently discard attribution.
- Use the existing CAS allocation-state write path; no new external system or concurrency mechanism is needed.

## Interfaces and contracts

The public library contracts are `AllocationSpec` and `Allocation` in `allocation.go` and `types.go`. The persistence contract is `internal/document/types.go`, and the CLI JSON and table contracts are in `cmd/ipam/output.go`; the corresponding build Stories update these contracts together with focused tests.

## Data model

An allocation gains an optional string `requester_ref`. It is set only during creation, defaults to empty when absent, is copied to returned snapshots, is retained in allocation-state documents when nonempty and is removed with the allocation when released. A document containing the field uses schema version 4; an otherwise unchanged version 3 document remains version 3.

## Constitution exceptions

None.

## Risks / Trade-offs

- [Older clients could silently drop an optional field from a known document] → The field requires schema version 4, which those clients reject rather than rewrite, while the new client retains version 3 for unchanged legacy documents.
- [Operators might put personal data in a free-form field] → The CLI help and public contract describe the value as a non-personal request or ticket reference, and validation limits its size and line-oriented control characters.
