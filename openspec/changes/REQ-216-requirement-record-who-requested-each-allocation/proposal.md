# REQ-216 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and application teams managing address ranges.

## Outcome

Operators can see the requester associated with an allocation and find allocations by requester within a pool.

## Success measure

An allocation created after the change exposes its requester through allocation retrieval and pool-scoped allocation listing, and operators can match allocations to a person or pseudonymous identifier without using chat or pipeline logs.

## Constraints

- Store a stable directory ID as the requester on every new allocation and return it through allocation retrieval and pool-scoped listing.
- Restrict requester visibility and search to platform operators.
- Apply requester recording to existing and new allocations; retain requester data until release and remove it on request.
- Search allocations by requester within the pool's existing allocation listing behavior.
- Use no sign-in or user-management service.
- Do not store real personal data in examples or fixtures.

## Out of scope

Sign-in and user management.

## Assumptions

- **ASM-1:** Record the requester when an allocation is created and surface it on allocation retrieval and listing, using the existing allocation record and metadata conventions.
- **ASM-2:** Support finding allocations by matching the recorded requester value through pool-scoped allocation listing, rather than introducing a separate directory or identity service.
