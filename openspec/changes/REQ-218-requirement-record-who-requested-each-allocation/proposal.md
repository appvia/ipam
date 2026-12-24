# REQ-218 Record who requested each allocation

## Who is affected

Platform teams can identify the requester when an address range is found in use and application teams can be associated with allocation ownership.

## Outcome

Allocation creation records one requester reference, allocation reads expose that reference, and allocations can be found by requester reference.

## Success measure

For each newly allocated range, a caller can retrieve or list the allocation and identify the requester; a caller can find all of that requester's allocations across the pool store.

## Constraints

- Personal-data handling, access controls and retention must meet C-I.5 and C-V.3.
- Existing allocations and release behavior follow the answers to Q-REQ-218-3.
- Search and removal behavior must not expose a requester identity beyond the access policy answered in Q-REQ-218-2.

## Out of scope

- Sign-in and user management.
- Authentication, authorization policy implementation beyond allocation identity handling.

## Assumptions

- ASM-1: Record one requester reference when a new allocation is created and expose it wherever allocation records are returned, because this fits the existing allocation metadata model.

## Open questions

- Q-REQ-218-1: Record a pseudonymous stable directory ID; no name or email is stored.
- Q-REQ-218-2: Everyone who can currently read allocations can also read requester references.
- Q-REQ-218-3: Cover new allocations only; retain the requester reference for the allocation lifetime, remove it on release, and do not add requester removal requests.
