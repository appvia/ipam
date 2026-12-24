# REQ-214 Record who requested each allocation

## Who is affected

Platform teams and application teams that manage shared IPAM stores.

## Outcome

An allocation identifies who requested it and operators can find allocations associated with a person.

## Success measure

Given an allocation, operators can see a recorded requester identity; the brief also records whether existing allocations receive the identity and how released identity data is removed.

## Constraints

- The requester identifier is a pseudonym or directory ID.
- Store readers may read the requester identity.
- Identity is retained while an allocation is active, removed on release, and not migrated onto existing allocations.
- The solution does not add sign-in or user management.
- Personal data in examples and documents must use synthetic placeholders.

## Out of scope

- Sign-in and user management.
- Implementation and delivery artifacts that build requester identity support.
- Changes that build or ship this Requirement beyond this stage's draft material.

## Assumptions

- **ASM-1:** Store requester identity as allocation data separate from labels.
- **ASM-2:** The existing list is ordered by allocation ID and has no person filter; a future change must define the person-discovery mechanism.
