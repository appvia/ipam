# REQ-258 Show who asked for an allocation

## Why

Operators of shared IPAM stores currently have to search outside the CLI to identify the request that led to an allocation. The change succeeds when create, get and list output let an operator see the allocation's supplied non-personal request or ticket reference.

## What changes

- `ALLOCATIONS-R010` Immutable requester reference: ADDED
- `VALIDATION-R012` Requester reference validation: ADDED
- `DOCUMENT-FORMAT-R006` Cooldown state and reservations version selection: MODIFIED
- `DOCUMENT-FORMAT-R008` Schema version and envelope validation: MODIFIED
- `DOCUMENT-FORMAT-R011` Allocations storage migration: MODIFIED
- `DOCUMENT-FORMAT-R012` Requester reference persistence: ADDED
- `POOLS-R022` Named-range migration: MODIFIED
- `CLI-R007` JSON output: MODIFIED
- `CLI-R008` Table output: MODIFIED
- `CLI-R029` Display allocation requester references: ADDED

## Out of scope

- Changing or removing the requester reference after allocation.
- Resolving a person's identity from authentication, audit logs or another system.
- Accepting a person's name, account or other personal identifier as the requester reference.

## Assumptions

- ASM-1: The public field and CLI flag are named `RequesterRef` and `--requester-ref`, respectively; the snake-case JSON key is `requester_ref`. This wording states the field's required non-personal reference semantics.
- ASM-2: A requester reference is at most 256 UTF-8 bytes and contains no Unicode control characters. This bounds a single-line request or ticket reference.
- ASM-3: Replaying an allocation ID with the same network request returns the stored allocation without replacing a different requester reference. This preserves the existing idempotent-create model and the reference's immutability.
- ASM-4: An omitted requester reference is represented as an empty JSON string and a `-` in table output. This keeps the output schema stable while making legacy allocations explicit.
