# REQ-218 Record who requested each allocation

## Who is affected

Platform teams can identify the requester when an address range is found in use and application teams can be associated with allocation ownership.

## Outcome

Allocation creation records one pseudonymous stable directory ID as the requester reference. Platform operators can see it on allocation reads and find allocations by requester reference.

## Success measure

For each allocation within the selected coverage scope, a platform operator can retrieve or list the allocation and identify the requester; a platform operator can find all of that requester's allocations across the pool store.

## Constraints

- Personal-data handling, access controls and retention must meet C-I.5 and C-V.3.
- Cover new allocations only.
- Retain the requester reference for the allocation lifetime and remove it on release.
- Do not add requester removal requests.
- Permit requester identity reads only to platform operators.

## Out of scope

- Sign-in and user management.

## Assumptions

- ASM-1: Record one requester reference when a new allocation is created and expose it wherever allocation records are returned, because this fits the existing allocation metadata model.
