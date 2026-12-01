# Brief: Prevent overlapping top-level pools

**Requirement**: REQ-000017 (appvia/ipam#17)
**Created**: 2026-12-01
**Status**: Draft

## Problem

Platform teams can create top-level IPv4 or IPv6 pools in the same store whose address ranges overlap. Those pools can then hand out the same child or allocation range, creating duplicate use of an address and leaving the library documentation silent about the rule.

## Outcome metric

- **OM-1**: At release, a new root pool cannot become usable when its CIDRs overlap an existing root pool in the same store and address family, including when root pools are created concurrently.
- **OM-2**: The provider documentation states the overlap behaviour and the public library error is distinguishable by callers.

## Users

- **Platform teams**: Need top-level address spaces in one store to remain disjoint so allocations cannot duplicate addresses across pools.
- **IPAM maintainers**: Need a storage-CAS-based overlap rule that remains correct under concurrent creates and is consistent across library and diagnostic behaviour.

## Constraints

- Apply overlap prevention to root pools only, within one storage store and one address family.
- Correctness must use storage conditional writes only; locks and leases must not be the correctness mechanism.
- Preserve existing canonicalisation and pool lifecycle conventions for CIDRs and pool incarnations.
- Document the behaviour beside the existing pool CIDR documentation.
- The shared overlap coordination for a store must exist even if no root pools have been created yet.
- The coordination design must remain compatible with future support for adding or removing prefixes from pools.

## Out of scope

- Overlap rules across different stores or across IPv4 and IPv6 address families.
- Child-pool allocation containment and overlap rules already owned by the allocation and pool lifecycle specifications.
- Resizing pools or changing an existing pool's parent or CIDRs.
- Storage-backend, URL, authentication or credential changes.

## Assumptions *(mandatory; may be empty)*

- **ASM-1**: Detect overlap in `CreatePool` for root pools rather than relying only on `ipam doctor`, because create-time rejection directly prevents unusable overlapping roots.
- **ASM-2**: Use a shared root-pool registry document updated through storage conditional writes, rather than a best-effort list-and-write check, because the stated CAS-only constraint requires concurrent root creates to produce a unique overlap decision.
- **ASM-3**: Overlap means that two canonical root CIDRs have intersecting address ranges; separate, adjacent CIDRs are not overlapping.
- **ASM-4**: Compare only roots in the same store and address family; child pools and pools in other stores or address families are not included.
- **ASM-5**: Existing pool canonicalisation and lifecycle conventions remain unchanged, and callers receive a distinguishable public conflict reason for an overlap rejection.
- **ASM-6**: The provider documentation describes the create-time rule, while `ipam doctor` remains available to detect pre-existing overlap and any registry inconsistency.
- **ASM-7**: A store that has no root-pool coordination document creates that document when the first root pool is created, rather than treating an absent document as an error or skipping overlap prevention.
- **ASM-8**: The root-pool coordination design records or indexes prefix membership in a form that future prefix additions and removals can update consistently, so this requirement does not introduce a coordination structure that must be discarded for that future capability.

## Open questions *(blockers only, at most 3)*

- None.
