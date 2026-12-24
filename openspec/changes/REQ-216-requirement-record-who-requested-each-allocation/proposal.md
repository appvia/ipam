# REQ-216 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and application teams managing address ranges.

## Outcome

Operators can see the requester associated with an allocation and find allocations by requester within a pool.

## Success measure

An allocation created after the change exposes its requester through allocation retrieval and pool-scoped allocation listing, and operators can match allocations to a person or pseudonymous identifier without using chat or pipeline logs.

## Constraints

- Store the requester with the allocation record and return it through existing allocation APIs.
- Search allocations by requester only within the pool's existing allocation listing behavior.
- Use no sign-in or user-management service.
- Keep identity storage, read access, retention and existing-allocation coverage within the policy answers below.
- Do not store real personal data in examples or fixtures.

## Out of scope

Sign-in and user management.

## Assumptions

- **ASM-1:** Record the requester when an allocation is created and surface it on allocation retrieval and listing, using the existing allocation record and metadata conventions.
- **ASM-2:** Support finding allocations by matching the recorded requester value through pool-scoped allocation listing, rather than introducing a separate directory or identity service.

## Open questions

- **Q-REQ-216-1:** Which requester identifier should allocation records store: a name, work email, directory ID or pseudonym? Recommended: a directory ID or pseudonym.
- **Q-REQ-216-2:** Who may read and find requester identifiers: existing store readers, platform operators, requester and operators, or a new role? Recommended: preserve existing store read permissions.
- **Q-REQ-216-3:** Should coverage include existing allocations, and should requester data remain after release or support removal on request? Recommended: new allocations only, retain until release and allow removal on request.
