# REQ-232 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and the application teams whose
address ranges they manage.

## Outcome

Every new ordinary allocation records a stable, caller-supplied directory ID
for the person who requested it. Designated platform operators can inspect that
ID and find the active allocations associated with the same person, including
after the person leaves or moves team.

Requester IDs are visible only to designated platform operators. The feature
does not provide sign-in, user management, or a new identity source.

## Success measure

- A new ordinary allocation cannot be created without a stable requester
  directory ID.
- A designated platform operator can retrieve the requester ID and find all
  active allocations recorded for that ID in a pool.
- A person or service without the designated platform-operator role cannot
  read requester IDs.
- Existing allocations remain readable and usable without a requester ID and
  are not inferred or backfilled.
- Releasing an allocation removes its requester ID immediately and leaves no
  requester-identity history for that allocation.

## Constraints

- Store a directory ID rather than a name, work email address, or caller-chosen
  pseudonym (`Q-232-1`).
- The product or its deployment must enforce that requester IDs are available
  only to designated platform operators (`Q-232-2`, `ALLOCATIONS-R006`).
- The allocation record format must carry the requester ID without dropping
  existing allocation fields (`DOCUMENT-FORMAT-R002`).
- The change touches personal data and therefore requires `risk: high`; before
  it ships, its spec must state the purpose, retention, and lawful basis
  required by `C-V.3`.
- Requester data is retained only with a live allocation and is deleted
  immediately on release (`Q-232-4`, `ALLOCATIONS-R008`).

## Out of scope

- Sign-in and user management.
- Resolving a directory ID to a name, email address, or other profile data.
- Backfilling or inferring requester IDs for existing allocations (`Q-232-3`).
- Retaining released-allocation identity history.
- Designing a requester-identity value independently of the caller's
  authoritative directory.

## Assumptions

- **ASM-1:** A requester directory ID is required whenever a caller creates a
  new ordinary allocation. Repeating the same allocation request preserves the
  recorded requester rather than accepting a replacement; otherwise the
  outcome cannot reliably say who originally requested the allocation.
- **ASM-2:** Internally generated carve-outs have no human requester and are
  not subject to requester-ID display or lookup. They are lifecycle records,
  not caller-created ordinary allocations (`ALLOCATIONS-R006`).

## Open questions

None.
