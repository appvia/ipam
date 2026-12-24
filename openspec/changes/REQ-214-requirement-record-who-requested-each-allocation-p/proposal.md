# REQ-214 Record who requested each allocation

## Who is affected

Platform teams and application teams that manage shared IPAM stores.

## Outcome

An allocation identifies who requested it and operators can find allocations associated with a person.

## Success measure

Given an allocation, operators can see and use a recorded requester identity to locate that person's allocations.

## Constraints

- The identity type, read boundary, retention and removal policy, and existing-allocation coverage remain undecided.
- The solution does not add sign-in or user management.
- Personal data in examples and documents must use synthetic placeholders.

## Out of scope

Sign-in and user management.

## Assumptions

- **ASM-1:** Store requester identity as allocation data separate from labels, retrievable through existing allocation record surfaces.
- **ASM-2:** A person's allocations are discoverable through existing allocation listing or filtering behavior rather than a separate identity directory.

## Open questions

- **Q-REQ-214-1:** Which identifier should IPAM store in each allocation to represent the person who requested it? Recommendation: A pseudonym or directory ID, so the product avoids storing a name or work email.
- **Q-REQ-214-2:** Who should be allowed to read a person's allocation identity? Recommendation: All users who can read the store, preserving the existing read boundary.
- **Q-REQ-214-3:** How should identity data be retained or removed, and should existing allocations receive it? Recommendation: Retain identity while active and remove it on release, with no identity migration for existing allocations.
