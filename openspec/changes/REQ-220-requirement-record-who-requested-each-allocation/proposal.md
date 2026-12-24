# REQ-220 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and application teams managing their allocations.

## Outcome

An allocation exposes the directory ID of the person who requested it. The requester and platform teams can use that identity to find a person's allocations, including allocations that already exist. The identity is retained while the allocation is active, removed when the allocation is released, and removable earlier on request within 30 days.

## Success measure

Operators can identify the requester of a live or existing allocation and retrieve allocations associated with a directory ID. Releasing an allocation removes its requester identity, and completing a person's removal request removes it within 30 days.

## Constraints

- Store a directory ID rather than a name or work email.
- Limit identity visibility and person-based search to the requester and platform teams.
- Include existing allocations.
- Remove requester identity on release.
- Remove requester identity within 30 days of a person's removal request.
- Keep sign-in and user management out of scope.
- Apply C-V.1 and C-V.2: use synthetic data only in specifications, tests and fixtures.

## Out of scope

Sign-in and user management.
