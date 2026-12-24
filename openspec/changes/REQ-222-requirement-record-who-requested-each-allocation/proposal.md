# REQ-222 Record who requested each allocation

## Who is affected

Platform teams can identify the person behind an allocation and find that person's allocations across pools. Application teams retain the allocation record without using sign-in or user management.

## Outcome

Each new allocation records a requester identifier and exposes it through allocation get and list operations. Operators can find a person's allocations by listing allocations within pools.

## Success measure

An operator can retrieve or list an allocation and see its requester, and can identify every allocation associated with a requester by pool-scoped allocation listing.

## Constraints

- Store a directory ID or opaque pseudonym, not a name or work email.
- Limit requester read and search access to platform-team operators.
- Keep requester fields unavailable to environment and reader identities; the design SHALL add an explicit storage or interface boundary that enforces this access restriction.
- Apply requester recording only to new allocations.
- Retain the requester only while the allocation exists and remove it when the allocation is released.
- Retain no requester identifier after release; no separate removal request is in scope.

## Out of scope

Sign-in and user management.

## Assumptions

- **ASM-1:** Allocation operations expose the requester alongside existing allocation fields through the current allocation read and list interfaces; this preserves the existing allocation API pattern.
- **ASM-2:** Finding a requester uses allocation listing within each pool rather than a separate cross-store index; this preserves pool-scoped retrieval and avoids a second store.
- **ASM-3:** The allocation request supplies the requester identifier; a directory ID or opaque pseudonym is required for each first-time allocation and is not changed by a repeated allocation request.
