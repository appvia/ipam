# REQ-225 Record who requested each allocation

## Who is affected

Platform teams operating shared IPAM stores and application teams that need to identify who requested an allocation.

## Outcome

Each newly created allocation records a caller-supplied directory object ID for the person who requested it. Platform operators can see that object ID on allocation get/list results and find allocations belonging to the same person by listing pools and then listing the allocations in each pool. Existing allocations do not gain requester identities.

The stored identity is restricted to designated platform operators. The lawful basis is legitimate interests, with a legitimate interests assessment recorded before release. When an allocation is released, it remains available in released-allocation history with its requester identity until 90 days after the release. Live allocation get/list operations continue to exclude released allocations, and requester search includes both live and recently released allocations. The requester identity is deleted no later than 90 days after release.

## Success measure

- A new allocation stores only the caller-supplied directory object ID, not a display name or another displayed directory value.
- Platform operators can retrieve the requester identity from allocation get/list operations and find all allocations associated with the same object ID by enumerating pools and matching each pool's allocation list.
- Existing allocations remain without requester identities.
- A released allocation remains identifiable through requester search for 90 days after release, with its requester identity and allocation identity retained in released-allocation history.
- Live allocation get/list operations continue to return `ErrNotFound` after release, and the requester identity for a released allocation is deleted no later than 90 days after release.

## Constraints

- The identity is a directory object ID supplied by the caller.
- The identity is personal or quasi-personal data and must be stored and exposed only to designated platform operators.
- The lawful basis is legitimate interests, and a legitimate interests assessment must be recorded before release.
- The requirement does not add sign-in or user management.
- The retention period is 90 days after release. The released allocation is retained in released-allocation history with its requester identity during that period, and no separate removal mechanism is specified.
- Existing allocation records are not backfilled.
- Searching across pools requires listing pools and then listing allocations in each pool; this Requirement adds no store-wide requester lookup or filter.

## Out of scope

- Sign-in and user management.
- Display names or other directory attributes beyond the directory object ID.
- Backfilling requester identities onto existing allocations.
- Automatic deletion or removal of allocation records themselves.

## Assumptions

- **ASM-1:** Each caller-supplied allocation gets a requester field stored with the allocation record, using the existing allocation metadata convention. Rationale: this is the intake-recommended default and is consistent with the answered requirement.
- **ASM-2:** The existing allocation get/list interfaces expose the requester field to designated platform operators, without adding a new user-management interface. Rationale: the settled access rule changes who may read it, not the existing allocation lookup model.
- **ASM-3:** The directory object ID is an opaque caller-supplied string; its directory semantics are not resolved or normalized by IPAM. Rationale: the decision requires storing the object ID, while validation and caller authentication remain outside this Requirement.
- **ASM-4:** Cross-pool requester lookup is implemented by enumerating pools and filtering each pool's allocation list, rather than adding a store-wide lookup API. Rationale: the existing `ListPools`, `GetAllocation` and `ListAllocations` interfaces are pool-scoped; no separate aggregation behavior is specified.

## Open questions

None.
