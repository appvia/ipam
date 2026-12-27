# REQ-230 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and application teams whose address ranges they manage need to attribute allocations without reconstructing ownership from chat or pipeline logs. Only designated platform operators or allocation administrators may read or search the requester identity.

## Outcome

Each newly created allocation records the directory object ID of the person who requested it. Operators can retrieve that ID with the allocation and find that person's live allocations across pools. They can also find requester attribution for an allocation for 30 days after its release.

Existing allocations are not backfilled. The product removes requester identity no later than 30 days after release and on an accepted removal request, while retaining the allocation outcome required for normal operation. The organisation records a legitimate-interests assessment before this personal-data processing is released.

The change affects allocation record contents (`ALLOCATIONS-R005`), retrieval and listing (`ALLOCATIONS-R006`), release behaviour (`ALLOCATIONS-R008`), persisted allocation state (`DOCUMENT-FORMAT-R002`), and allocation commands (`CLI-R005`).

## Success measure

A person with the required operator or administrator access can see the saved directory object ID on every newly created allocation and can identify that person's live allocations across all pools. Requester attribution remains discoverable for 30 days after release, after which it is absent. Existing allocations do not acquire a fabricated identity, and an accepted removal request removes the identity sooner without preventing unrelated allocation records from remaining usable.

## Constraints

- Store a directory object ID, not a display name, work email address, or resolved directory profile.
- Keep requester identity separate from caller-editable labels and from the allocation's network request.
- Do not expose or search requester identity through current store-read access alone; designated operator or administrator authorisation is required.
- Treat directory object IDs as caller-supplied opaque values. IPAM does not authenticate the person, prove directory membership, or resolve directory profiles.
- Retain requester identity while an allocation is live and for 30 days after release, deleting it no later than the retention deadline or an accepted removal request.
- Complete and record a legitimate-interests assessment before shipping the collection and retention of requester identity (`C-V.3`).
- Synthetic, non-real directory object IDs are used in examples, tests, and specifications (`C-V.1`, `C-V.2`).

## Out of scope

- Sign-in, user management, directory integration, and verification that a supplied directory object ID belongs to a person.
- Name or email storage, identity resolution, and directory profile synchronisation.
- Backfilling or inferring requester identity for allocations that predate this change.
- Broad changes to store permissions, except the access boundary needed to protect requester identity.
- A new store-wide requester index or search service.

## Assumptions

- **ASM-1:** The caller supplies the directory object ID when first creating an allocation; idempotent repeats with the same allocation ID do not replace the saved requester. This preserves the existing one-time creation and idempotency model (`ALLOCATIONS-R004`, `ALLOCATIONS-R005`) without adding sign-in.
- **ASM-2:** Allocation get and list responses expose requester attribution to authorised callers, and cross-pool lookup enumerates pools and filters their allocation lists by exact directory object ID. This uses existing retrieval semantics (`ALLOCATIONS-R006`, `POOLS-R009`, `CLI-R005`) without prescribing a new index.
- **ASM-3:** Released-allocation requester history is available only to the same authorised operators and is removed independently of an allocation's normal release behaviour. This makes the settled 30-day retention period observable without changing the live-allocation rule that a released allocation cannot be retrieved (`ALLOCATIONS-R006`, `ALLOCATIONS-R008`).

## Open questions

None. The settled answers are recorded in `clarifications.md`.
